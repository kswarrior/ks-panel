package files

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/example/ksedge/internal/drivers"
)

// fakeExecDriver runs commands on the test host so the generic workload
// helpers (ls/find/stat/cat/mkdir/...) can be exercised without docker.
// Everything except Exec is inherited from the embedded nil Driver: any
// other call panics, which is exactly what we want a regression to do.
type fakeExecDriver struct {
	drivers.Driver
}

func (fakeExecDriver) Name() string { return "testexec" }

func (fakeExecDriver) Exec(ctx context.Context, name string, tty bool, cols, rows int, command []string) (*drivers.ExecSession, error) {
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	stdinR, stdinW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdin = stdinR
	cmd.Stdout = stdoutW
	cmd.Stderr = stderrW
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	// The child owns the read/write ends now; keeping our copies open
	// would make io.ReadAll hang after exit.
	_ = stdinR.Close()
	_ = stdoutW.Close()
	_ = stderrW.Close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	wait := func() (int, error) {
		werr := <-done
		if werr == nil {
			return 0, nil
		}
		if ee, ok := werr.(*exec.ExitError); ok {
			return ee.ExitCode(), werr
		}
		return -1, werr
	}
	return &drivers.ExecSession{
		Stdin:  stdinW,
		Stdout: stdoutR,
		Stderr: stderrR,
		Wait:   wait,
		Close: func() error {
			_ = stdinW.Close()
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			return nil
		},
	}, nil
}

// fakeGuestDriver proves the KVM-style driver (GuestFileAccess) is used for
// read/write instead of falling back to Exec.
type fakeGuestDriver struct {
	drivers.Driver
	read    string
	written bytes.Buffer
}

func (*fakeGuestDriver) Name() string { return "testguest" }

func (f *fakeGuestDriver) OpenGuestRead(ctx context.Context, name, path string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(f.read)), nil
}

func (f *fakeGuestDriver) OpenGuestWrite(ctx context.Context, name, path string) (io.WriteCloser, error) {
	return nopWriteCloser{Writer: &f.written}, nil
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

func init() {
	drivers.Register(fakeExecDriver{})
	drivers.Register(&fakeGuestDriver{read: "guest-data"})
}

func filesReq(t *testing.T, h http.Handler, method, query string, body io.Reader) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/api/edge/files?"+query, body)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func filesQuery(op, kind, name, path string) string {
	v := url.Values{}
	v.Set("op", op)
	v.Set("kind", kind)
	v.Set("name", name)
	v.Set("path", path)
	v.Set("token", "tok")
	return v.Encode()
}

