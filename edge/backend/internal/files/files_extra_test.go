package files

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestJobRegistryLifecycleOwnerAndCancel(t *testing.T) {
	reg := &jobRegistry{jobs: make(map[string]*fileJob)}
	started := make(chan struct{})
	job, err := reg.startJob("host\x00box", "archive", func(ctx context.Context, p *jobProgress) (map[string]any, error) {
		p.SetTotal(2)
		p.Add(10)
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	if err != nil {
		t.Fatalf("startJob: %v", err)
	}
	<-started
	snap := job.snapshot()
	if snap.State != jobStateRunning {
		t.Fatalf("state = %q, want running", snap.State)
	}
	if snap.Processed != 1 || snap.Bytes != 10 || snap.Total != 2 {
		t.Fatalf("progress = %+v, want processed=1 bytes=10 total=2", snap)
	}
	if _, ok := reg.get(snap.ID, "host\x00other"); ok {
		t.Fatal("owner mismatch must not expose the job")
	}
	if _, ok := reg.get(snap.ID, "host\x00box"); !ok {
		t.Fatal("owner lookup failed")
	}
	job.cancelJob()
	select {
	case <-job.finished:
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled job did not finish")
	}
	if state := job.snapshot().State; state != jobStateCancelled {
		t.Fatalf("state after cancel = %q, want cancelled", state)
	}
}

func TestJobRegistryRejectsAboveConcurrencyCap(t *testing.T) {
	reg := &jobRegistry{jobs: make(map[string]*fileJob)}
	release := make(chan struct{})
	jobs := make([]*fileJob, 0, jobMaxConcurrent)
	for i := 0; i < jobMaxConcurrent; i++ {
		job, err := reg.startJob("owner", "extract", func(ctx context.Context, p *jobProgress) (map[string]any, error) {
			<-release
			return map[string]any{"ok": true}, nil
		})
		if err != nil {
			t.Fatalf("startJob %d: %v", i, err)
		}
		jobs = append(jobs, job)
	}
	if _, err := reg.startJob("owner", "extract", func(ctx context.Context, p *jobProgress) (map[string]any, error) {
		return nil, nil
	}); !errors.Is(err, errTooManyJobs) {
		t.Fatalf("fifth start error = %v, want errTooManyJobs", err)
	}
	close(release)
	for _, job := range jobs {
		select {
		case <-job.finished:
		case <-time.After(2 * time.Second):
			t.Fatal("job did not finish after release")
		}
		if state := job.snapshot().State; state != jobStateDone {
			t.Fatalf("state = %q, want done", state)
		}
	}
}

func TestExtractZipRejectsZipSlipAndSymlinks(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "evil.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	add := func(name, body string, mode os.FileMode) {
		t.Helper()
		hdr := &zip.FileHeader{Name: name, Method: zip.Store}
		hdr.SetMode(mode)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("zip %s: %v", name, err)
		}
		if _, err := io.WriteString(w, body); err != nil {
			t.Fatalf("zip body %s: %v", name, err)
		}
	}
	add("../../escape.txt", "pwn", 0o644)
	add("link", "/etc/passwd", os.ModeSymlink|0o777)
	add("ok.txt", "fine", 0o644)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	outside := t.TempDir()
	dest := filepath.Join(outside, "dest")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dest, "escape-dir")); err != nil {
		t.Fatal(err)
	}
	// A member under a pre-existing symlinked directory must be skipped, not
	// written through the link to the outside tree.
	z2Path := filepath.Join(t.TempDir(), "linkdir.zip")
	f2, err := os.Create(z2Path)
	if err != nil {
		t.Fatal(err)
	}
	zw2 := zip.NewWriter(f2)
	hdr := &zip.FileHeader{Name: "escape-dir/pwn.txt", Method: zip.Store}
	hdr.SetMode(0o644)
	w, err := zw2.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(w, "pwn")
	if err := zw2.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f2.Close()

	n, err := extractZip(zipPath, dest)
	if err != nil {
		t.Fatalf("extractZip: %v", err)
	}
	if n != 1 {
		t.Fatalf("extracted %d entries, want 1", n)
	}
	if got, err := os.ReadFile(filepath.Join(dest, "ok.txt")); err != nil || string(got) != "fine" {
		t.Fatalf("ok.txt = %q, %v", got, err)
	}
	if _, err := os.Lstat(filepath.Join(dest, "link")); !os.IsNotExist(err) {
		t.Fatalf("symlink entry was materialised (err=%v)", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(outside), "escape.txt")); !os.IsNotExist(err) {
		t.Fatalf("zip-slip escaped the destination (err=%v)", err)
	}

	if _, err := extractZip(z2Path, dest); err != nil {
		t.Fatalf("extractZip linkdir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "pwn.txt")); !os.IsNotExist(err) {
		t.Fatalf("write escaped through a symlinked directory (err=%v)", err)
	}
}

