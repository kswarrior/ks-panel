# Edge documentation

KS Edge (`ksedge`) is the per-node agent. It runs on every host, owns no DB and no UI, and exposes an HTTP API that the panel calls for workload execution. It also pushes telemetry to the panel on a cadence.

## Domain docs (consolidated per feature)

| Domain | File |
|--------|------|
| Drivers (docker, lxd, kvm, multipass, host) | `Drivers.md` |
| Lifecycle (deploy/start/stop/kill/destroy/status) | `Lifecycle.md` |
| Exec & Attach | `ExecAttach.md` |
| Files & SFTP | `Files.md` |
| Page Actions | `PageActions.md` |
| Snapshot, Install, Inspect, Ports | `SnapshotInstallInspect.md` |
| Telemetry & Heartbeat | `TelemetryHeartbeat.md` |
| Tunnel, Health, Update, Version, Apps, CLI | `TunnelHealthUpdate.md` |
| Security | `Security.md` |
| Performance | `Performance.md` |

## Quick facts

- Binary: `release/ksedge` (built by `rebuild.sh`, includes Rust FFI via `edge/backend/scripts/build-rust.sh`).
- Entry: `edge/backend/cmd/ksedge/main.go` (thin shim → `internal/cli`).
- Config: `config.toml` handed to the operator by the panel at node-create time (Pterodactyl-style).
- Liveness: `GET /health`.
- Default heartbeat interval: 60 s.
- Drivers: docker, lxd, kvm, multipass, host (shell-out to local CLIs).
- Linux/amd64 only for the Rust FFI build.
