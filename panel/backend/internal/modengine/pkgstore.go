package modengine

// pkgstore.go owns the installed mod tree. A .kspm is a zip archive containing
// manifest.json plus the files it references. Installation extracts it into a
// single folder per mod under the configured storage root:
//
//	<root>/<slug>/manifest.json
//	<root>/<slug>/frontend/bundle.js
//	<root>/<slug>/backend/main.js
//	<root>/<slug>/.data/            (runtime state, preserved forever)
//	<root>/.system/staging/...      (interrupted installs, cleaned at boot)
//	<root>/.system/trash/...        (replaced trees, opportunistically removed)
//	<root>/.system/snapshots/...    (pre-upgrade rollback snapshots)
//
// The old <datadir>/mod-packages + <datadir>/mod-work store is gone. The
// default root is ~/.ks/panel/mods; admins can relocate it through the storage
// settings API.
//
// The store is non-blocking on the DB path: callers validate the manifest
// before installing and surface filesystem failures to the admin. Installs are
// staged in a sibling directory and swapped in atomically, so a failed upgrade
// never leaves a half-extracted tree.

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
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/example/kspanel/internal/config"
	"github.com/example/kspanel/internal/models"
	panelversion "github.com/example/kspanel/internal/version"
)

const (
	kspmExt = ".kspm"

	maxPackageEntries      = 8192
	maxPackageUncompressed = 256 << 20 // total extracted bytes
	maxPackageFileBytes    = 64 << 20  // one file
	maxPackagePathLength   = 512

	systemDirName    = ".system"
	dataDirName      = ".data"
	stagingDirName   = "staging"
	trashDirName     = "trash"
	snapshotDirName  = "snapshots"
	snapshotMetaName = "snapshot.json"
	manifestName     = "manifest.json"

	maxSnapshotsPerMod = 5
)

// StorageInfo describes the active storage root and its usage.
type StorageInfo struct {
	Path      string `json:"path"`
	Default   bool   `json:"default"`
	Mods      int    `json:"mods"`
	Bytes     int64  `json:"bytes"`
	Writable  bool   `json:"writable"`
	Available bool   `json:"available"`
}

var (
	storageMu     sync.RWMutex
	storageRoot   string
	storageIsDef  bool
	installLocks  sync.Map
	timeNowUTC    = func() string { return time.Now().UTC().Format(time.RFC3339) }
	errNotInstall = errors.New("mod is not installed")
)

// DefaultStorageRoot returns the default installed-mod root:
// ~/.ks/panel/mods, falling back to <datadir>/mods when the home directory is
// unavailable. It does not create anything.
func DefaultStorageRoot() (string, error) {
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		return filepath.Join(home, ".ks", "panel", "mods"), nil
	}
	if data := strings.TrimSpace(config.DataDir()); data != "" {
		return filepath.Join(data, "mods"), nil
	}
	return "", errors.New("cannot resolve a default mod storage root: no home directory or data dir")
}

// StorageRoot returns the active root, resolving and remembering the default
// on first use.
func StorageRoot() string {
	storageMu.RLock()
	root := storageRoot
	storageMu.RUnlock()
	if root != "" {
		return root
	}
	storageMu.Lock()
	defer storageMu.Unlock()
	if storageRoot == "" {
		if def, err := DefaultStorageRoot(); err == nil {
			storageRoot = def
			storageIsDef = true
		} else {
			storageRoot = filepath.Join(config.DataDir(), "mods")
			storageIsDef = true
		}
	}
	return storageRoot
}

// ValidateStoragePath checks that dir is usable as a mod storage root: an
// absolute path, not a filesystem root, and writable (creating it if needed).
func ValidateStoragePath(dir string) error {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return errors.New("storage path is required")
	}
	if !filepath.IsAbs(dir) {
		return errors.New("storage path must be absolute")
	}
	clean := filepath.Clean(dir)
	if clean == string(filepath.Separator) || clean == "." {
		return errors.New("storage path cannot be a filesystem root")
	}
	if err := os.MkdirAll(clean, 0o755); err != nil {
		return fmt.Errorf("create storage path: %w", err)
	}
	probe, err := os.CreateTemp(clean, ".ksprobe-")
	if err != nil {
		return fmt.Errorf("storage path is not writable: %w", err)
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return nil
}

// SetStorageRoot validates and activates dir as the storage root. It does not
// move existing data; use RelocateStorage for that.
func SetStorageRoot(dir string) error {
	dir = strings.TrimSpace(dir)
	if err := ValidateStoragePath(dir); err != nil {
		return err
	}
	clean := filepath.Clean(dir)
	storageMu.Lock()
	storageRoot = clean
	storageIsDef = false
	storageMu.Unlock()
	return nil
}