func TestExtractTarGzSkipsLinksAndWritesRegularFiles(t *testing.T) {
	src := filepath.Join(t.TempDir(), "arch.tar.gz")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	write := func(hdr *tar.Header, body string) {
		t.Helper()
		hdr.Mode = 0o644
		if hdr.Typeflag == tar.TypeDir {
			hdr.Mode = 0o755
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if body != "" {
			if _, err := io.WriteString(tw, body); err != nil {
				t.Fatal(err)
			}
		}
	}
	write(&tar.Header{Name: "dir/", Typeflag: tar.TypeDir}, "")
	write(&tar.Header{Name: "dir/file.txt", Typeflag: tar.TypeReg, Size: int64(len("data"))}, "data")
	write(&tar.Header{Name: "evil-link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"}, "")
	write(&tar.Header{Name: "hard-link", Typeflag: tar.TypeLink, Linkname: "dir/file.txt"}, "")
	write(&tar.Header{Name: "fifo", Typeflag: tar.TypeFifo}, "")
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	dest := t.TempDir()
	n, err := extractTarGz(src, dest)
	if err != nil {
		t.Fatalf("extractTarGz: %v", err)
	}
	if n != 1 {
		t.Fatalf("extracted %d files, want 1", n)
	}
	if got, err := os.ReadFile(filepath.Join(dest, "dir", "file.txt")); err != nil || string(got) != "data" {
		t.Fatalf("file = %q, %v", got, err)
	}
	for _, name := range []string{"evil-link", "hard-link", "fifo"} {
		if _, err := os.Lstat(filepath.Join(dest, name)); !os.IsNotExist(err) {
			t.Fatalf("%s was materialised (err=%v)", name, err)
		}
	}
}

func TestHostDownloadStreamsTarGzAndSkipsInternalNames(t *testing.T) {
	root := t.TempDir()
	base := filepath.Base(root)
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "b.txt"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(root, "secret-link")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, uploadTmpPrefix+"half"), []byte("tmp"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, trashPrefix+"old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, trashPrefix+"old", "junk"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/edge/files?op=download", nil)
	downloadHost(rec, req, root, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/gzip" {
		t.Fatalf("content-type = %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, base+".tar.gz") {
		t.Fatalf("content-disposition = %q", cd)
	}
	gz, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("gzip: %v", err)
	}
	tr := tar.NewReader(gz)
	seen := map[string]bool{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("tar: %v", err)
		}
		seen[hdr.Name] = true
	}
	for _, want := range []string{base + "/", base + "/a.txt", base + "/sub/", base + "/sub/b.txt"} {
		if !seen[want] {
			t.Errorf("missing tar entry %q (seen %v)", want, seen)
		}
	}
	for name := range seen {
		if strings.Contains(name, "secret-link") || strings.Contains(name, uploadTmpPrefix) || strings.Contains(name, trashPrefix) {
			t.Errorf("internal/symlink entry leaked into download: %q", name)
		}
	}
}

func TestSearchHostSkipsInternalNames(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "keep.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, uploadTmpPrefix+"partial.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	trashDir := filepath.Join(root, trashPrefix+"old")
	if err := os.MkdirAll(trashDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(trashDir, "hidden.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	searchHost(rec, root, "txt", 50)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", rec.Code, rec.Body.String())
	}
	var got struct {
		Entries []struct {
			Path string `json:"path"`
			Name string `json:"name"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("json: %v", err)
	}
	if len(got.Entries) != 1 || got.Entries[0].Name != "keep.txt" {
		t.Fatalf("entries = %+v, want only keep.txt", got.Entries)
	}
}

func TestUsageHostReportsRealFilesystem(t *testing.T) {
	rec := httptest.NewRecorder()
	usageHost(rec, t.TempDir())
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("json: %v", err)
	}
	if got["supported"] == true {
		if total, ok := got["total_bytes"].(float64); !ok || total <= 0 {
			t.Fatalf("total_bytes = %v", got["total_bytes"])
		}
	} else if reason, _ := got["reason"].(string); reason == "" {
		t.Fatalf("unsupported usage has no reason: %v", got)
	}
}

func TestWriteHostFileStagedAtomicLimitAndSymlinkFollow(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "app.conf")
	if err := os.WriteFile(target, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	consumed, err := writeHostFileStaged(target, bytes.NewReader([]byte("too-long")), 3)
	if !consumed || !errors.Is(err, errFileTooLarge) {
		t.Fatalf("limit write = consumed:%v err:%v, want consumed errFileTooLarge", consumed, err)
	}
	if got, _ := os.ReadFile(target); string(got) != "old" {
		t.Fatalf("failed write changed target to %q", got)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, uploadTmpPrefix+"*")); len(left) != 0 {
		t.Fatalf("temp files left behind: %v", left)
	}
	consumed, err = writeHostFileStaged(target, strings.NewReader("new"), 0)
	if !consumed || err != nil {
		t.Fatalf("write = consumed:%v err:%v", consumed, err)
	}
	if got, _ := os.ReadFile(target); string(got) != "new" {
		t.Fatalf("target = %q, want new", got)
	}

	realDir := t.TempDir()
	realTarget := filepath.Join(realDir, "real.conf")
	if err := os.WriteFile(realTarget, []byte("real-old"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "linked.conf")
	if err := os.Symlink(realTarget, link); err != nil {
		t.Fatal(err)
	}
	if _, err := writeHostFileStaged(link, strings.NewReader("via-link"), 0); err != nil {
		t.Fatalf("symlink write: %v", err)
	}
	if got, _ := os.ReadFile(realTarget); string(got) != "via-link" {
		t.Fatalf("symlink target = %q, want via-link", got)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("write replaced the symlink itself (err=%v mode=%v)", err, fi.Mode())
	}
}

func TestValidateArchivePicksRejectsTraversal(t *testing.T) {
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "ok"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := validateArchivePicks(src, []string{"ok", "ok/nested.txt"}); err != nil {
		t.Fatalf("valid picks rejected: %v", err)
	}
	for _, bad := range []string{"../outside", "ok/../../outside", "./../outside"} {
		if err := validateArchivePicks(src, []string{bad}); err == nil {
			t.Errorf("pick %q was accepted", bad)
		}
	}
}
