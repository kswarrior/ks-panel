package modengine

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/example/kspanel/internal/models"
)

type testZipEntry struct {
	name string
	data []byte
	mode os.FileMode
}

func buildTestZip(t *testing.T, entries []testZipEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		hdr := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			hdr.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("create zip entry %q: %v", e.name, err)
		}
		if _, err := w.Write(e.data); err != nil {
			t.Fatalf("write zip entry %q: %v", e.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func useTempStorageRoot(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "mods")
	if err := SetStorageRoot(root); err != nil {
		t.Fatalf("SetStorageRoot: %v", err)
	}
	return root
}

func testPackage(t *testing.T, version, frontend string) []byte {
	t.Helper()
	manifest := []byte(`{"name":"Demo","slug":"demo","version":"` + version + `",` +
		`"entrypoints":{"frontend":"frontend/bundle.js","backend":"backend/main.js"}}`)
	zipBytes, err := BuildPackageZip(manifest, map[string][]byte{
		"frontend/bundle.js": []byte(frontend),
		"backend/main.js":    []byte("export function start() { return \"" + version + "\"; }"),
	})
	if err != nil {
		t.Fatalf("BuildPackageZip: %v", err)
	}
	return zipBytes
}

func TestSafeArchivePath(t *testing.T) {
	ok := []string{"manifest.json", "backend/main.js", "a/b/c.txt", "dir/./file"}
	for _, name := range ok {
		if _, err := safeArchivePath(name); err != nil {
			t.Errorf("safeArchivePath(%q) = %v, want nil", name, err)
		}
	}
	bad := []string{"", "../evil", "a/../../evil", "/etc/passwd", `a\b`, ".data/x", ".system/x", "C:/evil", "a\x00b"}
	for _, name := range bad {
		if _, err := safeArchivePath(name); err == nil {
			t.Errorf("safeArchivePath(%q) = nil, want error", name)
		}
	}
}

func TestValidatePackageZipRejectsBadArchives(t *testing.T) {
	cases := []struct {
		name    string
		entries []testZipEntry
		want    string
	}{
		{"traversal", []testZipEntry{{name: "../evil.sh", data: []byte("x")}}, "escapes"},
		{"backslash", []testZipEntry{{name: `a\b.txt`, data: []byte("x")}}, "backslash"},
		{"duplicate", []testZipEntry{{name: "manifest.json", data: []byte("{}")}, {name: "manifest.json", data: []byte("{}")}}, "duplicate"},
		{"case collision", []testZipEntry{{name: "manifest.json", data: []byte("{}")}, {name: "Manifest.json", data: []byte("{}")}}, "case-colliding"},
		{"reserved", []testZipEntry{{name: ".data/secret", data: []byte("x")}}, "reserved"},
		{"symlink", []testZipEntry{{name: "link", data: []byte("/etc/passwd"), mode: os.ModeSymlink | 0o777}}, "symlink"},
		{"missing manifest", []testZipEntry{{name: "readme.txt", data: []byte("x")}}, "manifest.json"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidatePackageZip(buildTestZip(t, tc.entries))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestValidatePackageZipCaps(t *testing.T) {
	entries := make([]testZipEntry, 0, maxPackageEntries+1)
	for i := 0; i <= maxPackageEntries; i++ {
		entries = append(entries, testZipEntry{name: "f-" + strconv.Itoa(i) + ".txt", data: []byte("x")})
	}
	if err := ValidatePackageZip(buildTestZip(t, entries)); err == nil || !strings.Contains(err.Error(), "max") {
		t.Fatalf("entry cap: got %v", err)
	}

	big := make([]byte, maxPackageFileBytes+1)
	z := buildTestZip(t, []testZipEntry{
		{name: "manifest.json", data: []byte("{}")},
		{name: "bundle.js", data: big},
	})
	if err := ValidatePackageZip(z); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("file cap: got %v", err)
	}
}

func TestReadManifestFromZip(t *testing.T) {
	manifest := []byte(`{"name":"Demo","slug":"demo","version":"1.0.0"}`)
	z := buildTestZip(t, []testZipEntry{
		{name: "manifest.json", data: manifest},
		{name: "frontend/bundle.js", data: []byte("x")},
	})
	raw, err := ReadManifestFromZip(z)
	if err != nil {
		t.Fatalf("ReadManifestFromZip: %v", err)
	}
	if string(raw) != string(manifest) {
		t.Fatalf("manifest = %q, want %q", raw, manifest)
	}

	if _, err := ReadManifestFromZip(buildTestZip(t, []testZipEntry{
		{name: "../manifest.json", data: manifest},
	})); err == nil || !strings.Contains(err.Error(), "invalid .kspm package") {
		t.Fatalf("traversal package: got %v", err)
	}
	if _, err := ReadManifestFromZip(buildTestZip(t, []testZipEntry{
		{name: "readme.txt", data: []byte("x")},
	})); err == nil || !strings.Contains(err.Error(), "manifest.json") {
		t.Fatalf("missing manifest: got %v", err)
	}
}

func TestInstallPackageRoundTrip(t *testing.T) {
	root := useTempStorageRoot(t)
	res, err := InstallPackage("demo", testPackage(t, "1.0.0", "v1"), false)
	if err != nil {
		t.Fatalf("InstallPackage: %v", err)
	}
	if res.Manifest.Version != "1.0.0" || res.Dir != filepath.Join(root, "demo") {
		t.Fatalf("install result = %+v", res)
	}
	if !PackageExists("demo") {
		t.Fatal("PackageExists = false")
	}
	asset, err := ReadAsset("demo", "frontend/bundle.js")
	if err != nil || string(asset) != "v1" {
		t.Fatalf("ReadAsset = %q, %v", asset, err)
	}
	if err := os.MkdirAll(filepath.Join(root, "demo", dataDirName), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "demo", dataDirName, "state.json"), []byte("state"), 0o644); err != nil {
		t.Fatal(err)
	}
	hashBefore, err := TreeSHA256("demo")
	if err != nil {
		t.Fatalf("TreeSHA256: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "demo", dataDirName, "state.json"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	hashAfter, err := TreeSHA256("demo")
	if err != nil {
		t.Fatalf("TreeSHA256: %v", err)
	}
	if hashBefore != hashAfter {
		t.Fatal("TreeSHA256 changed after .data mutation; .data must be excluded")
	}

	var exported bytes.Buffer
	if err := WritePackage("demo", &exported); err != nil {
		t.Fatalf("WritePackage: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(exported.Bytes()), int64(exported.Len()))
	if err != nil {
		t.Fatalf("open exported zip: %v", err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
		if strings.HasPrefix(f.Name, dataDirName+"/") || strings.HasPrefix(f.Name, systemDirName+"/") {
			t.Errorf("export contains private path %q", f.Name)
		}
	}
	if !names["manifest.json"] || !names["frontend/bundle.js"] || !names["backend/main.js"] {
		t.Fatalf("export missing files: %#v", names)
	}
}

func TestInstallPackagePreservesDataOnUpgrade(t *testing.T) {
	root := useTempStorageRoot(t)
	if _, err := InstallPackage("demo", testPackage(t, "1.0.0", "v1"), false); err != nil {
		t.Fatalf("install v1: %v", err)
	}
	dataPath := filepath.Join(root, "demo", dataDirName, "keep.txt")
	if err := os.MkdirAll(filepath.Dir(dataPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dataPath, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallPackage("demo", testPackage(t, "2.0.0", "v2"), true); err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	if got, err := ReadAsset("demo", "frontend/bundle.js"); err != nil || string(got) != "v2" {
		t.Fatalf("frontend after upgrade = %q, %v", got, err)
	}
	if got, err := os.ReadFile(dataPath); err != nil || string(got) != "keep" {
		t.Fatalf(".data after upgrade = %q, %v", got, err)
	}

	// A fresh install (preserveData=false) must not carry .data across.
	if _, err := InstallPackage("demo", testPackage(t, "3.0.0", "v3"), false); err != nil {
		t.Fatalf("fresh install: %v", err)
	}
	if _, err := os.Stat(dataPath); !os.IsNotExist(err) {
		t.Fatalf(".data survived a fresh install: %v", err)
	}
}

func TestInstallPackageFailureLeavesPreviousTree(t *testing.T) {
	root := useTempStorageRoot(t)
	if _, err := InstallPackage("demo", testPackage(t, "1.0.0", "v1"), false); err != nil {
		t.Fatalf("install: %v", err)
	}
	sentinel := filepath.Join(root, "demo", "frontend", "bundle.js")
	if _, err := InstallPackage("demo", []byte("not a zip"), false); err == nil {
		t.Fatal("expected invalid zip error")
	}
	if got, err := os.ReadFile(sentinel); err != nil || string(got) != "v1" {
		t.Fatalf("previous install clobbered: %q, %v", got, err)
	}

	manifest := []byte(`{"name":"Demo","slug":"demo","version":"2.0.0","entrypoints":{"frontend":"missing.js"}}`)
	missing, err := BuildPackageZip(manifest, map[string][]byte{"frontend/bundle.js": []byte("x")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InstallPackage("demo", missing, false); err == nil || !strings.Contains(err.Error(), "missing from the package") {
		t.Fatalf("missing entrypoint: got %v", err)
	}
	if got, err := os.ReadFile(sentinel); err != nil || string(got) != "v1" {
		t.Fatalf("previous install clobbered after missing entrypoint: %q, %v", got, err)
	}
}

func TestSnapshotRestorePreservesData(t *testing.T) {
	root := useTempStorageRoot(t)
	if _, err := InstallPackage("demo", testPackage(t, "1.0.0", "v1"), false); err != nil {
		t.Fatalf("install: %v", err)
	}
	dataPath := filepath.Join(root, "demo", dataDirName, "state.txt")
	if err := os.MkdirAll(filepath.Dir(dataPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dataPath, []byte("before"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap, err := CreateSnapshot("demo", &models.Mod{Slug: "demo", Version: "1.0.0"}, "pre-upgrade")
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	if snap.ID == "" || !strings.Contains(snap.SHA256, "") {
		t.Fatalf("snapshot = %+v", snap)
	}
	if _, err := InstallPackage("demo", testPackage(t, "2.0.0", "v2"), true); err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	if err := os.WriteFile(dataPath, []byte("after"), 0o644); err != nil {
		t.Fatal(err)
	}
	restored, err := RestoreSnapshot("demo", nil, "")
	if err != nil {
		t.Fatalf("RestoreSnapshot: %v", err)
	}
	if restored.ID != snap.ID || restored.Version != "1.0.0" {
		t.Fatalf("restored metadata = %+v", restored)
	}
	if got, err := ReadAsset("demo", "frontend/bundle.js"); err != nil || string(got) != "v1" {
		t.Fatalf("frontend after restore = %q, %v", got, err)
	}
	if got, err := os.ReadFile(dataPath); err != nil || string(got) != "after" {
		t.Fatalf(".data after restore = %q, %v (rollback must not clobber live data)", got, err)
	}
	list, err := ListSnapshots("demo")
	if err != nil || len(list) != 1 || list[0].ID != snap.ID {
		t.Fatalf("ListSnapshots = %+v, %v", list, err)
	}
}

func TestOpenAssetRejectsPrivatePaths(t *testing.T) {
	root := useTempStorageRoot(t)
	if _, err := InstallPackage("demo", testPackage(t, "1.0.0", "v1"), false); err != nil {
		t.Fatalf("install: %v", err)
	}
	for _, rel := range []string{"../secret.txt", "/etc/passwd", "..", "", "manifest.json", ".data/state.json", ".system/staging/x"} {
		if f, _, err := OpenAsset("demo", rel); err == nil {
			f.Close()
			t.Errorf("OpenAsset(%q) succeeded, want error", rel)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "demo", ".data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "demo", ".data", "state.json"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadAsset("demo", ".data/state.json"); err == nil {
		t.Fatal("ReadAsset served .data")
	}
	if _, err := ReadAsset("demo", "frontend/bundle.js"); err != nil {
		t.Fatalf("ReadAsset normal asset: %v", err)
	}
}

func TestScanInstalledAndCleanupStaging(t *testing.T) {
	root := useTempStorageRoot(t)
	for _, slug := range []string{"beta", "alpha"} {
		dir := filepath.Join(root, slug)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "not-a-mod"), 0o755); err != nil {
		t.Fatal(err)
	}
	staging := filepath.Join(root, ".system", "staging", "alpha-interrupted")
	if err := os.MkdirAll(staging, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := ScanInstalled()
	if err != nil {
		t.Fatalf("ScanInstalled: %v", err)
	}
	if len(got) != 2 || got[0] != "alpha" || got[1] != "beta" {
		t.Fatalf("ScanInstalled = %v, want [alpha beta]", got)
	}
	if err := CleanupStaging(); err != nil {
		t.Fatalf("CleanupStaging: %v", err)
	}
	if _, err := os.Stat(staging); !os.IsNotExist(err) {
		t.Fatalf("staging survived cleanup: %v", err)
	}
	info, err := Info()
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	if info.Path != root || info.Mods != 2 || !info.Writable {
		t.Fatalf("Info = %+v", info)
	}
}

func TestValidateStoragePath(t *testing.T) {
	if err := ValidateStoragePath("relative/path"); err == nil {
		t.Fatal("relative path accepted")
	}
	if err := ValidateStoragePath("/"); err == nil {
		t.Fatal("filesystem root accepted")
	}
	dir := filepath.Join(t.TempDir(), "new-root")
	if err := ValidateStoragePath(dir); err != nil {
		t.Fatalf("valid path rejected: %v", err)
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		t.Fatalf("valid path not created: %v", err)
	}
}

type stubStorageRepo struct{ root string }

func (s *stubStorageRepo) ModsStorageRoot() string              { return s.root }
func (s *stubStorageRepo) SetModsStorageRoot(root string) error { s.root = root; return nil }

func TestRelocateStorageMigratesModsAndSnapshots(t *testing.T) {
	oldRoot := useTempStorageRoot(t)
	if _, err := InstallPackage("demo", testPackage(t, "1.0.0", "v1"), false); err != nil {
		t.Fatalf("install: %v", err)
	}
	dataPath := filepath.Join(oldRoot, "demo", dataDirName, "state.txt")
	if err := os.MkdirAll(filepath.Dir(dataPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dataPath, []byte("state"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap, err := CreateSnapshot("demo", &models.Mod{Slug: "demo", Version: "1.0.0"}, "move")
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	repo := &stubStorageRepo{root: oldRoot}
	newRoot := filepath.Join(t.TempDir(), "moved")
	moved, err := RelocateStorage(repo, newRoot, true)
	if err != nil {
		t.Fatalf("RelocateStorage: %v", err)
	}
	if moved != 1 {
		t.Fatalf("moved = %d, want 1", moved)
	}
	if StorageRoot() != newRoot {
		t.Fatalf("active root = %q, want %q", StorageRoot(), newRoot)
	}
	if repo.root != newRoot {
		t.Fatalf("persisted root = %q, want %q", repo.root, newRoot)
	}
	if !PackageExists("demo") {
		t.Fatal("mod missing from new root")
	}
	if got, err := ReadAsset("demo", "frontend/bundle.js"); err != nil || string(got) != "v1" {
		t.Fatalf("asset after relocation = %q, %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(newRoot, "demo", dataDirName, "state.txt")); err != nil || string(got) != "state" {
		t.Fatalf(".data after relocation = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(newRoot, ".system", "snapshots", "demo", snap.ID, "snapshot.json")); err != nil {
		t.Fatalf("snapshot not migrated: %v", err)
	}
	if _, err := os.Stat(filepath.Join(oldRoot, "demo")); err != nil {
		t.Fatalf("old tree should be left in place: %v", err)
	}
}

func TestRelocateStorageRequiresMigrate(t *testing.T) {
	useTempStorageRoot(t)
	if _, err := InstallPackage("demo", testPackage(t, "1.0.0", "v1"), false); err != nil {
		t.Fatalf("install: %v", err)
	}
	newRoot := filepath.Join(t.TempDir(), "moved")
	if _, err := RelocateStorage(&stubStorageRepo{}, newRoot, false); err == nil || !strings.Contains(err.Error(), "migrate=true") {
		t.Fatalf("err = %v, want migrate=true", err)
	}
}

func TestValidateInstalledAndQuarantine(t *testing.T) {
	root := useTempStorageRoot(t)
	if _, err := InstallPackage("demo", testPackage(t, "1.0.0", "v1"), false); err != nil {
		t.Fatalf("install: %v", err)
	}
	man, err := ValidateInstalled("demo")
	if err != nil {
		t.Fatalf("ValidateInstalled: %v", err)
	}
	if man.Version != "1.0.0" {
		t.Fatalf("manifest version = %q", man.Version)
	}
	if err := os.Remove(filepath.Join(root, "demo", "frontend", "bundle.js")); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateInstalled("demo"); err == nil || !strings.Contains(err.Error(), "missing from the package") {
		t.Fatalf("missing entrypoint: got %v", err)
	}
	qdir, err := QuarantineModDir("demo", "missing entrypoint")
	if err != nil {
		t.Fatalf("QuarantineModDir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(qdir, "demo", "manifest.json")); err != nil {
		t.Fatalf("quarantined tree missing: %v", err)
	}
	if PackageExists("demo") {
		t.Fatal("mod still in live root after quarantine")
	}
	if raw, err := os.ReadFile(filepath.Join(qdir, "reason.txt")); err != nil || !strings.Contains(string(raw), "missing entrypoint") {
		t.Fatalf("reason = %q, %v", raw, err)
	}
}

func TestPackageSizeExcludesPrivateTrees(t *testing.T) {
	root := useTempStorageRoot(t)
	if _, err := InstallPackage("demo", testPackage(t, "1.0.0", "12345"), false); err != nil {
		t.Fatalf("install: %v", err)
	}
	size, err := PackageSize("demo")
	if err != nil || size == 0 {
		t.Fatalf("PackageSize = %d, %v", size, err)
	}
	if err := os.MkdirAll(filepath.Join(root, "demo", ".data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "demo", ".data", "big.bin"), make([]byte, 1024), 0o644); err != nil {
		t.Fatal(err)
	}
	after, err := PackageSize("demo")
	if err != nil || after != size {
		t.Fatalf("PackageSize included .data: before=%d after=%d err=%v", size, after, err)
	}
}
