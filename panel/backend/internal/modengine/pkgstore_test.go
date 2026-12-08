package modengine

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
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

func writeTestZipFile(t *testing.T, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "mod.kspm")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatalf("write test zip: %v", err)
	}
	return p
}

func TestSafeArchivePath(t *testing.T) {
	ok := []string{"manifest.json", "backend/main.js", "a/b/c.txt", "dir/./file"}
	for _, name := range ok {
		if _, err := safeArchivePath(name); err != nil {
			t.Errorf("safeArchivePath(%q) = %v, want nil", name, err)
		}
	}
	bad := []string{"", "../evil", "a/../../evil", "/etc/passwd", `a\b`, ".ksextracted", "C:/evil", "a\x00b"}
	for _, name := range bad {
		if _, err := safeArchivePath(name); err == nil {
			t.Errorf("safeArchivePath(%q) = nil, want error", name)
		}
	}
}

func TestValidatePackageZipRejectsTraversal(t *testing.T) {
	z := buildTestZip(t, []testZipEntry{{name: "../evil.sh", data: []byte("x")}})
	if err := ValidatePackageZip(z); err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("expected traversal rejection, got %v", err)
	}
}

func TestValidatePackageZipRejectsDuplicatePaths(t *testing.T) {
	z := buildTestZip(t, []testZipEntry{
		{name: "manifest.json", data: []byte("{}")},
		{name: "manifest.json", data: []byte("{}")},
	})
	if err := ValidatePackageZip(z); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate rejection, got %v", err)
	}
}

func TestValidatePackageZipRejectsSymlink(t *testing.T) {
	z := buildTestZip(t, []testZipEntry{
		{name: "link", data: []byte("/etc/passwd"), mode: os.ModeSymlink | 0o777},
	})
	if err := ValidatePackageZip(z); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected symlink rejection, got %v", err)
	}
}

func TestValidatePackageZipEntryCap(t *testing.T) {
	entries := make([]testZipEntry, 0, maxPackageEntries+1)
	for i := 0; i <= maxPackageEntries; i++ {
		entries = append(entries, testZipEntry{name: "f" + strings.Repeat("0", 5) + ".txt", data: []byte("x")})
	}
	// Make unique names (the repeat above collides); use a simple index instead.
	for i := range entries {
		entries[i].name = "file-" + strconv.Itoa(i) + ".txt"
	}
	z := buildTestZip(t, entries)
	if err := ValidatePackageZip(z); err == nil || !strings.Contains(err.Error(), "max") {
		t.Fatalf("expected entry cap rejection, got %v", err)
	}
}

func TestValidatePackageZipFileCap(t *testing.T) {
	big := make([]byte, maxPackageFileBytes+1)
	z := buildTestZip(t, []testZipEntry{{name: "bundle.js", data: big}})
	if err := ValidatePackageZip(z); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("expected per-file cap rejection, got %v", err)
	}
}

func TestExtractZipToNormalisesModes(t *testing.T) {
	z := buildTestZip(t, []testZipEntry{
		{name: "manifest.json", data: []byte("{}"), mode: 0o777},
		{name: "backend/main.js", data: []byte("1"), mode: 0o755},
	})
	p := writeTestZipFile(t, z)
	dst := t.TempDir()
	if err := extractZipTo(p, dst); err != nil {
		t.Fatalf("extractZipTo: %v", err)
	}
	st, err := os.Stat(filepath.Join(dst, "backend", "main.js"))
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o644 {
		t.Fatalf("extracted file mode = %o, want 644", st.Mode().Perm())
	}
	data, err := os.ReadFile(filepath.Join(dst, "manifest.json"))
	if err != nil || string(data) != "{}" {
		t.Fatalf("manifest content = %q, %v", data, err)
	}
}

func TestExtractZipToIsAllOrNothing(t *testing.T) {
	z := buildTestZip(t, []testZipEntry{
		{name: "ok.txt", data: []byte("ok")},
		{name: "../escape.txt", data: []byte("bad")},
	})
	p := writeTestZipFile(t, z)
	dst := t.TempDir()
	if err := extractZipTo(p, dst); err == nil {
		t.Fatal("expected traversal error")
	}
	if _, err := os.Stat(filepath.Join(dst, "ok.txt")); !os.IsNotExist(err) {
		t.Fatalf("partial extraction occurred: %v", err)
	}
}

func TestEnsureWorkDirKeepsPreviousTreeOnBadPackage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("KSPANEL_DB_TYPE", "sqlite")
	t.Setenv("KSPANEL_DB_DSN", "")
	t.Setenv("KSPANEL_DB", filepath.Join(dir, "kspanel.db"))

	pkg, err := PackagePath("demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(pkg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pkg, []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	wd, err := WorkDir("demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(wd, "backend"), 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(wd, "backend", "main.js")
	if err := os.WriteFile(sentinel, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := EnsureWorkDir("demo"); err == nil {
		t.Fatal("expected extraction error")
	}
	data, err := os.ReadFile(sentinel)
	if err != nil || string(data) != "old" {
		t.Fatalf("previous workdir was clobbered: %q, %v", data, err)
	}
}

func TestReadAssetRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("KSPANEL_DB_TYPE", "sqlite")
	t.Setenv("KSPANEL_DB_DSN", "")
	t.Setenv("KSPANEL_DB", filepath.Join(dir, "kspanel.db"))

	wd, err := WorkDir("demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(wd, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"../secret.txt", "/etc/passwd", "..", ""} {
		if _, err := ReadAsset("demo", rel); err == nil {
			t.Errorf("ReadAsset(%q) succeeded, want error", rel)
		}
	}
	if _, err := ReadAsset("demo", "ok.txt"); !os.IsNotExist(err) {
		t.Errorf("ReadAsset(ok.txt) = %v, want not-exist", err)
	}
}

func TestReadManifestFromZipRejectsBomb(t *testing.T) {
	z := buildTestZip(t, []testZipEntry{
		{name: "manifest.json", data: []byte(`{"name":"x"}`)},
		{name: "bomb.bin", data: make([]byte, maxPackageFileBytes+1)},
	})
	if _, _, err := ReadManifestFromZip(z); err == nil || !strings.Contains(err.Error(), "invalid .kspm package") {
		t.Fatalf("expected bomb rejection, got %v", err)
	}
}
