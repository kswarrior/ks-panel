# Edge — Drivers

**Source:** `edge/backend/internal/drivers/` (`docker.go`, `lxd.go`, `kvm.go`, `multipass.go`, `host.go`, `drivers.go`, `helpers.go`, `inspect_helpers.go`)

## Driver interface (`drivers.go`)

Each driver implements `Driver`:
- `Name()` — "docker" | "lxd" | "kvm" | "multipass" | "host"
- `Deploy(ctx, name, cfg)` → `Result{ExternalID, Status}`
- `Start(ctx, name)` / `Stop(ctx, name)` / `Kill(ctx, name)` / `Status(ctx, name)` / `Destroy(ctx, name)`
- `Exec(ctx, name, tty, cols, rows, command)` → `*ExecSession` (stdin/stdout/stderr pipes, PTY + WinSize when tty=true)
- `Attach(ctx, name)` → `*ExecSession` (main-process stdio; docker needs `-i`)
- `Runner(ctx, name)` → `(metrics, processes, ports, info)` raw JSON blobs
- `UpdatePorts(ctx, name, allocs)` → `(string, error)`
- `Snapshot(ctx, name, action, snapName, snapType, location)` → `(ref, size, error)`

`Registry = map[string]Driver` built in `init()`:
`newDocker()`, `newLXD()`, `newKVM()`, `newMultipass()`, `newHost()`.
Missing CLIs surface at call time (`binMissing`), not startup, so ksedge boots on minimal containers. Host driver needs only `/bin/sh`, always available.

## Per-driver details

### Docker (`docker.go`)
- `docker` CLI for all operations
- Port reconciliation: recreates container with new `-p` flags when running
- Exec: `docker exec -i` (with `-t` for PTY)
- Attach: `docker attach` (replays `docker logs --tail`)
- Runner: `docker stats --no-stream`, `docker top`, `docker port`, `docker inspect`
- Snapshot: `docker commit` / `docker export` / `docker import`

### LXD (`lxd.go`)
- `lxc` / `lxd` CLI
- Exec: `lxc exec`
- Attach: not supported (returns error)
- Runner: `lxc info`, `lxc list`, `lxc config device`

### KVM (`kvm.go`)
- `virsh` + `virt-install` (both required)
- Guest agent for file ops (`GuestFileAccess`): `virsh domfsfreeze`, `qemu-ga` commands
- Exec: `virsh qemu-agent-command` via guest agent
- Attach: not supported
- Runner: `virsh domstats`, `virsh domifaddr`
- Snapshot: `virsh snapshot-create-as` / `virsh snapshot-revert` / `virsh snapshot-delete`

### Multipass (`multipass.go`)
- `multipass` CLI
- Exec: `multipass exec`
- Attach: not supported
- Runner: `multipass info`, `multipass networks`

### Host (`host.go`)
- `/bin/sh` only (always available)
- Runs shell service directly on edge host filesystem (no isolation)
- Exec: `sh -lc`
- Attach: not supported
- Runner: reads `/proc/*` directly
- Snapshot: tar of working directory

## Config
`internal/config/config.go` — `config.toml` (Pterodactyl-style): panel URL, token, heartbeat interval, TLS settings (`use_tls_upstream`, `skip_verify`). Handed to operator by panel at node-create time.

## Rust FFI
`native/ksedge/` crate `ksedge-ffi`, linked via cgo wrappers in `internal/rustffi/`, built by `scripts/build-rust.sh` (linux/amd64 only). Used for `parseTarListTotal` in page-action archive extraction.
