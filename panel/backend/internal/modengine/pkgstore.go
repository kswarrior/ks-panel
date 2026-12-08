package modengine

// pkgstore.go manages the on-disk .kspm (KS Panel Mod) package store.
//
// A .kspm is a zip archive the admin uploads that bundles everything a mod
// ships: its manifest (manifest.json), an optional spec override (spec.json),
// the backend JS entry the Goja VM evaluates (referenced by the manifest's
// `backendScript` path, e.g. "backend/main.js"), the frontend bundle the
// browser mounts into <Slot /> injection points (referenced by slots[].component),
// and any multipage / page content the mod's spec.pages point at. The panel
// keeps the uploaded zip verbatim under <datadir>/mod-packages/<slug>.kspm and
// extracts it on activation into <datadir>/mod-work/<slug>/ so the JS engine
// can resolve file-based backendScripts and the asset-serving route can stream
// frontend bundles to the browser.
//
// The store is deliberately non-blocking on the DB path: it lives on the same
// filesystem as the SQLite db (config.DataDir()) so backups stay co-located,
// and the per-mod workdir is idempotent to (re)extract. Failures (disk full,
// unreadable zip) are surfaced to the caller and never crash the panel: the
// engine's Error-Isolation contract logs a partial boot and leaves the row
// active-but-empty, exactly like a crashed Goja VM.

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/example/kspanel/internal/config"
	"github.com/example/kspanel/internal/models"
)

// kspmExt is the conventional package file extension ("KS Panel Mod"). Both
// .kspm and the legacy .ksmod spelling are accepted on upload for typo safety;
// downloads always emit .kspm.
const kspmExt = ".kspm"

// Package extraction limits defend against zip bombs: a 64 MiB compressed
// upload can otherwise expand to an unbounded tree and fill the data volume.
// The caps are deliberately generous for real mods (bundled JS, pages, assets)
// while still bounding worst-case disk and inode use.
const (
	maxPackageEntries       = 4096
	maxPackageUncompressed  = 128 << 20 // total declared/actual extracted bytes
	maxPackageFileBytes     = 32 << 20  // one file (a frontend bundle or script)
	maxPackagePathLength    = 512
	packageMarkerName       = ".ksextracted"
	packageExtractDirPrefix = ".extract-"
)

// packageRoot / workRoot sit directly under the panel data dir so they ride
// the same backup / container-mount story as the SQLite db + uploaded logos.
func packageRoot() string { return filepath.Join(config.DataDir(), "mod-packages") }
func workRoot() string    { return filepath.Join(config.DataDir(), "mod-work") }