// ConfigureStorageRoot initialises the root from the persisted setting (or the
// default when unset). Called once at boot before any engine work.
func ConfigureStorageRoot(repo interface{ ModsStorageRoot() string }) error {
	configured := ""
	if repo != nil {
		configured = strings.TrimSpace(repo.ModsStorageRoot())
	}
	if configured != "" {
		return SetStorageRoot(configured)
	}
	def, err := DefaultStorageRoot()
	if err != nil {
		return err
	}
	if err := ValidateStoragePath(def); err != nil {
		return err
	}
	storageMu.Lock()
	storageRoot = filepath.Clean(def)
	storageIsDef = true
	storageMu.Unlock()
	return nil
}

// Info reports the active storage root and aggregate usage.
func Info() (StorageInfo, error) {
	root := StorageRoot()
	info := StorageInfo{Path: root, Available: true}
	storageMu.RLock()
	info.Default = storageIsDef
	storageMu.RUnlock()
	if err := ValidateStoragePath(root); err != nil {
		info.Available = false
		return info, err
	}
	info.Writable = true
	slugs, err := ScanInstalled()
	if err != nil {
		return info, err
	}
	info.Mods = len(slugs)
	for _, slug := range slugs {
		n, err := PackageSize(slug)
		if err == nil {
			info.Bytes += n
		}
	}
	return info, nil
}

