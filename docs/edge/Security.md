# Edge — Security

**Source:** `internal/lifecycle/lifecycle.go`, `internal/pageaction/handler.go`, `internal/files/handler.go`, `internal/config/config.go`

## Authentication
- Every edge RPC (`lifecycle`, `exec`, `files`, `pageaction`, …) authenticated with shared token from `config.toml`, compared constant-time (`subtle.ConstantTimeCompare`) against `config.Token`.
- Exactly one valid origin: the panel. No capability scoping beyond "knows the token".
- Heartbeat authenticates with token-in-body to `POST /api/nodes/heartbeat` (no session cookie).
- One-time config bootstrap via WSS config token (`/api/edge/config`); reverse WSS tunnel token-authenticated.
- No secrets logged: `targetLog()` returns only the panel URL.

## Sandbox / isolation
- Drivers shell out to real local CLIs (docker, lxc, virsh, multipass, `/bin/sh`). Host driver runs shell service directly on edge host filesystem with **no container/VM isolation** — use only on trusted hosts.
- Missing CLIs surface at call time (`binMissing`), not startup.

## Page-action sandbox
Actions allow-listed per type, pinned:
- `shell`, `read_file`, `write_file`, `list_files`, `docker`, `kvm`, `lxd`, `stat`, `chmod`, `archive`, `extract`
- 1 MB body limit, 30 s default / 30 min max timeout
- 4 MiB per-stream output cap (fails closed)
- `ctx.Done()` select on both streams
- Env validation: `STAGE` reserved; POSIX names only
- Heredoc marker randomized (8 random bytes)
- `chmod` mode `[0-7]{3,4}` ≤ `0o777`
- Archive caps: 10k entries, 4 GiB unpacked, 1000 names
- ZipSlip guards: no absolute/`..` entries, fails closed
- Path length ≤ 4096

## Driver-specific
- Docker: needs `-i` for stdin; writes dropped without it.
- KVM: guest agent for file ops (`GuestFileAccess`).
- Drivers without attach (kvm, lxd, multipass, host) → error, fail-closed.

## Network
- Edge exposes `/health` for liveness probes.
- Edge initiates outbound heartbeat + WSS tunnel; panel does not dial edge directly.
- Heartbeat timeouts (10 s dial/TLS/header, 10 s hard client Timeout) prevent stuck panel from holding goroutines.
