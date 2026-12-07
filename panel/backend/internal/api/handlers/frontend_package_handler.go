package handlers

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/example/kspanel/internal/config"
	"github.com/example/kspanel/internal/models"
	"github.com/example/kspanel/internal/permissions"
	"github.com/example/kspanel/internal/repository"
	"github.com/example/kspanel/internal/ui"
	"github.com/go-chi/chi/v5"
)

// Frontend package storage limits
const (
	maxFrontendPackageSize     = 100 << 20  // 100 MiB total extracted size
	maxFrontendPackageFiles    = 10000      // max files in package
	maxFrontendPackageFileSize = 50 << 20   // 50 MiB per file
	frontendPackageDownloadMax = 100 << 20  // 100 MiB download limit
	frontendPackageTimeout     = 60 * time.Second
)

// isDupKeyErr reports a duplicate-key violation across SQLite
// ("UNIQUE constraint failed"), MySQL ("Duplicate entry") and Postgres
// ("duplicate key value violates unique constraint").
func isDupKeyErr(err error) bool {
	low := strings.ToLower(err.Error())
	return strings.Contains(low, "duplicate") || strings.Contains(low, "unique")
}

// frontendPackageResponse is the shape returned to the frontend.
type frontendPackageResponse struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Version      string `json:"version"`
	Path         string `json:"path"`
	IndexHTML    string `json:"index_html"`
	SizeBytes    int64  `json:"size_bytes"`
	FileCount    int    `json:"file_count"`
	InstalledBy  *int64 `json:"installed_by,omitempty"`
	InstallerName string `json:"installer_name,omitempty"`
	InstalledAt  string `json:"installed_at"`
	UpdatedAt    string `json:"updated_at"`
	Active       bool   `json:"active"`
}

// frontendPackageStoreResponse is the combined payload for the list endpoint.
type frontendPackageStoreResponse struct {
	Packages   []frontendPackageResponse `json:"packages"`
	ActiveID   string                    `json:"active_id"`
}

// openFrontendPackageRepo opens a DB connection and returns the repository.
func openFrontendPackageRepo() (*repository.FrontendPackageRepository, func()) {
	con, err := repository.OpenDB()
	if err != nil {
		return nil, func() {}
	}
	return repository.NewFrontendPackageRepository(con), func() { _ = con.Close() }
}

