# Edge — Exec & Attach

**Source:** `edge/backend/internal/exec/handler.go`, `internal/attach/handler.go`, `internal/execrpc/`, `internal/execstage/`, `internal/hostexec/`

## Exec (one-shot command)
- `exec/handler.go`: one-shot exec inside container or on host filesystem, with shared env/file-staging builder (`execstage/`).
- `execrpc/` + `hostexec/`: exec variants.
- Staging: `execstage.Script(env, files, command)` builds a shell script with single-quote-escaped env values; files staged via atomic writes.

## Attach (main-process stdio)
- `attach/handler.go`: attaches to the instance's MAIN process stdio (PTY + WinSize resize; docker started with `-i`).
- PTY support: `cols`/`rows` passed to driver `Exec` when `tty=true`.
- Resize: `Resize(cols, rows)` on `ExecSession`.
- Drivers without main-process attach (kvm, lxd, multipass, host) return error; caller surfaces fail-closed.

## Session
`ExecSession`:
- `Stdin` `io.WriteCloser`, `Stdout`/`Stderr` `io.ReadCloser`
- `Resize(cols, rows)` optional
- `Wait()` → `(int, error)` exit code
- `Close()` cleanup

## Host exec
`internal/hostexec/` runs commands directly on the edge host filesystem (no container).
