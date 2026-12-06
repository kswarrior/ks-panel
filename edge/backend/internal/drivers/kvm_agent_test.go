package drivers

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeVirsh installs a `virsh` shim that speaks just enough of the
// qemu-agent-command protocol to exercise the KVM exec/file paths without a
// real libvirt or guest agent. State lives under $KS_FAKE_STATE so each test
// gets an isolated poll counter / written file.
const fakeVirsh = `#!/bin/sh
set -eu
payload="${5:-}"
state="$KS_FAKE_STATE"
case "$payload" in
  *guest-exec-status*)
    n=0
    [ -f "$state/polls" ] && n=$(cat "$state/polls")
    n=$((n+1))
    printf '%s' "$n" > "$state/polls"
    if [ "$n" -lt 2 ]; then
      printf '%s\n' '{"return":{"exited":false}}'
    else
      printf '%s\n' '{"return":{"exited":true,"exitcode":0,"out-data":"aGVsbG8K","err-data":"ZXJyCg=="}}'
    fi
    ;;
  *guest-exec*)
    printf '%s\n' '{"return":{"pid":4242}}'
    ;;
  *guest-file-open*)
    printf '%s\n' '{"return":9}'
    ;;
  *guest-file-read*)
    printf '%s\n' '{"return":{"count":3,"buf-b64":"YWJj","eof":true}}'
    ;;
  *guest-file-write*)
    b64=$(printf '%s' "$payload" | sed -n 's/.*"buf-b64":"\([^"]*\)".*/\1/p')
    chunk=$(printf '%s' "$b64" | base64 -d)
    printf '%s' "$chunk" >> "$state/written"
    n=$(printf '%s' "$chunk" | wc -c | tr -d ' ')
    printf '{"return":{"count":%s}}\n' "$n"
    ;;
  *guest-file-close*)
    printf '%s\n' '{"return":{}}'
    ;;
  *)
    printf '%s\n' '{"return":{}}'
    ;;
esac
`

func installFakeVirsh(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	state := filepath.Join(dir, "state")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "virsh"), []byte(fakeVirsh), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KS_FAKE_STATE", state)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return state
}

func TestKVMExecUsesGuestAgent(t *testing.T) {
	installFakeVirsh(t)
	d := newKVM()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	sess, err := d.Exec(ctx, "vm", false, 0, 0, []string{"/bin/sh", "-c", "echo hello"})
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
	defer sess.Close()
	stdout, err := io.ReadAll(sess.Stdout)
	if err != nil {
		t.Fatalf("read stdout: %v", err)
	}
	stderr, err := io.ReadAll(sess.Stderr)
	if err != nil {
		t.Fatalf("read stderr: %v", err)
	}
	code, werr := sess.Wait()
	if werr != nil || code != 0 {
		t.Fatalf("Wait = (%d, %v), want (0, nil)", code, werr)
	}
	if got := string(stdout); got != "hello\n" {
		t.Fatalf("stdout = %q, want %q", got, "hello\n")
	}
	if got := string(stderr); got != "err\n" {
		t.Fatalf("stderr = %q, want %q", got, "err\n")
	}
	if _, err := sess.Stdin.Write([]byte("x")); err == nil {
		t.Fatal("guest-agent exec accepted stdin; want fail-closed")
	}
}

func TestKVMGuestFileReadWrite(t *testing.T) {
	state := installFakeVirsh(t)
	d := newKVM()
	fa, ok := d.(GuestFileAccess)
	if !ok {
		t.Fatal("kvm does not implement GuestFileAccess")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	rc, err := fa.OpenGuestRead(ctx, "vm", "/guest/file")
	if err != nil {
		t.Fatalf("OpenGuestRead: %v", err)
	}
	b, err := io.ReadAll(rc)
	if cerr := rc.Close(); cerr != nil {
		t.Fatalf("read Close: %v", cerr)
	}
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(b) != "abc" {
		t.Fatalf("read = %q, want %q", string(b), "abc")
	}

	wc, err := fa.OpenGuestWrite(ctx, "vm", "/guest/file")
	if err != nil {
		t.Fatalf("OpenGuestWrite: %v", err)
	}
	if _, err := wc.Write([]byte("hello")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := wc.Close(); err != nil {
		t.Fatalf("write Close: %v", err)
	}
	written, err := os.ReadFile(filepath.Join(state, "written"))
	if err != nil {
		t.Fatalf("read fake guest file: %v", err)
	}
	if strings.TrimSpace(string(written)) != "hello" || len(written) != 5 {
		t.Fatalf("written = %q (len %d), want %q", string(written), len(written), "hello")
	}
}

func TestKVMExecReportsAgentUnavailable(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "virsh"), []byte("#!/bin/sh\necho 'error: Guest agent is not responding' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	d := newKVM()
	_, err := d.Exec(context.Background(), "vm", false, 0, 0, []string{"true"})
	if err == nil {
		t.Fatal("Exec succeeded without a guest agent")
	}
	if !strings.Contains(err.Error(), "qemu-guest-agent") {
		t.Fatalf("error %q does not explain how to fix the guest agent", err)
	}
}