func frontendPackageFromModel(p models.FrontendPackage) frontendPackageResponse {
	return frontendPackageResponse{
		ID:          p.ID,
		Name:        p.Name,
		Description: p.Description,
		Version:     p.Version,
		Path:        p.Path,
		IndexHTML:   p.IndexHTML,
		SizeBytes:   p.SizeBytes,
		FileCount:   p.FileCount,
		InstalledBy: p.InstalledBy,
		InstalledAt: p.InstalledAt.UTC().Format(time.RFC3339),
		UpdatedAt:   p.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func frontendPackageFromModelWithInstaller(p models.FrontendPackageWithInstaller) frontendPackageResponse {
	resp := frontendPackageFromModel(p.FrontendPackage)
	resp.InstallerName = p.InstallerName
	return resp
}

// ListFrontendPackagesHandler returns all installed frontend packages.
func ListFrontendPackagesHandler(w http.ResponseWriter, r *http.Request) {
	repo, closeFn := openFrontendPackageRepo()
	if repo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()

	packages, err := repo.ListFrontendPackagesWithInstaller()
	if err != nil {
		log.Println("ListFrontendPackages error:", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}

	activeID, err := repo.GetActiveFrontendPackageID()
	if err != nil {
		log.Println("GetActiveFrontendPackageID error:", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}

	out := make([]frontendPackageResponse, 0, len(packages))
	for _, p := range packages {
		resp := frontendPackageFromModelWithInstaller(p)
		resp.Active = (p.ID == activeID)
		out = append(out, resp)
	}

	writeJSON(w, frontendPackageStoreResponse{Packages: out, ActiveID: activeID})
}

// frontendPackageInstallFromURLDTO is the request body for installing from URL.
type frontendPackageInstallFromURLDTO struct {
	URL string `json:"url"`
}

// InstallFrontendPackageFromURLHandler downloads and installs a frontend package from a URL.
func InstallFrontendPackageFromURLHandler(w http.ResponseWriter, r *http.Request) {
	var dto frontendPackageInstallFromURLDTO
	if err := json.NewDecoder(r.Body).Decode(&dto); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	dto.URL = strings.TrimSpace(dto.URL)
	if dto.URL == "" {
		http.Error(w, "url is required", http.StatusBadRequest)
		return
	}

	// Validate URL (SSRF protection)
	u, err := url.Parse(dto.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		http.Error(w, "invalid URL: must use http or https", http.StatusBadRequest)
		return
	}

	// Download with timeout and size limit
	ctx, cancel := context.WithTimeout(r.Context(), frontendPackageTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dto.URL, nil)
	if err != nil {
		http.Error(w, "failed to create request", http.StatusInternalServerError)
		return
	}

	client := &http.Client{
		Timeout: frontendPackageTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return http.ErrUseLastResponse
			}
			// Re-validate redirect target
			ru, err := url.Parse(req.URL.String())
			if err != nil || (ru.Scheme != "http" && ru.Scheme != "https") || ru.Host == "" {
				return fmt.Errorf("invalid redirect")
			}
			return nil
		},
	}

	resp, err := client.Do(req)
	if err != nil {
		http.Error(w, "failed to download: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		http.Error(w, fmt.Sprintf("download failed with status %d", resp.StatusCode), http.StatusBadGateway)
		return
	}

	// Limit download size
	limitedReader := io.LimitReader(resp.Body, frontendPackageDownloadMax+1)
	tmpDir, err := os.MkdirTemp("", "fp-download-*")
	if err != nil {
		http.Error(w, "failed to create temp dir", http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(tmpDir)

	zipPath := filepath.Join(tmpDir, "package.zip")
	outFile, err := os.Create(zipPath)
	if err != nil {
		http.Error(w, "failed to create temp file", http.StatusInternalServerError)
		return
	}

	n, err := io.Copy(outFile, limitedReader)
	outFile.Close()
	if err != nil {
		http.Error(w, "failed to write download", http.StatusInternalServerError)
		return
	}
	if n > frontendPackageDownloadMax {
		http.Error(w, "download exceeds size limit", http.StatusBadRequest)
		return
	}

	// Process the downloaded ZIP
	pkg, err := processFrontendPackageZip(zipPath, r.Context())
	if err != nil {
		http.Error(w, "invalid package: "+err.Error(), http.StatusBadRequest)
		return
	}

	// Save to database
	repo, closeFn := openFrontendPackageRepo()
	if repo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()

	uid, _ := UserIDFromContext(r)
	pkg.InstalledBy = uid

	created, err := repo.CreateFrontendPackage(repository.UpsertFrontendPackageInput{
		ID:          pkg.ID,
		Name:        pkg.Name,
		Description: pkg.Description,
		Version:     pkg.Version,
		Path:        pkg.Path,
		IndexHTML:   pkg.IndexHTML,
		SizeBytes:   pkg.SizeBytes,
		FileCount:   pkg.FileCount,
		InstalledBy: pkg.InstalledBy,
	})
	if err != nil {
		// Clean up extracted files on DB error
		os.RemoveAll(pkg.Path)
		if isDupKeyErr(err) {
			http.Error(w, "package id already exists", http.StatusConflict)
		} else {
			log.Println("CreateFrontendPackage error:", err)
			http.Error(w, "server error", http.StatusInternalServerError)
		}
		return
	}

	resp := frontendPackageFromModel(*created)
	resp.Active = false
	writeJSONStatus(w, http.StatusCreated, resp)
}

// UploadFrontendPackageHandler handles multipart upload of a frontend package ZIP.
func UploadFrontendPackageHandler(w http.ResponseWriter, r *http.Request) {
	// Parse multipart form with size limit
	err := r.ParseMultipartForm(frontendPackageDownloadMax + 1024*1024)
	if err != nil {
		http.Error(w, "failed to parse multipart form", http.StatusBadRequest)
		return
	}

	file, header, err := r.FormFile("package")
	if err != nil {
		http.Error(w, "missing 'package' file field", http.StatusBadRequest)
		return
	}
	defer file.Close()

	// Validate it's a ZIP
	if !strings.HasSuffix(strings.ToLower(header.Filename), ".zip") {
		http.Error(w, "file must be a .zip archive", http.StatusBadRequest)
		return
	}

	// Save to temp file
	tmpDir, err := os.MkdirTemp("", "fp-upload-*")
	if err != nil {
		http.Error(w, "failed to create temp dir", http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(tmpDir)

	zipPath := filepath.Join(tmpDir, "package.zip")
	outFile, err := os.Create(zipPath)
	if err != nil {
		http.Error(w, "failed to create temp file", http.StatusInternalServerError)
		return
	}

	// Copy with size limit
	limitedReader := io.LimitReader(file, frontendPackageDownloadMax+1)
	n, err := io.Copy(outFile, limitedReader)
	outFile.Close()
	if err != nil {
		http.Error(w, "failed to write upload", http.StatusInternalServerError)
		return
	}
	if n > frontendPackageDownloadMax {
		http.Error(w, "upload exceeds size limit (max 100 MiB)", http.StatusBadRequest)
		return
	}

	// Process the ZIP
	pkg, err := processFrontendPackageZip(zipPath, r.Context())
	if err != nil {
		http.Error(w, "invalid package: "+err.Error(), http.StatusBadRequest)
		return
	}

	// Save to database
	repo, closeFn := openFrontendPackageRepo()
	if repo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()

	uid, _ := UserIDFromContext(r)
	pkg.InstalledBy = uid

	created, err := repo.CreateFrontendPackage(repository.UpsertFrontendPackageInput{
		ID:          pkg.ID,
		Name:        pkg.Name,
		Description: pkg.Description,
		Version:     pkg.Version,
		Path:        pkg.Path,
		IndexHTML:   pkg.IndexHTML,
		SizeBytes:   pkg.SizeBytes,
		FileCount:   pkg.FileCount,
		InstalledBy: pkg.InstalledBy,
	})
	if err != nil {
		os.RemoveAll(pkg.Path)
		if isDupKeyErr(err) {
			http.Error(w, "package id already exists", http.StatusConflict)
		} else {
			log.Println("CreateFrontendPackage error:", err)
			http.Error(w, "server error", http.StatusInternalServerError)
		}
		return
	}

	resp := frontendPackageFromModel(*created)
	resp.Active = false
	writeJSONStatus(w, http.StatusCreated, resp)
}

// ActivateFrontendPackageHandler activates a frontend package.
func ActivateFrontendPackageHandler(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		http.Error(w, "package id is required", http.StatusBadRequest)
		return
	}

	repo, closeFn := openFrontendPackageRepo()
	if repo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()

	// Verify package exists
	_, err := repo.GetFrontendPackage(id)
	if err != nil {
		http.Error(w, "package not found", http.StatusNotFound)
		return
	}

	// Set as active
	if err := repo.SetActiveFrontendPackageID(id); err != nil {
		log.Println("SetActiveFrontendPackageID error:", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, map[string]string{"status": "activated", "id": id})
}

// DeactivateFrontendPackageHandler switches back to the embedded default frontend.
func DeactivateFrontendPackageHandler(w http.ResponseWriter, r *http.Request) {
	repo, closeFn := openFrontendPackageRepo()
	if repo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()

	if err := repo.SetActiveFrontendPackageID(""); err != nil {
		log.Println("SetActiveFrontendPackageID error:", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, map[string]string{"status": "deactivated", "using_default": "true"})
}

// RemoveFrontendPackageHandler removes a frontend package.
func RemoveFrontendPackageHandler(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		http.Error(w, "package id is required", http.StatusBadRequest)
		return
	}

	repo, closeFn := openFrontendPackageRepo()
	if repo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()

	// Get package to find its path before deleting
	pkg, err := repo.GetFrontendPackage(id)
	if err != nil {
		http.Error(w, "package not found", http.StatusNotFound)
		return
	}

	// Check if it's the active package
	activeID, _ := repo.GetActiveFrontendPackageID()
	if activeID == id {
		http.Error(w, "cannot remove active package; deactivate first", http.StatusConflict)
		return
	}

	// Delete from database
	if err := repo.DeleteFrontendPackage(id); err != nil {
		log.Println("DeleteFrontendPackage error:", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}

	// Remove extracted files from disk
	if pkg.Path != "" {
		os.RemoveAll(pkg.Path)
	}

	writeJSON(w, map[string]string{"status": "removed", "id": id})
}

// frontendPackageInfo holds extracted package metadata.
type frontendPackageInfo struct {
	ID          string
	Name        string
	Description string
	Version     string
	Path        string
	IndexHTML   string
	SizeBytes   int64
	FileCount   int
	InstalledBy int64
}

// processFrontendPackageZip extracts and validates a frontend package ZIP.
// Returns the package info with the path where it was extracted.
func processFrontendPackageZip(zipPath string, ctx context.Context) (*frontendPackageInfo, error) {
	// Open ZIP
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open zip: %w", err)
	}
	defer reader.Close()

	// Check file count
	if len(reader.File) > maxFrontendPackageFiles {
		return nil, fmt.Errorf("too many files in package (max %d)", maxFrontendPackageFiles)
	}

	// Create extraction directory under data/frontends/
	dataDir := config.DataDir()
	frontendsDir := filepath.Join(dataDir, "frontends")
	if err := os.MkdirAll(frontendsDir, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create frontends dir: %w", err)
	}

	// Generate stable package ID
	pkgID := fmt.Sprintf("fp-%d", time.Now().UnixMilli())
	extractDir := filepath.Join(frontendsDir, pkgID)

	// Extract with validation
	var totalSize int64
	var fileCount int
	var indexHTMLPath string
	foundIndex := false

	for _, file := range reader.File {
		// Prevent ZIP slip
		if strings.Contains(file.Name, "..") || filepath.IsAbs(file.Name) {
			return nil, fmt.Errorf("invalid file path in archive: %s", file.Name)
		}

		// Normalize path
		dst := filepath.Join(extractDir, file.Name)
		// Ensure it's still within extractDir
		if !strings.HasPrefix(dst, filepath.Clean(extractDir)+string(os.PathSeparator)) && dst != filepath.Clean(extractDir) {
			return nil, fmt.Errorf("path traversal attempt: %s", file.Name)
		}

		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return nil, fmt.Errorf("failed to create dir: %w", err)
			}
			continue
		}

		// Check file size
		if file.UncompressedSize64 > uint64(maxFrontendPackageFileSize) {
			return nil, fmt.Errorf("file too large: %s (%d bytes, max %d)", file.Name, file.UncompressedSize64, maxFrontendPackageFileSize)
		}

		// Create parent dirs
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, fmt.Errorf("failed to create parent dirs: %w", err)
		}

		// Extract file
		rc, err := file.Open()
		if err != nil {
			return nil, fmt.Errorf("failed to open zip entry: %w", err)
		}

		outFile, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			return nil, fmt.Errorf("failed to create output file: %w", err)
		}

		// Copy with size limit
		limitedRC := io.LimitReader(rc, int64(file.UncompressedSize64)+1)
		n, err := io.Copy(outFile, limitedRC)
		outFile.Close()
		rc.Close()
		if err != nil {
			return nil, fmt.Errorf("failed to extract file: %w", err)
		}
		if n > int64(file.UncompressedSize64) {
			return nil, fmt.Errorf("file size mismatch: %s", file.Name)
		}

		totalSize += n
		fileCount++

		// Check for index.html
		if strings.EqualFold(filepath.Base(file.Name), "index.html") {
			foundIndex = true
			// Store relative path from extractDir
			indexHTMLPath, _ = filepath.Rel(extractDir, dst)
		}
	}

	if !foundIndex {
		os.RemoveAll(extractDir)
		return nil, fmt.Errorf("package must contain an index.html file")
	}

	if totalSize > maxFrontendPackageSize {
		os.RemoveAll(extractDir)
		return nil, fmt.Errorf("total extracted size exceeds limit (%d bytes, max %d)", totalSize, maxFrontendPackageSize)
	}

	// Try to read manifest if present (package.toml or package.json at root)
	name := pkgID
	description := ""
	version := ""
	manifestPath := filepath.Join(extractDir, "package.toml")
	if _, err := os.Stat(manifestPath); err == nil {
		var manifest struct {
			ID          string `toml:"id"`
			Name        string `toml:"name"`
			Description string `toml:"description"`
			Version     string `toml:"version"`
		}
		if _, err := toml.DecodeFile(manifestPath, &manifest); err == nil {
			if manifest.Name != "" {
				name = manifest.Name
			}
			if manifest.Description != "" {
				description = manifest.Description
			}
			if manifest.Version != "" {
				version = manifest.Version
			}
		}
	} else {
		// Try package.json
		manifestPath = filepath.Join(extractDir, "package.json")
		if _, err := os.Stat(manifestPath); err == nil {
			data, _ := os.ReadFile(manifestPath)
			var manifest struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				Version     string `json:"version"`
			}
			if json.Unmarshal(data, &manifest) == nil {
				if manifest.Name != "" {
					name = manifest.Name
				}
				if manifest.Description != "" {
					description = manifest.Description
				}
				if manifest.Version != "" {
					version = manifest.Version
				}
			}
		}
	}

	return &frontendPackageInfo{
		ID:          pkgID,
		Name:        name,
		Description: description,
		Version:     version,
		Path:        extractDir,
		IndexHTML:   indexHTMLPath,
		SizeBytes:   totalSize,
		FileCount:   fileCount,
	}, nil
}

// GetActiveFrontendFileSystem returns the http.FileSystem for the currently
// active frontend (custom or embedded default). This is used by the SPA
// fallback handler to serve the correct frontend.
func GetActiveFrontendFileSystem() (http.FileSystem, string) {
	repo, closeFn := openFrontendPackageRepo()
	if repo == nil {
		return ui.FileSystem(), ""
	}
	defer closeFn()

	activeID, err := repo.GetActiveFrontendPackageID()
	if err != nil || activeID == "" {
		return ui.FileSystem(), ""
	}

	dataDir := config.DataDir()
	customPath := filepath.Join(dataDir, "frontends", activeID)
	fs := ui.CustomFrontendFileSystem(customPath)
	if fs == nil {
		// Fall back to embedded if custom frontend is invalid/missing
		return ui.FileSystem(), ""
	}
	return fs, activeID
}