// safeSlug reduces a mod slug to a filesystem-safe leaf name. Slugs are already
// constrained to [a-z0-9-] by the frontend slugify(), but we harden here so a
// hostile/legacy slug can't escape the per-mod directory (no "..", no leading
// dots, no path separators).
func safeSlug(slug string) (string, error) {
	s := strings.TrimSpace(slug)
	if s == "" {
		return "", errors.New("mod slug is required")
	}
	if strings.ContainsAny(s, `/\`) || s == "." || s == ".." || strings.HasPrefix(s, ".") {
		return "", fmt.Errorf("unsafe mod slug %q", slug)
	}
	// Keep it file-system leaf only.
	if filepath.Base(s) != s {
		return "", fmt.Errorf("unsafe mod slug %q", slug)
	}
	return s, nil
}

// PackagePath returns the absolute path to the .kspm zip on disk for slug. The
// file may not exist (PackageSize == 0): callers should stat it before serving
// and fall back to BuildPackageZip for the synthesize-on-download path.
func PackagePath(slug string) (string, error) {
	s, err := safeSlug(slug)
	if err != nil {
		return "", err
	}
	return filepath.Join(packageRoot(), s+kspmExt), nil
}

// WorkDir returns the absolute path to the extracted package workdir for slug.
// It does NOT create the directory; EnsureWorkDir does. Returns an error on an
// unsafe slug so handlers can bail before touching the filesystem.
func WorkDir(slug string) (string, error) {
	s, err := safeSlug(slug)
	if err != nil {
		return "", err
	}
	return filepath.Join(workRoot(), s), nil
}

// SavePackage writes the uploaded .kspm zip bytes to disk for slug, replacing
// any prior package. It also invalidates the extracted workdir so a subsequent
// activation re-extracts the new contents. The bytes are NOT trusted by the
// caller beyond being a syntactically valid zip; callers must have already
// parsed the manifest and validated capabilities before storing.
func SavePackage(slug string, zipBytes []byte) error {
	s, err := safeSlug(slug)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(packageRoot(), 0o755); err != nil {
		return fmt.Errorf("create mod-packages dir: %w", err)
	}
	dst := filepath.Join(packageRoot(), s+kspmExt)
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, zipBytes, 0o644); err != nil {
		return fmt.Errorf("write package: %w", err)
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("commit package: %w", err)
	}
	// Invalidate any stale extracted workdir so the NEXT EnsureWorkDir re-extracts
	// the freshly-saved package. Best-effort; an rm failure leaves a stale dir,
	// which EnsureWorkDir's existence check would skip — but we only extract once
	// per package save anyway, so a stale dir is a (minor) cache risk, not a
	// correctness one. We log rather than fail to keep the install path happy.
	wd, werr := WorkDir(slug)
	if werr == nil {
		_ = os.RemoveAll(wd)
	}
	return nil
}

// LoadPackage reads the stored .kspm zip bytes for slug. Returns os.ErrNotExist
// (wrapped) when no package file is on disk so callers can fall back to
// BuildPackageZip for the synthesize-from-DB download path.
func LoadPackage(slug string) ([]byte, error) {
	p, err := PackagePath(slug)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}

// PackageExists reports whether a .kspm zip is stored on disk for slug.
func PackageExists(slug string) bool {
	p, err := PackagePath(slug)
	if err != nil {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// EnsureWorkDir guarantees the extracted package workdir for slug is present
// on disk and up to date with the stored .kspm (idempotent): it extracts only
// when the workdir is missing OR the package file is newer than the workdir's
// marker. When no package file exists (a Studio/URL/JSON install that never
// carried a zip), the workdir is created empty so file-based backendScripts
// resolve to "not found" cleanly. Returns the workdir path.
//
// Extraction is atomic: the archive is unpacked into a sibling temp dir and
// only swapped into place after every entry validates. A corrupt or hostile
// package therefore never replaces a previously good workdir with a partial
// tree.
func EnsureWorkDir(slug string) (string, error) {
	wd, err := WorkDir(slug)
	if err != nil {
		return "", err
	}
	pkgPath, _ := PackagePath(slug)
	pkgInfo, pkgErr := os.Stat(pkgPath)

	// Fast path: workdir already present AND up to date with the package.
	if pkgErr == nil && !pkgInfo.IsDir() {
		marker := filepath.Join(wd, packageMarkerName)
		if mInfo, mErr := os.Stat(marker); mErr == nil && !mInfo.IsDir() && mInfo.ModTime().After(pkgInfo.ModTime()) {
			return wd, nil
		}
	}

	// Slow path: extract into a sibling temp dir, then atomically swap it in.
	if err := os.MkdirAll(workRoot(), 0o755); err != nil {
		return "", fmt.Errorf("create mod-work dir: %w", err)
	}
	tmp, err := os.MkdirTemp(workRoot(), packageExtractDirPrefix+safeSlugForTemp(slug)+"-")
	if err != nil {
		return "", fmt.Errorf("create extraction dir: %w", err)
	}
	defer os.RemoveAll(tmp) // no-op after the successful rename

	if pkgErr == nil && !pkgInfo.IsDir() {
		if err := extractZipTo(pkgPath, tmp); err != nil {
			return "", fmt.Errorf("extract .kspm: %w", err)
		}
	}
	// No package file (or a path collision): leave an empty workdir.
	if err := touchMarker(tmp); err != nil {
		return "", err
	}

	// Swap: remove any stale tree only once the new tree is fully validated.
	if err := os.RemoveAll(wd); err != nil {
		return "", fmt.Errorf("clear stale workdir: %w", err)
	}
	if err := os.Rename(tmp, wd); err != nil {
		return "", fmt.Errorf("commit workdir: %w", err)
	}
	return wd, nil
}

// safeSlugForTemp keeps temp-prefix names short and filesystem-safe. The slug
// already passed safeSlug; this only strips characters some filesystems dislike.
func safeSlugForTemp(slug string) string {
	s := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, slug)
	if len(s) > 64 {
		s = s[:64]
	}
	if s == "" {
		s = "mod"
	}
	return s
}

// ValidatePackageZip validates a .kspm archive without extracting it: entry
// count, declared sizes, path safety, duplicate names and file types. Handlers
// call it before accepting an upload so a zip bomb is rejected with a clear
// 400 instead of failing later at activation.
func ValidatePackageZip(zipBytes []byte) error {
	r, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return fmt.Errorf("open zip: %w", err)
	}
	_, err = validateZipEntries(r.File)
	return err
}

// ValidatePackageFile is the on-disk variant used before extraction.
func ValidatePackageFile(zipPath string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("open zip: %w", err)
	}
	defer r.Close()
	_, err = validateZipEntries(r.File)
	return err
}

// validateZipEntries enforces the package limits and returns each entry's
// cleaned zip-relative path for extraction.
func validateZipEntries(files []*zip.File) (map[string]struct{}, error) {
	if len(files) > maxPackageEntries {
		return nil, fmt.Errorf("package has %d entries (max %d)", len(files), maxPackageEntries)
	}
	seen := make(map[string]struct{}, len(files))
	var total uint64
	for _, f := range files {
		clean, err := safeArchivePath(f.Name)
		if err != nil {
			return nil, err
		}
		if _, dup := seen[clean]; dup {
			return nil, fmt.Errorf("package contains duplicate entry %q", f.Name)
		}
		seen[clean] = struct{}{}

		mode := f.Mode()
		if mode&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("package entry %q is a symlink (not allowed)", f.Name)
		}
		if !mode.IsDir() && !mode.IsRegular() {
			return nil, fmt.Errorf("package entry %q is not a regular file", f.Name)
		}
		if mode.IsDir() {
			continue
		}
		if f.UncompressedSize64 > maxPackageFileBytes {
			return nil, fmt.Errorf("package entry %q is too large (%d bytes, max %d)", f.Name, f.UncompressedSize64, maxPackageFileBytes)
		}
		total += f.UncompressedSize64
		if total > maxPackageUncompressed {
			return nil, fmt.Errorf("package expands to more than %d bytes", maxPackageUncompressed)
		}
	}
	return seen, nil
}

// safeArchivePath converts a zip entry name into a safe zip-relative path.
// It rejects absolute paths, parent traversal, backslashes (which some
// platforms treat as separators), NULs, over-long names and the internal
// extraction marker.
func safeArchivePath(name string) (string, error) {
	if name == "" {
		return "", errors.New("package contains an entry with an empty name")
	}
	if strings.ContainsRune(name, 0) {
		return "", fmt.Errorf("package entry %q contains a NUL byte", name)
	}
	if strings.Contains(name, `\`) {
		return "", fmt.Errorf("package entry %q contains a backslash", name)
	}
	if strings.HasPrefix(name, "/") || path.IsAbs(name) {
		return "", fmt.Errorf("package entry %q is absolute", name)
	}
	clean := path.Clean(name)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("package entry %q escapes the workdir", name)
	}
	if len(clean) > maxPackagePathLength {
		return "", fmt.Errorf("package entry path is too long (%d bytes)", len(clean))
	}
	if len(clean) >= 2 && clean[1] == ':' {
		return "", fmt.Errorf("package entry %q uses a drive prefix", name)
	}
	if clean == packageMarkerName {
		return "", fmt.Errorf("package entry %q is reserved", name)
	}
	return clean, nil
}

// extractZipTo unpacks the zip at zipPath into dst. It validates every entry
// (zip-slip, duplicate paths, symlinks, counts, declared sizes) before writing
// anything, then caps the actual bytes copied so a forged central directory
// cannot exceed the uncompressed budget.
func extractZipTo(zipPath, dst string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("open zip: %w", err)
	}
	defer r.Close()
	if _, err := validateZipEntries(r.File); err != nil {
		return err
	}
	var total int64
	for _, f := range r.File {
		if err := writeZipEntry(f, dst, &total); err != nil {
			return err
		}
	}
	return nil
}

// writeZipEntry writes one validated zip entry into dst. Modes are normalised:
// extracted files are never executable and directories are always 0755.
func writeZipEntry(f *zip.File, dst string, total *int64) error {
	clean, err := safeArchivePath(f.Name)
	if err != nil {
		return err
	}
	target := filepath.Join(dst, filepath.FromSlash(clean))
	if !strings.HasPrefix(target, dst+string(filepath.Separator)) {
		return fmt.Errorf("zip entry %q escapes workdir", f.Name)
	}
	if f.FileInfo().IsDir() {
		return os.MkdirAll(target, 0o755)
	}
	if f.Mode()&os.ModeSymlink != 0 || !f.Mode().IsRegular() {
		return nil // validation already rejected these; defense in depth
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		_ = out.Close()
		_ = os.Remove(target)
		return err
	}
	n, copyErr := io.Copy(out, io.LimitReader(rc, maxPackageFileBytes+1))
	closeErr := out.Close()
	_ = rc.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(target)
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	}
	if n > maxPackageFileBytes {
		_ = os.Remove(target)
		return fmt.Errorf("package entry %q exceeds %d bytes", f.Name, maxPackageFileBytes)
	}
	*total += n
	if *total > maxPackageUncompressed {
		_ = os.Remove(target)
		return fmt.Errorf("package expands to more than %d bytes", maxPackageUncompressed)
	}
	return nil
}

func touchMarker(wd string) error {
	marker := filepath.Join(wd, packageMarkerName)
	f, err := os.Create(marker)
	if err != nil {
		return fmt.Errorf("write extraction marker: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close extraction marker: %w", err)
	}
	return nil
}

// RemovePackage deletes the .kspm zip AND the extracted workdir for slug. Used
// on mod delete so a removed mod doesn't leak its package bytes. Idempotent:
// missing files are a no-op. Errors are surfaced so the delete handler can log
// without failing the row delete (the FK cascade already did its job).
func RemovePackage(slug string) error {
	wd, werr := WorkDir(slug)
	if werr == nil {
		_ = os.RemoveAll(wd)
	}
	p, perr := PackagePath(slug)
	if perr != nil {
		return perr
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// PackageSHA256 returns the hex SHA-256 of the stored .kspm bytes. It streams
// the file so a large package does not need to be held in memory twice.
func PackageSHA256(slug string) (string, error) {
	p, err := PackagePath(slug)
	if err != nil {
		return "", err
	}
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// SHA256Bytes returns the hex SHA-256 of b (used for in-flight uploads before
// they are persisted).
func SHA256Bytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// PackageSnapshot is the pre-upgrade state kept for one-step rollback: the
// editable mod fields plus the previous .kspm bytes.
type PackageSnapshot struct {
	Name           string          `json:"name"`
	Version        string          `json:"version"`
	Description    string          `json:"description"`
	Manifest       json.RawMessage `json:"manifest"`
	Spec           json.RawMessage `json:"spec,omitempty"`
	PackagePresent bool            `json:"package_present"`
	PackageSHA256  string          `json:"package_sha256,omitempty"`
	CreatedAt      string          `json:"created_at"`
}

func snapshotPaths(slug string) (jsonPath, pkgPath string, err error) {
	s, err := safeSlug(slug)
	if err != nil {
		return "", "", err
	}
	root := packageRoot()
	return filepath.Join(root, s+".prev.json"), filepath.Join(root, s+".prev.kspm"), nil
}

// SavePackageSnapshot persists a one-step rollback snapshot for slug. pkg may
// be nil when the previous mod had no on-disk package (Studio/JSON installs
// always do, but legacy rows may not).
func SavePackageSnapshot(slug string, mod *models.Mod, pkg []byte) error {
	if mod == nil || mod.Slug != slug {
		return errors.New("snapshot requires the matching mod")
	}
	jp, pp, err := snapshotPaths(slug)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(packageRoot(), 0o755); err != nil {
		return fmt.Errorf("create mod-packages dir: %w", err)
	}
	snap := PackageSnapshot{
		Name:           mod.Name,
		Version:        mod.Version,
		Description:    mod.Description,
		Manifest:       mod.Manifest,
		Spec:           mod.Spec,
		PackagePresent: pkg != nil,
		PackageSHA256:  SHA256Bytes(pkg),
		CreatedAt:      timeNowUTC(),
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		return fmt.Errorf("marshal snapshot: %w", err)
	}
	if err := writeFileAtomic(jp, raw, 0o644); err != nil {
		return fmt.Errorf("write snapshot: %w", err)
	}
	if pkg != nil {
		if err := writeFileAtomic(pp, pkg, 0o644); err != nil {
			return fmt.Errorf("write snapshot package: %w", err)
		}
	} else if err := os.Remove(pp); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("clear snapshot package: %w", err)
	}
	return nil
}

// LoadPackageSnapshot returns the stored snapshot and package bytes. pkg is
// nil when the snapshot recorded no package. Returns os.ErrNotExist when no
// snapshot exists.
func LoadPackageSnapshot(slug string) (*PackageSnapshot, []byte, error) {
	jp, pp, err := snapshotPaths(slug)
	if err != nil {
		return nil, nil, err
	}
	raw, err := os.ReadFile(jp)
	if err != nil {
		return nil, nil, err
	}
	var snap PackageSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, nil, fmt.Errorf("parse snapshot: %w", err)
	}
	var pkg []byte
	if snap.PackagePresent {
		pkg, err = os.ReadFile(pp)
		if err != nil {
			return nil, nil, fmt.Errorf("read snapshot package: %w", err)
		}
		if snap.PackageSHA256 != "" && SHA256Bytes(pkg) != snap.PackageSHA256 {
			return nil, nil, errors.New("snapshot package hash mismatch")
		}
	}
	return &snap, pkg, nil
}

// RemovePackageSnapshot drops the one-step rollback snapshot.
func RemovePackageSnapshot(slug string) error {
	jp, pp, err := snapshotPaths(slug)
	if err != nil {
		return err
	}
	var firstErr error
	for _, p := range []string{jp, pp} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func timeNowUTC() string { return time.Now().UTC().Format(time.RFC3339) }

// ReadAsset returns the bytes of a single asset file inside the extracted
// workdir for slug, addressed by a zip-relative path (e.g. "frontend/bundle.js").
// It guards against path traversal: the resolved path must stay inside the
// mod's workdir. Returns os.ErrNotExist (wrapped) when the file is absent so
// the HTTP asset handler can return a clean 404.
func ReadAsset(slug, rel string) ([]byte, error) {
	wd, err := WorkDir(slug)
	if err != nil {
		return nil, err
	}
	// Re-clean to a relative, OS-correct leaf path and ensure it stays under wd.
	clean := filepath.Clean(filepath.FromSlash(rel))
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("unsafe asset path %q", rel)
	}
	full := filepath.Join(wd, clean)
	if !strings.HasPrefix(full, wd+string(filepath.Separator)) && full != wd {
		return nil, fmt.Errorf("unsafe asset path %q", rel)
	}
	return os.ReadFile(full)
}

// extractMu serialises concurrent EnsureWorkDir calls for the same slug so two
// parallel activations don't fight over the workdir (remove + extract racing).
// Per-slug locks keep unrelated mods concurrent.
var extractMu sync.Map

// extractLock returns a per-slug mutex, creating it on first use.
func extractLock(slug string) *sync.Mutex {
	v, _ := extractMu.LoadOrStore(slug, &sync.Mutex{})
	return v.(*sync.Mutex)
}

// EnsureWorkDirLocked is the concurrency-safe variant the engine uses: it takes
// the per-slug lock around EnsureWorkDir so two concurrent activate() calls for
// the same slug extract exactly once.
func EnsureWorkDirLocked(slug string) (string, error) {
	mu := extractLock(slug)
	mu.Lock()
	defer mu.Unlock()
	return EnsureWorkDir(slug)
}

// ---------------------------------------------------------------------------
// Package build helpers (download + synthesize-on-install for Studio/URL/JSON).
// ---------------------------------------------------------------------------

// BuildPackageZip synthesises a .kspm zip from the stored manifest + spec and
// returns the bytes. Used in two places:
//
//   - The download handler when a mod has no on-disk package (a Studio / URL /
//     JSON install that never carried a zip) so every mod is still downloadable.
//   - The create handler for the Studio / URL / JSON paths to persist a real
//     .kspm on disk (so subsequent downloads are byte-identical to installs and
//     the workdir resolves consistently).
//
// `manifest` and `spec` are the raw JSON blobs the panel already stored; `spec`
// may be nil/empty in which case no spec.json entry is written. `extra` carries
// any additional entry name -> bytes (e.g. an inline backendScriptSource the
// Studio wants shipped as backend/main.js so the v2 engine can resolve the file
// path form too); nil maps to no extra entries.
func BuildPackageZip(manifest, spec []byte, extra map[string][]byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if err := addZipEntry(zw, "manifest.json", manifest); err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(spec)) > 0 {
		if err := addZipEntry(zw, "spec.json", spec); err != nil {
			return nil, err
		}
	}
	for name, data := range extra {
		if err := addZipEntry(zw, name, data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("close zip: %w", err)
	}
	return buf.Bytes(), nil
}

// PackageExtra returns the additional zip entries BuildPackageZip should embed
// for a v2 manifest whose bundle travels inline. The `uiBundleSource` ships as
// the mod's effective bundle path (default "frontend/bundle.js") so that a
// download → re-upload round-trip keeps the bundle, and the asset route can
// serve it from the extracted workdir like any file-based bundle. Returns nil
// when the manifest has no inline source (nothing to embed). A path that isn't
// zip-relative is refused (nil entries) — models.ValidateUIBundle already
// rejects those at upload; this is defense in depth.
func PackageExtra(man models.ModManifestV2) map[string][]byte {
	src := man.UIBundleSource
	if strings.TrimSpace(src) == "" {
		return nil
	}
	clean := path.Clean(man.EffectiveUIBundlePath())
	if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
		return nil
	}
	return map[string][]byte{clean: []byte(src)}
}

func addZipEntry(zw *zip.Writer, name string, data []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return fmt.Errorf("zip entry %q: %w", name, err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("zip write %q: %w", name, err)
	}
	return nil
}

// ReadManifestFromZip locates and returns the manifest JSON inside a .kspm zip,
// plus an optional spec.json override. Resolution order for the manifest:
//
//  1. manifest.json     (canonical)
//  2. manifest.ksmod    (legacy single-file spelling)
//  3. any *.ksmod at the archive root
//  4. any *.json at the archive root (last resort)
//
// `zipBytes` is the raw uploaded .kspm body. The returned (manifest, spec) pair
// is fed straight to repository.ParseManifest; spec may be nil when no
// spec.json entry is present.
func ReadManifestFromZip(zipBytes []byte) (manifest, spec []byte, err error) {
	r, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, nil, fmt.Errorf("open .kspm zip: %w", err)
	}
	if _, err := validateZipEntries(r.File); err != nil {
		return nil, nil, fmt.Errorf("invalid .kspm package: %w", err)
	}
	// Collect zip-root-relative candidates (no subdirs) to keep resolution
	// deterministic: only top-level manifest/spec files qualify so a mod can't
	// accidentally ship two manifests with different capabilities.
	type cand struct {
		name string
		f    *zip.File
	}
	var manifestJSON, manifestKsmod, anyKsmod, anyJSON *cand
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		dir := path.Dir(f.Name)
		if dir != "." && dir != "" && dir != "/" {
			continue // only archive-root entries qualify
		}
		base := strings.ToLower(path.Base(f.Name))
		switch {
		case base == "manifest.json":
			manifestJSON = &cand{base, f}
		case base == "manifest.ksmod":
			manifestKsmod = &cand{base, f}
		case strings.HasSuffix(base, ".ksmod"):
			if anyKsmod == nil {
				anyKsmod = &cand{base, f}
			}
		case base != "spec.json" && strings.HasSuffix(base, ".json"):
			// Last-resort: the first root .json that isn't spec.json (so a mod
			// alt-named its manifest still installs). Kept lowest priority so
			// the canonical manifest.json / .ksmod names win.
			if anyJSON == nil {
				anyJSON = &cand{base, f}
			}
		}
	}

	// Prefer manifest.json, then manifest.ksmod, then any *.ksmod, then any *.json.
	picked := manifestJSON
	if picked == nil {
		picked = manifestKsmod
	}
	if picked == nil {
		picked = anyKsmod
	}
	if picked == nil {
		picked = anyJSON
	}
	if picked == nil {
		return nil, nil, errors.New(".kspm zip has no manifest: add a manifest.json at the archive root")
	}
	manifest, err = readZipFileBytes(picked.f)
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", picked.name, err)
	}
	// Optional spec.json override.
	if sf := findRootEntry(r, "spec.json"); sf != nil {
		spec, err = readZipFileBytes(sf)
		if err != nil {
			return nil, nil, fmt.Errorf("read spec.json: %w", err)
		}
	}
	return manifest, spec, nil
}

// findRootEntry looks up a top-level (archive-root) file by exact name.
func findRootEntry(r *zip.Reader, want string) *zip.File {
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		dir := path.Dir(f.Name)
		if (dir == "." || dir == "" || dir == "/") && path.Base(f.Name) == want {
			return f
		}
	}
	return nil
}

func readZipFileBytes(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// IsZipBytes reports whether b starts with a zip local-file-header magic
// (PK\x03\x04). Used by the install path so a Studio/URL/JSON install that
// posts a bare manifest JSON can be auto-wrapped into a .kspm without the
// caller having to know the content shape up front.
func IsZipBytes(b []byte) bool {
	return len(b) >= 4 && b[0] == 'P' && b[1] == 'K' && b[2] == 0x03 && b[3] == 0x04
}
