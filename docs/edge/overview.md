# Edge overview

The edge agent runs on each host. The panel never SSHes into nodes; it calls
the edge over HTTP (and WSS for tunnels/terminals). The edge shells out to the
real local CLIs (docker, lxc, virsh, multipass, `/bin/sh`) and reports
telemetry back to the panel.

## Core responsibilities

| Responsibility | Location |
|----------------|----------|
| Binary entrypoint + CLI | `cmd/ksedge/main.go`, `internal/cli/` |
| Config load (`config.toml`) | `internal/config/` |
| Workload drivers (docker/lxd/kvm/multipass/host) | `internal/drivers/` |
| Lifecycle (deploy/start/stop/kill/destroy/status) | `internal/lifecycle/` |
| Exec (one-shot command) | `internal/exec/`, `internal/execrpc/`, `internal/execstage/`, `internal/hostexec/` |
| Attach (main-process stdio) | `internal/attach/` |
| Files (read/write/list/stat/search/download/usage/sftp) | `internal/files/`, `internal/sftp/` |
| Page actions (allow-listed instance-page actions) | `internal/pageaction/` |
| Snapshot (create/restore/delete) | `internal/snapshot/` |
| Install (template deploy engine) | `internal/install/` |
| Inspect (live processes/metrics/ports/info) | `internal/inspect/`, `internal/ports/` |
| Telemetry (RAM/CPU/disk/uptime/drivers) | `internal/telemetry/` |
| Heartbeat (push to panel) | `internal/heartbeat/` |
| Tunnel (WSS reverse tunnel to panel) | `internal/tunnel/` |
| Health (`/health`) | `internal/health/` |
| Update (self-update) | `internal/update/`, `internal/version/` |
| Apps (stack sidecar supervisor) | `internal/appsvc/` |

## Request flow (panel → edge)

```
Panel internal/edge/client.go
  │ HTTP / WSS
  ▼
Edge internal/<domain>/ handler
  │ driver / exec / files
  ▼
docker / lxc / virsh / multipass / /bin/sh
  │ result
  ▼
Edge → HTTP response → Panel
```

Edge → panel heartbeat:
```
Edge internal/heartbeat/
  │ POST /api/nodes/heartbeat (telemetry snapshot)
  ▼
Panel ingest handler
```

## Driver interface (`internal/drivers/drivers.go`)

Each driver implements `Driver`:
- `Name()`, `Deploy`, `Start`, `Stop`, `Kill`, `Status`, `Destroy`.
- `Exec(ctx, name, tty, cols, rows, command) → *ExecSession` (stdin/stdout/
  stderr pipes; PTY + WinSize when tty=true).
- `Attach(ctx, name) → *ExecSession` (main-process stdio; docker needs `-i`).
- `Runner(ctx, name) → (metrics, processes, ports, info)` raw JSON blobs.
- `UpdatePorts(ctx, name, allocs) → (string, error)`.
- `Snapshot(ctx, name, action, snapName, snapType, location) → (ref, size, error)`.

`Registry = map[string]Driver` built in `init()`:
`newDocker()`, `newLXD()`, `newKVM()`, `newMultipass()`, `newHost()`.
Missing CLIs surface at call time (`binMissing`), not startup, so ksedge boots
on minimal containers. Host driver needs only `/bin/sh`, always available.

## Config (`internal/config/config.go`)

`config.toml` (Pterodactyl-style): panel URL, token, heartbeat interval,
TLS settings (`use_tls_upstream`, `skip_verify`), and edge runtime options.
Handed to the operator by the panel at node-create time.

## Rust FFI (`native/ksedge/`, `internal/rustffi/`)

`ksedge-ffi` static library crate built by `scripts/build-rust.sh` (linux/
amd64 only) and linked through cgo wrappers. Used for hot paths such as
`parseTarListTotal` in page-action archive extraction.