// safeSlug reduces a mod slug to a filesystem-safe leaf name. Slugs are already
// constrained to [a-z0-9-] by the validator, but we harden here so a hostile
// slug can never escape the storage root.
func safeSlug(slug string) (string, error) {
	s := strings.TrimSpace(slug)
	if s == "" {
		return "", errors.New("mod slug is required")
	}
	if s == dataDirName || s == systemDirName {
		return "", fmt.Errorf("mod slug %q is reserved", slug)
	}
	if strings.ContainsAny(s, `/\`) || s == "." || s == ".." || strings.HasPrefix(s, ".") {
		return "", fmt.Errorf("unsafe mod slug %q", slug)
	}
	if filepath.Base(s) != s {
		return "", fmt.Errorf("unsafe mod slug %q", slug)
	}
	return s, nil
}

// ModDir returns the absolute installed directory for slug. The directory may
// not exist yet.
func ModDir(slug string) (string, error) {
	s, err := safeSlug(slug)
	if err != nil {
		return "", err
	}
	return filepath.Join(StorageRoot(), s), nil
}

// WorkDir is the historical name for the installed directory. Kept as an alias
// so the engine/handlers use one concept.
func WorkDir(slug string) (string, error) { return ModDir(slug) }

// EnsureWorkDir returns the installed directory for slug or an error when the
// mod has no files on disk.
func EnsureWorkDir(slug string) (string, error) {
	wd, err := ModDir(slug)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(wd)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", errNotInstall
	}
	return wd, nil
}

// ValidateInstalled re-reads and validates the installed package's manifest
// and entrypoints. Boot uses it to quarantine a tree that was corrupted after
// installation instead of handing it to the runtime.
func ValidateInstalled(slug string) (models.ModManifest, error) {
	var zero models.ModManifest
	wd, err := EnsureWorkDir(slug)
	if err != nil {
		return zero, err
	}
	raw, err := readManifestFile(wd)
	if err != nil {
		return zero, err
	}
	man, err := models.ValidateManifest(raw, manifestValidationOptions(false))
	if err != nil {
		return zero, fmt.Errorf("invalid manifest: %w", err)
	}
	if err := verifyEntrypoints(wd, man); err != nil {
		return zero, err
	}
	return man, nil
}

// QuarantineModDir moves an invalid installed tree out of the live root into
// .system/trash. The DB row must already be (or become) inactive; this helper
// only touches the filesystem and never deletes data.
func QuarantineModDir(slug, reason string) (string, error) {
	mu := installLock(slug)
	mu.Lock()
	defer mu.Unlock()
	s, err := safeSlug(slug)
	if err != nil {
		return "", err
	}
	src := filepath.Join(StorageRoot(), s)
	if _, err := os.Stat(src); err != nil {
		return "", err
	}
	trashRoot := filepath.Join(StorageRoot(), systemDirName, trashDirName)
	if err := os.MkdirAll(trashRoot, 0o755); err != nil {
		return "", err
	}
	id := time.Now().UTC().Format("20060102T150405.000000000")
	dst := filepath.Join(trashRoot, "quarantine-"+s+"-"+id)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(src, filepath.Join(dst, s)); err != nil {
		_ = os.RemoveAll(dst)
		return "", fmt.Errorf("quarantine %s: %w", slug, err)
	}
	if strings.TrimSpace(reason) != "" {
		_ = os.WriteFile(filepath.Join(dst, "reason.txt"), []byte(reason+"\n"), 0o644)
	}
	return dst, nil
}

// PackageExists reports whether the mod's installed directory exists.
func PackageExists(slug string) bool {
	wd, err := ModDir(slug)
	if err != nil {
		return false
	}
	st, err := os.Stat(wd)
	return err == nil && st.IsDir()
}

// InstallResult describes a completed install.
type InstallResult struct {
	Dir         string
	SHA256      string
	Size        int64
	Manifest    models.ModManifest
	ManifestRaw []byte
}

// InstallPackage extracts a validated .kspm zip into <root>/<slug>, replacing
// any previous install. When preserveData is true the existing .data tree is
// carried into the new install (upgrades/rollback); when false it is left out
// (fresh installs).
//
// The archive is fully validated and extracted into .system/staging first. The
// existing tree is then renamed aside under .system/trash, the staged tree is
// renamed into place, and only then is the old tree removed. Any failure before
// the swap leaves the previous install untouched.
func InstallPackage(slug string, zipBytes []byte, preserveData bool) (*InstallResult, error) {
	mu := installLock(slug)
	mu.Lock()
	defer mu.Unlock()
	return installPackageLocked(slug, zipBytes, preserveData)
}

func installPackageLocked(slug string, zipBytes []byte, preserveData bool) (*InstallResult, error) {
	s, err := safeSlug(slug)
	if err != nil {
		return nil, err
	}
	root := StorageRoot()
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("create storage root: %w", err)
	}
	stagingRoot := filepath.Join(root, systemDirName, stagingDirName)
	if err := os.MkdirAll(stagingRoot, 0o755); err != nil {
		return nil, fmt.Errorf("create staging dir: %w", err)
	}
	staging, err := os.MkdirTemp(stagingRoot, s+"-")
	if err != nil {
		return nil, fmt.Errorf("create staging dir: %w", err)
	}
	defer os.RemoveAll(staging)

	if err := extractZipBytes(zipBytes, staging); err != nil {
		return nil, fmt.Errorf("extract .kspm: %w", err)
	}
	manifestRaw, err := readManifestFile(staging)
	if err != nil {
		return nil, err
	}
	manifest, err := models.ValidateManifest(manifestRaw, manifestValidationOptions(false))
	if err != nil {
		return nil, fmt.Errorf("invalid manifest: %w", err)
	}
	if err := verifyEntrypoints(staging, manifest); err != nil {
		return nil, err
	}

	dst := filepath.Join(root, s)
	var backup string
	if preserveData {
		oldData := filepath.Join(dst, dataDirName)
		if st, err := os.Stat(oldData); err == nil && st.IsDir() {
			if err := copyTree(oldData, filepath.Join(staging, dataDirName)); err != nil {
				return nil, fmt.Errorf("preserve .data: %w", err)
			}
		}
	}
	if st, err := os.Stat(dst); err == nil {
		if !st.IsDir() {
			return nil, fmt.Errorf("installed mod path %s is not a directory", dst)
		}
		trashRoot := filepath.Join(root, systemDirName, trashDirName)
		if err := os.MkdirAll(trashRoot, 0o755); err != nil {
			return nil, fmt.Errorf("create trash dir: %w", err)
		}
		backup, err = os.MkdirTemp(trashRoot, s+"-")
		if err != nil {
			return nil, fmt.Errorf("create trash dir: %w", err)
		}
		if err := os.Rename(dst, filepath.Join(backup, s)); err != nil {
			_ = os.RemoveAll(backup)
			return nil, fmt.Errorf("move previous install aside: %w", err)
		}
	}
	if err := os.Rename(staging, dst); err != nil {
		if backup != "" {
			_ = os.Rename(filepath.Join(backup, s), dst)
		}
		return nil, fmt.Errorf("commit install: %w", err)
	}
	if backup != "" {
		_ = os.RemoveAll(backup)
	}

	size, _ := PackageSize(s)
	sha, err := TreeSHA256(s)
	if err != nil {
		return nil, err
	}
	return &InstallResult{
		Dir:         dst,
		SHA256:      sha,
		Size:        size,
		Manifest:    manifest,
		ManifestRaw: manifestRaw,
	}, nil
}

func manifestValidationOptions(requireIdentity bool) models.ManifestValidationOptions {
	return models.ManifestValidationOptions{
		PanelVersion:    panelversion.Version,
		EngineVersion:   models.CurrentEngineVersion,
		SDKVersion:      models.CurrentSDKVersion,
		RequireIdentity: requireIdentity,
	}
}

func readManifestFile(dir string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(dir, manifestName))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, errors.New(".kspm package has no manifest.json at the archive root")
		}
		return nil, fmt.Errorf("read manifest.json: %w", err)
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, errors.New("manifest.json is empty")
	}
	return raw, nil
}

func verifyEntrypoints(dir string, m models.ModManifest) error {
	for _, rel := range []string{m.Entrypoints.Frontend, m.Entrypoints.Backend} {
		rel = strings.TrimSpace(rel)
		if rel == "" {
			continue
		}
		full := filepath.Join(dir, filepath.FromSlash(rel))
		st, err := os.Stat(full)
		if err != nil || st.IsDir() {
			return fmt.Errorf("manifest entrypoint %q is missing from the package", rel)
		}
	}
	return nil
}

// RemoveModDir deletes the installed tree and its snapshots. Idempotent.
func RemoveModDir(slug string) error {
	mu := installLock(slug)
	mu.Lock()
	defer mu.Unlock()
	s, err := safeSlug(slug)
	if err != nil {
		return err
	}
	root := StorageRoot()
	var firstErr error
	for _, p := range []string{
		filepath.Join(root, s),
		filepath.Join(root, systemDirName, snapshotDirName, s),
	} {
		if err := os.RemoveAll(p); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// SnapshotInfo is one rollback snapshot on disk.
type SnapshotInfo struct {
	ID        string          `json:"id"`
	Reason    string          `json:"reason,omitempty"`
	Version   string          `json:"version,omitempty"`
	Manifest  json.RawMessage `json:"manifest,omitempty"`
	Spec      json.RawMessage `json:"spec,omitempty"`
	SHA256    string          `json:"sha256"`
	CreatedAt string          `json:"created_at"`
}

// CreateSnapshot copies the current installed files (excluding .data) into
// .system/snapshots/<slug>/<timestamp>. The mod row's manifest/spec/version are
// recorded in snapshot.json so a rollback can restore the database fields too.
func CreateSnapshot(slug string, mod *models.Mod, reason string) (*SnapshotInfo, error) {
	mu := installLock(slug)
	mu.Lock()
	defer mu.Unlock()
	s, err := safeSlug(slug)
	if err != nil {
		return nil, err
	}
	src := filepath.Join(StorageRoot(), s)
	st, err := os.Stat(src)
	if err != nil {
		return nil, fmt.Errorf("snapshot source: %w", err)
	}
	if !st.IsDir() {
		return nil, errNotInstall
	}
	base := filepath.Join(StorageRoot(), systemDirName, snapshotDirName, s)
	if err := os.MkdirAll(base, 0o755); err != nil {
		return nil, fmt.Errorf("create snapshot dir: %w", err)
	}
	id := time.Now().UTC().Format("20060102T150405.000000000")
	dst := filepath.Join(base, id)
	filesDir := filepath.Join(dst, "files")
	if err := os.MkdirAll(filesDir, 0o755); err != nil {
		return nil, fmt.Errorf("create snapshot dir: %w", err)
	}
	if err := copyTreeFiltered(src, filesDir, func(rel string) bool {
		return rel == dataDirName || strings.HasPrefix(rel, dataDirName+"/") ||
			rel == systemDirName || strings.HasPrefix(rel, systemDirName+"/")
	}); err != nil {
		_ = os.RemoveAll(dst)
		return nil, fmt.Errorf("copy snapshot: %w", err)
	}
	sha, err := treeSHA256(filesDir)
	if err != nil {
		_ = os.RemoveAll(dst)
		return nil, err
	}
	info := SnapshotInfo{ID: id, Reason: reason, SHA256: sha, CreatedAt: timeNowUTC()}
	if mod != nil {
		info.Version = mod.Version
		info.Manifest = mod.Manifest
		info.Spec = mod.Spec
	}
	raw, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		_ = os.RemoveAll(dst)
		return nil, fmt.Errorf("marshal snapshot: %w", err)
	}
	if err := writeFileAtomic(filepath.Join(dst, snapshotMetaName), raw, 0o644); err != nil {
		_ = os.RemoveAll(dst)
		return nil, fmt.Errorf("write snapshot: %w", err)
	}
	pruneSnapshots(base)
	return &info, nil
}

// LoadSnapshot returns the newest snapshot (id == "") or the named snapshot.
func LoadSnapshot(slug, id string) (*SnapshotInfo, error) {
	s, err := safeSlug(slug)
	if err != nil {
		return nil, err
	}
	base := filepath.Join(StorageRoot(), systemDirName, snapshotDirName, s)
	if id == "" {
		entries, err := os.ReadDir(base)
		if err != nil {
			return nil, err
		}
		ids := make([]string, 0, len(entries))
		for _, e := range entries {
			if e.IsDir() {
				ids = append(ids, e.Name())
			}
		}
		if len(ids) == 0 {
			return nil, os.ErrNotExist
		}
		sort.Strings(ids)
		id = ids[len(ids)-1]
	}
	raw, err := os.ReadFile(filepath.Join(base, id, snapshotMetaName))
	if err != nil {
		return nil, err
	}
	var info SnapshotInfo
	if err := json.Unmarshal(raw, &info); err != nil {
		return nil, fmt.Errorf("parse snapshot: %w", err)
	}
	if info.ID == "" {
		info.ID = id
	}
	return &info, nil
}

// ListSnapshots returns snapshots newest first.
func ListSnapshots(slug string) ([]SnapshotInfo, error) {
	s, err := safeSlug(slug)
	if err != nil {
		return nil, err
	}
	base := filepath.Join(StorageRoot(), systemDirName, snapshotDirName, s)
	entries, err := os.ReadDir(base)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]SnapshotInfo, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		info, err := LoadSnapshot(s, e.Name())
		if err != nil {
			continue
		}
		out = append(out, *info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

// RestoreSnapshot swaps the snapshot's files back into place, preserving the
// current .data tree. The database row is restored by the caller from the
// returned metadata (manifest/spec/version).
func RestoreSnapshot(slug string, mod *models.Mod, id string) (*SnapshotInfo, error) {
	mu := installLock(slug)
	mu.Lock()
	defer mu.Unlock()
	s, err := safeSlug(slug)
	if err != nil {
		return nil, err
	}
	info, err := LoadSnapshot(s, id)
	if err != nil {
		return nil, err
	}
	snapDir := filepath.Join(StorageRoot(), systemDirName, snapshotDirName, s, info.ID)
	filesDir := filepath.Join(snapDir, "files")
	if _, err := os.Stat(filesDir); err != nil {
		return nil, fmt.Errorf("snapshot files missing: %w", err)
	}
	dst := filepath.Join(StorageRoot(), s)
	currentData := filepath.Join(dst, dataDirName)
	tmpData := ""
	if st, err := os.Stat(currentData); err == nil && st.IsDir() {
		tmpData = filepath.Join(StorageRoot(), systemDirName, stagingDirName, s+"-data-"+info.ID)
		if err := copyTree(currentData, tmpData); err != nil {
			return nil, fmt.Errorf("preserve .data: %w", err)
		}
		defer os.RemoveAll(tmpData)
	}
	trashRoot := filepath.Join(StorageRoot(), systemDirName, trashDirName)
	if err := os.MkdirAll(trashRoot, 0o755); err != nil {
		return nil, err
	}
	old, err := os.MkdirTemp(trashRoot, s+"-restore-")
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(dst); err == nil && st.IsDir() {
		if err := os.Rename(dst, filepath.Join(old, s)); err != nil {
			_ = os.RemoveAll(old)
			return nil, fmt.Errorf("move current install aside: %w", err)
		}
	}
	if err := copyTree(filesDir, dst); err != nil {
		_ = os.RemoveAll(dst)
		_ = os.Rename(filepath.Join(old, s), dst)
		_ = os.RemoveAll(old)
		return nil, fmt.Errorf("restore snapshot: %w", err)
	}
	if tmpData != "" {
		if err := copyTree(tmpData, filepath.Join(dst, dataDirName)); err != nil {
			_ = os.RemoveAll(dst)
			_ = os.Rename(filepath.Join(old, s), dst)
			_ = os.RemoveAll(old)
			return nil, fmt.Errorf("restore .data: %w", err)
		}
	}
	_ = os.RemoveAll(old)
	return info, nil
}

func pruneSnapshots(base string) {
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	ids := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			ids = append(ids, e.Name())
		}
	}
	if len(ids) <= maxSnapshotsPerMod {
		return
	}
	sort.Strings(ids)
	for _, id := range ids[:len(ids)-maxSnapshotsPerMod] {
		_ = os.RemoveAll(filepath.Join(base, id))
	}
}

// WritePackage streams the installed files as a .kspm zip (excluding .data and
// .system). manifest.json is written first.
func WritePackage(slug string, w io.Writer) error {
	s, err := safeSlug(slug)
	if err != nil {
		return err
	}
	src := filepath.Join(StorageRoot(), s)
	st, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return errNotInstall
	}
	zw := zip.NewWriter(w)
	written := false
	if manifest, err := os.ReadFile(filepath.Join(src, manifestName)); err == nil {
		if err := addZipEntry(zw, manifestName, manifest); err != nil {
			return err
		}
		written = true
	}
	err = filepath.WalkDir(src, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if rel == dataDirName || strings.HasPrefix(rel, dataDirName+"/") ||
			rel == systemDirName || strings.HasPrefix(rel, systemDirName+"/") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("refusing to export non-regular file %q", rel)
		}
		if written && rel == manifestName {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		written = true
		return addZipEntry(zw, rel, raw)
	})
	if err != nil {
		_ = zw.Close()
		return err
	}
	if !written {
		return errors.New("mod has no files to export")
	}
	if err := zw.Close(); err != nil {
		return fmt.Errorf("close zip: %w", err)
	}
	return nil
}

// OpenAsset opens a single file inside the installed tree. rel is a
// package-relative slash path; .data/.system and traversal are rejected. The
// caller owns the returned file.
func OpenAsset(slug, rel string) (*os.File, os.FileInfo, error) {
	wd, err := EnsureWorkDir(slug)
	if err != nil {
		return nil, nil, err
	}
	rel = strings.TrimSpace(rel)
	if rel == "" {
		return nil, nil, os.ErrNotExist
	}
	if strings.ContainsRune(rel, 0) || strings.Contains(rel, `\`) {
		return nil, nil, fmt.Errorf("unsafe asset path %q", rel)
	}
	clean := path.Clean(rel)
	if clean != rel || path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
		return nil, nil, fmt.Errorf("unsafe asset path %q", rel)
	}
	if clean == dataDirName || strings.HasPrefix(clean, dataDirName+"/") ||
		clean == systemDirName || strings.HasPrefix(clean, systemDirName+"/") ||
		clean == manifestName {
		return nil, nil, os.ErrNotExist
	}
	full := filepath.Join(wd, filepath.FromSlash(clean))
	if !strings.HasPrefix(full, wd+string(filepath.Separator)) {
		return nil, nil, fmt.Errorf("unsafe asset path %q", rel)
	}
	f, err := os.Open(full)
	if err != nil {
		return nil, nil, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	if st.IsDir() {
		_ = f.Close()
		return nil, nil, os.ErrNotExist
	}
	return f, st, nil
}

// ReadAsset is the byte-returning variant kept for internal callers.
func ReadAsset(slug, rel string) ([]byte, error) {
	f, _, err := OpenAsset(slug, rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

// PackageSize returns the total size of the installed files excluding .data and
// .system.
func PackageSize(slug string) (int64, error) {
	s, err := safeSlug(slug)
	if err != nil {
		return 0, err
	}
	src := filepath.Join(StorageRoot(), s)
	var total int64
	err = filepath.WalkDir(src, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, _ := filepath.Rel(src, p)
		rel = filepath.ToSlash(rel)
		if rel == dataDirName || strings.HasPrefix(rel, dataDirName+"/") ||
			rel == systemDirName || strings.HasPrefix(rel, systemDirName+"/") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	})
	return total, err
}

// TreeSHA256 hashes the installed files (paths + contents), excluding .data and
// .system, so two trees can be compared for integrity.
func TreeSHA256(slug string) (string, error) {
	s, err := safeSlug(slug)
	if err != nil {
		return "", err
	}
	return treeSHA256(filepath.Join(StorageRoot(), s))
}

func treeSHA256(root string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		if rel == dataDirName || strings.HasPrefix(rel, dataDirName+"/") ||
			rel == systemDirName || strings.HasPrefix(rel, systemDirName+"/") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		fmt.Fprintf(h, "f %s\n", rel)
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		if _, err := io.Copy(h, f); err != nil {
			_ = f.Close()
			return err
		}
		return f.Close()
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ScanInstalled returns the slugs with an installed directory under the
// current root. The .system tree and non-directories are ignored.
func ScanInstalled() ([]string, error) {
	root := StorageRoot()
	entries, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() || e.Name() == systemDirName {
			continue
		}
		if _, err := safeSlug(e.Name()); err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, e.Name(), manifestName)); err != nil {
			continue
		}
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out, nil
}

// CleanupStaging removes interrupted staging/trash trees. Called at boot.
func CleanupStaging() error {
	root := StorageRoot()
	var firstErr error
	for _, name := range []string{stagingDirName, trashDirName} {
		p := filepath.Join(root, systemDirName, name)
		entries, err := os.ReadDir(p)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		for _, e := range entries {
			if err := os.RemoveAll(filepath.Join(p, e.Name())); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

// RelocateStorage moves installed mods to newRoot and activates it. When
// migrate is false the move is refused if any mod is installed. The original
// trees are intentionally left in place after a successful copy so an admin can
// reclaim them manually; the panel never deletes the old root.
func RelocateStorage(repo interface {
	ModsStorageRoot() string
	SetModsStorageRoot(string) error
}, newRoot string, migrate bool) (int, error) {
	newRoot = strings.TrimSpace(newRoot)
	if err := ValidateStoragePath(newRoot); err != nil {
		return 0, err
	}
	newRoot = filepath.Clean(newRoot)
	oldRoot := filepath.Clean(StorageRoot())
	if newRoot == oldRoot {
		return 0, nil
	}
	slugs, err := ScanInstalled()
	if err != nil {
		return 0, err
	}
	if len(slugs) > 0 && !migrate {
		return 0, fmt.Errorf("%d installed mod(s) must be migrated; set migrate=true", len(slugs))
	}
	copied := 0
	if migrate {
		stageRoot := filepath.Join(newRoot, systemDirName, stagingDirName)
		if err := os.MkdirAll(stageRoot, 0o755); err != nil {
			return 0, fmt.Errorf("create staging dir: %w", err)
		}
		staged, err := os.MkdirTemp(stageRoot, "relocate-")
		if err != nil {
			return 0, err
		}
		defer os.RemoveAll(staged)
		for _, slug := range slugs {
			src, err := ModDir(slug)
			if err != nil {
				return copied, err
			}
			dst := filepath.Join(staged, slug)
			if err := copyTree(src, dst); err != nil {
				return copied, fmt.Errorf("copy %s: %w", slug, err)
			}
			oldHash, err := treeSHA256(src)
			if err != nil {
				return copied, err
			}
			newHash, err := treeSHA256(dst)
			if err != nil {
				return copied, err
			}
			if oldHash != newHash {
				return copied, fmt.Errorf("copy verification failed for %s", slug)
			}
		}

		// Snapshots are part of the mod store too: a pre-upgrade rollback must
		// survive a storage-root relocation. Stage them separately so the same
		// copy+verify barrier protects both trees.
		snapSrc := filepath.Join(oldRoot, systemDirName, snapshotDirName)
		snapStaged := filepath.Join(staged, "snapshots")
		var snapSlugs []string
		if st, serr := os.Stat(snapSrc); serr == nil && st.IsDir() {
			if err := copyTree(snapSrc, snapStaged); err != nil {
				return copied, fmt.Errorf("copy snapshots: %w", err)
			}
			oldHash, err := treeSHA256(snapSrc)
			if err != nil {
				return copied, err
			}
			newHash, err := treeSHA256(snapStaged)
			if err != nil {
				return copied, err
			}
			if oldHash != newHash {
				return copied, fmt.Errorf("snapshot copy verification failed")
			}
			entries, err := os.ReadDir(snapStaged)
			if err != nil {
				return copied, err
			}
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				dst := filepath.Join(newRoot, systemDirName, snapshotDirName, e.Name())
				if _, err := os.Stat(dst); err == nil {
					return copied, fmt.Errorf("destination snapshot already exists: %s", dst)
				}
				snapSlugs = append(snapSlugs, e.Name())
			}
		}

		for _, slug := range slugs {
			dst := filepath.Join(newRoot, slug)
			if _, err := os.Stat(dst); err == nil {
				return copied, fmt.Errorf("destination already exists: %s", dst)
			}
			if err := os.Rename(filepath.Join(staged, slug), dst); err != nil {
				return copied, fmt.Errorf("move %s into place: %w", slug, err)
			}
			copied++
		}
		if len(snapSlugs) > 0 {
			dstRoot := filepath.Join(newRoot, systemDirName, snapshotDirName)
			if err := os.MkdirAll(dstRoot, 0o755); err != nil {
				return copied, fmt.Errorf("create snapshot root: %w", err)
			}
			for _, slug := range snapSlugs {
				if err := os.Rename(filepath.Join(snapStaged, slug), filepath.Join(dstRoot, slug)); err != nil {
					return copied, fmt.Errorf("move snapshots for %s: %w", slug, err)
				}
			}
		}
	}
	if err := SetStorageRoot(newRoot); err != nil {
		return copied, err
	}
	if repo != nil {
		if err := repo.SetModsStorageRoot(newRoot); err != nil {
			return copied, fmt.Errorf("persist storage root: %w", err)
		}
	}
	_ = CleanupStaging()
	return copied, nil
}

// ---------------------------------------------------------------------------
// Zip helpers
// ---------------------------------------------------------------------------

// ValidatePackageZip validates a .kspm archive without extracting it.
func ValidatePackageZip(zipBytes []byte) error {
	r, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return fmt.Errorf("open zip: %w", err)
	}
	_, err = validateZipEntries(r.File)
	return err
}

func validateZipEntries(files []*zip.File) (map[string]struct{}, error) {
	if len(files) > maxPackageEntries {
		return nil, fmt.Errorf("package has %d entries (max %d)", len(files), maxPackageEntries)
	}
	seen := make(map[string]struct{}, len(files))
	lower := make(map[string]struct{}, len(files))
	var total uint64
	manifestSeen := false
	for _, f := range files {
		clean, err := safeArchivePath(f.Name)
		if err != nil {
			return nil, err
		}
		if _, dup := seen[clean]; dup {
			return nil, fmt.Errorf("package contains duplicate entry %q", f.Name)
		}
		seen[clean] = struct{}{}
		if _, dup := lower[strings.ToLower(clean)]; dup {
			return nil, fmt.Errorf("package contains case-colliding entry %q", f.Name)
		}
		lower[strings.ToLower(clean)] = struct{}{}
		if clean == manifestName {
			manifestSeen = true
		}
		mode := f.Mode()
		if mode&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("package entry %q is a symlink (not allowed)", f.Name)
		}
		if !mode.IsDir() && !mode.IsRegular() {
			return nil, fmt.Errorf("package entry %q is not a regular file", f.Name)
		}
		if !mode.IsDir() {
			if f.UncompressedSize64 > maxPackageFileBytes {
				return nil, fmt.Errorf("package entry %q is too large (%d bytes, max %d)", f.Name, f.UncompressedSize64, maxPackageFileBytes)
			}
			total += f.UncompressedSize64
			if total > maxPackageUncompressed {
				return nil, fmt.Errorf("package expands to more than %d bytes", maxPackageUncompressed)
			}
		}
	}
	if !manifestSeen {
		return nil, errors.New("package has no manifest.json at the archive root")
	}
	return seen, nil
}

// safeArchivePath converts a zip entry name into a safe zip-relative path.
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
		return "", fmt.Errorf("package entry %q escapes the install dir", name)
	}
	if len(clean) > maxPackagePathLength {
		return "", fmt.Errorf("package entry path is too long (%d bytes)", len(clean))
	}
	if len(clean) >= 2 && clean[1] == ':' {
		return "", fmt.Errorf("package entry %q uses a drive prefix", name)
	}
	if clean == dataDirName || strings.HasPrefix(clean, dataDirName+"/") ||
		clean == systemDirName || strings.HasPrefix(clean, systemDirName+"/") {
		return "", fmt.Errorf("package entry %q targets a reserved directory", name)
	}
	return clean, nil
}

func extractZipBytes(zipBytes []byte, dst string) error {
	r, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return fmt.Errorf("open zip: %w", err)
	}
	if _, err := validateZipEntries(r.File); err != nil {
		return err
	}
	var total int64
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		clean, err := safeArchivePath(f.Name)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, filepath.FromSlash(clean))
		if !strings.HasPrefix(target, dst+string(filepath.Separator)) {
			return fmt.Errorf("zip entry %q escapes install dir", f.Name)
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
		total += n
		if total > maxPackageUncompressed {
			_ = os.Remove(target)
			return fmt.Errorf("package expands to more than %d bytes", maxPackageUncompressed)
		}
	}
	return nil
}

// ReadManifestFromZip returns the manifest.json bytes from a .kspm. Only the
// canonical root manifest is accepted.
func ReadManifestFromZip(zipBytes []byte) ([]byte, error) {
	r, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, fmt.Errorf("open .kspm zip: %w", err)
	}
	if _, err := validateZipEntries(r.File); err != nil {
		return nil, fmt.Errorf("invalid .kspm package: %w", err)
	}
	for _, f := range r.File {
		if f.FileInfo().IsDir() || f.Name != manifestName {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(rc)
	}
	return nil, errors.New(".kspm zip has no manifest.json at the archive root")
}

// BuildPackageZip builds a .kspm from a manifest and additional files. Used by
// the built-in samples and tests; frontend builds its own stored zip.
func BuildPackageZip(manifest []byte, files map[string][]byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	if err := addZipEntry(zw, manifestName, manifest); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		clean, err := safeArchivePath(name)
		if err != nil {
			return nil, err
		}
		if err := addZipEntry(zw, clean, files[name]); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("close zip: %w", err)
	}
	return buf.Bytes(), nil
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

// IsZipBytes reports whether b starts with a zip local-file-header magic.
func IsZipBytes(b []byte) bool {
	return len(b) >= 4 && b[0] == 'P' && b[1] == 'K' && b[2] == 0x03 && b[3] == 0x04
}

func SHA256Bytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func writeFileAtomic(p string, data []byte, mode os.FileMode) error {
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func installLock(slug string) *sync.Mutex {
	v, _ := installLocks.LoadOrStore(slug, &sync.Mutex{})
	return v.(*sync.Mutex)
}

// EnsureWorkDirLocked is the concurrency-safe variant the engine uses.
func EnsureWorkDirLocked(slug string) (string, error) {
	mu := installLock(slug)
	mu.Lock()
	defer mu.Unlock()
	return EnsureWorkDir(slug)
}

// copyTree copies src into dst recursively.
func copyTree(src, dst string) error {
	return copyTreeFiltered(src, dst, nil)
}

func copyTreeFiltered(src, dst string, skip func(rel string) bool) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel != "." && skip != nil && skip(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dst, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("refusing to copy non-regular file %q", rel)
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			_ = out.Close()
			return err
		}
		return out.Close()
	})
}
