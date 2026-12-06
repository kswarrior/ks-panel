package execrpc

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/example/ksedge/internal/drivers"
)

// fakeExecDriver embeds the interface so only Name and Exec need real
// implementations; the handler never touches the other lifecycle methods.
type fakeExecDriver struct {
	drivers.Driver
	code    int
	waitErr error
}

func (d *fakeExecDriver) Name() string { return "testexecrpc" }

func (d *fakeExecDriver) Exec(ctx context.Context, name string, tty bool, cols, rows int, command []string) (*drivers.ExecSession, error) {
	return &drivers.ExecSession{
		Stdout: io.NopCloser(strings.NewReader("out\n")),
		Stderr: io.NopCloser(strings.NewReader("err\n")),
		Wait:   func() (int, error) { return d.code, d.waitErr },
		Close:  func() error { return nil },
	}, nil
}

func postExec(t *testing.T, d *fakeExecDriver, token string) Response {
	t.Helper()
	drivers.Register(d)
	body, err := json.Marshal(Request{Token: token, Kind: d.Name(), Name: "mc", Command: "true"})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/edge/exec", strings.NewReader(string(body)))
	rec := httptest.NewRecorder()
	Handler(token).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v body=%s", err, rec.Body.String())
	}
	return resp
}

// TestExecRPCPreservesNonZeroExitCode covers drivers like KVM whose Wait
// reports the exit code directly instead of wrapping it in *exec.ExitError.
func TestExecRPCPreservesNonZeroExitCode(t *testing.T) {
	resp := postExec(t, &fakeExecDriver{code: 7}, "tok")
	if !resp.OK {
		t.Fatalf("ok = false error=%q", resp.Error)
	}
	if resp.ExitCode != 7 {
		t.Fatalf("exit code = %d, want 7", resp.ExitCode)
	}
	if resp.Stdout != "out\n" || resp.Stderr != "err\n" {
		t.Fatalf("stdout=%q stderr=%q", resp.Stdout, resp.Stderr)
	}
}

// TestExecRPCAppendsRealWaitError keeps the distinction between a normal
// non-zero exit and a transport/timeout failure.
func TestExecRPCAppendsRealWaitError(t *testing.T) {
	resp := postExec(t, &fakeExecDriver{code: -1, waitErr: io.ErrUnexpectedEOF}, "tok")
	if resp.ExitCode != 0 {
		t.Fatalf("exit code = %d, want 0 for unknown", resp.ExitCode)
	}
	if !strings.Contains(resp.Stderr, io.ErrUnexpectedEOF.Error()) {
		t.Fatalf("stderr = %q, want wait error appended", resp.Stderr)
	}
}