func TestWorkloadFileOpsUseDriverExec(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "hello.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := Handler("tok")

	rec := filesReq(t, h, http.MethodGet, filesQuery("list", "testexec", "box", root), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "hello.txt") {
		t.Fatalf("list body missing hello.txt: %s", rec.Body.String())
	}

	file := filepath.Join(root, "hello.txt")
	rec = filesReq(t, h, http.MethodGet, filesQuery("read", "testexec", "box", file), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("read status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); got != "hi" {
		t.Fatalf("read body = %q, want %q", got, "hi")
	}

	rec = filesReq(t, h, http.MethodPost, filesQuery("write", "testexec", "box", file), strings.NewReader("updated"))
	if rec.Code != http.StatusOK {
		t.Fatalf("write status = %d, body = %s", rec.Code, rec.Body.String())
	}
	b, err := os.ReadFile(file)
	if err != nil || string(b) != "updated" {
		t.Fatalf("file after write = %q, err = %v", string(b), err)
	}

	dir := filepath.Join(root, "sub")
	rec = filesReq(t, h, http.MethodPost, filesQuery("mkdir", "testexec", "box", dir), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("mkdir status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		t.Fatalf("mkdir did not create %s: %v", dir, err)
	}

	renamed := filepath.Join(root, "renamed.txt")
	v := url.Values{}
	v.Set("op", "rename")
	v.Set("kind", "testexec")
	v.Set("name", "box")
	v.Set("path", file)
	v.Set("to", renamed)
	v.Set("token", "tok")
	rec = filesReq(t, h, http.MethodPost, v.Encode(), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("rename status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(renamed); err != nil {
		t.Fatalf("rename target missing: %v", err)
	}

	statJSON := filesReq(t, h, http.MethodGet, filesQuery("stat", "testexec", "box", renamed), nil)
	if statJSON.Code != http.StatusOK {
		t.Fatalf("stat status = %d, body = %s", statJSON.Code, statJSON.Body.String())
	}
	var st Entry
	if err := json.Unmarshal(statJSON.Body.Bytes(), &st); err != nil {
		t.Fatalf("stat JSON: %v", err)
	}
	if st.Name != "renamed.txt" || st.IsDir {
		t.Fatalf("stat = %+v", st)
	}

	rec = filesReq(t, h, http.MethodDelete, filesQuery("delete", "testexec", "box", renamed), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(renamed); !os.IsNotExist(err) {
		t.Fatalf("delete left %s behind: %v", renamed, err)
	}
}

func TestWorkloadGuestFileAccessSkipsExec(t *testing.T) {
	h := Handler("tok")
	file := "/guest/path.txt"

	rec := filesReq(t, h, http.MethodGet, filesQuery("read", "testguest", "vm", file), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("guest read status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); got != "guest-data" {
		t.Fatalf("guest read = %q", got)
	}

	rec = filesReq(t, h, http.MethodPost, filesQuery("write", "testguest", "vm", file), strings.NewReader("new-data"))
	if rec.Code != http.StatusOK {
		t.Fatalf("guest write status = %d, body = %s", rec.Code, rec.Body.String())
	}
	g := drivers.Registry["testguest"].(*fakeGuestDriver)
	if got := g.written.String(); got != "new-data" {
		t.Fatalf("guest write = %q", got)
	}
}

func TestWorkloadRejectsUnknownKind(t *testing.T) {
	h := Handler("tok")
	rec := filesReq(t, h, http.MethodGet, filesQuery("list", "nope", "box", "/"), nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "unsupported instance kind") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestDecodeLSPortableStat(t *testing.T) {
	raw := []byte("S\n-rw-r--r--|8|1776231666|regular file|/etc/alpine-release\ndrwxr-xr-x|4096|1776269392|directory|/etc/apk\n")
	entries, ok := decodeLS(raw)
	if !ok {
		t.Fatal("decodeLS rejected portable stat output")
	}
	if len(entries) != 2 {
		t.Fatalf("got %d entries, want 2", len(entries))
	}
	if entries[0].Name != "alpine-release" || entries[0].IsDir || entries[0].Mode != 0o644 || entries[0].ModTime != 1776231666 || entries[0].Size != 8 {
		t.Fatalf("unexpected file entry: %+v", entries[0])
	}
	if entries[1].Name != "apk" || !entries[1].IsDir || entries[1].Mode != 0o755 || entries[1].ModTime != 1776269392 || entries[1].Size != 4096 {
		t.Fatalf("unexpected dir entry: %+v", entries[1])
	}
}

func TestDecodeLSGNU(t *testing.T) {
	raw := []byte("G\ndrwxr-xr-x 2 root root 4096 1700000000 dir name\n")
	entries, ok := decodeLS(raw)
	if !ok || len(entries) != 1 {
		t.Fatalf("decodeLS GNU: ok=%v entries=%d", ok, len(entries))
	}
	if entries[0].Name != "dir name" || !entries[0].IsDir || entries[0].Mode != 0o755 {
		t.Fatalf("unexpected GNU entry: %+v", entries[0])
	}
	if _, ok := decodeLS([]byte("garbage\n")); ok {
		t.Fatal("decodeLS accepted output without a marker")
	}
}

// TestWorkloadListBusyBoxFallback forces the GNU probe to fail (BusyBox
// alpine rejects --time-style) and proves the portable stat path still
// yields every entry, including dotfiles and names with spaces.
func TestWorkloadListBusyBoxFallback(t *testing.T) {
	shim := t.TempDir()
	script := "#!/bin/sh\nfor a in \"$@\"; do case \"$a\" in --time-style=*) exit 1;; esac; done\nexec /bin/ls \"$@\"\n"
	if err := os.WriteFile(filepath.Join(shim, "ls"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", shim+":"+os.Getenv("PATH"))

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "hello world.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".hidden"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	rec := filesReq(t, Handler("tok"), http.MethodGet, filesQuery("list", "testexec", "box", root), nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"hello world.txt", ".hidden", "sub"} {
		if !strings.Contains(body, want) {
			t.Fatalf("fallback list missing %q: %s", want, body)
		}
	}
}
