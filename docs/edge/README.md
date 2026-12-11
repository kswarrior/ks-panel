# Edge documentation

KS Edge (`ksedge`) is the per-node agent. It runs on every host, owns no DB
and no UI, and exposes an HTTP API that the panel calls for workload execution.
It also pushes telemetry to the panel on a cadence.

## Contents

- [`overview.md`](overview.md) — What the edge is and how it fits with the panel
- [`backend.md`](backend.md) — Go backend: drivers, lifecycle, exec, files, pageaction
- [`telemetry.md`](telemetry.md) — Telemetry collectors + heartbeat push
- [`security.md`](security.md) — Auth token, sandboxing, action limits
- [`performance.md`](performance.md) — Edge performance characteristics and tuning

## Quick facts

- Binary: `release/ksedge` (built by `rebuild.sh`, includes Rust FFI via
  `edge/backend/scripts/build-rust.sh`).
- Entry: `edge/backend/cmd/ksedge/main.go` (thin shim → `internal/cli`).
- Config: `config.toml` handed to the operator by the panel at node-create
  time (Pterodactyl-style).
- Liveness: `GET /health`.
- Default heartbeat interval: 60 s.
- Drivers: docker, lxd, kvm, multipass, host (shell-out to local CLIs).
- Linux/amd64 only for the Rust FFI build.
