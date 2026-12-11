# Edge security

Authentication, sandboxing, and action limits for the edge agent.

## Authentication

- Every edge RPC (`lifecycle`, `exec`, `files`, `pageaction`, …) is
  authenticated with the shared token from `config.toml`, compared
  constant-time (`subtle.ConstantTimeCompare`) against `config.Token`.
- Exactly one valid origin: the panel. No capability scoping beyond "knows
  the token" (documented in `internal/lifecycle/lifecycle.go`).
- Heartbeat authenticates with token-in-body to `POST /api/nodes/heartbeat`
  (no session cookie — the edge has no browser session).
- One-time config bootstrap via WSS config token (`/api/edge/config`); the
  reverse WSS tunnel is token-authenticated.
- No secrets logged: `targetLog()` returns only the panel URL.

## Sandbox / isolation

- Drivers shell out to real local CLIs (docker, lxc, virsh, multipass,
  `/bin/sh`). The host driver runs a shell service directly on the edge host
  filesystem with **no container/VM isolation** — use only on trusted hosts.
- Missing CLIs surface at call time (`binMissing`), not startup, so ksedge
  boots on minimal containers.

## Page-action sandbox (`internal/pageaction/handler.go`)

Actions are allow-listed per type and pinned:
- `shell`, `read_file`, `write_file`, `list_files`, `docker`, `kvm`, `lxd`,
  `stat`, `chmod`, `archive`, `extract`.
- 1 MB request body limit.
- 30 s default / 30 min max timeout (negative clamped to default).
- 4 MiB per-stream stdout/stderr cap (fails closed; no silent truncation).
- Both streams read under `ctx.Done()` select (no hung goroutine past the
  deadline).
- Env keys validated: `STAGE` reserved; POSIX names only (`execstage`
  silently skips non-POSIX names, so invalid keys fail closed).
- Heredoc marker randomized per request (8 random bytes) so written content
  can never collide with the terminator.
- `chmod` mode pinned to regex `^[0-7]{3,4}$` and ≤ `0o777` (rejects setuid/
  setgid/sticky).
- Archive bomb caps: 10,000 entries, 1,000 names, 4 GiB total unpacked bytes.
- ZipSlip guards: archive entries validated before extraction — no absolute
  paths, no `..` segments; fails closed (never silently skips).
- Path length bounded at 4,096 chars.

## Driver-specific notes

- Docker `exec`/`attach`: container needs open stdin (`-i`) for input to
  land; output still streams without it but writes are dropped by the runtime.
- KVM: guest agent cannot stream stdin to a running exec and caps captured
  stdout per command, so file reads/writes go through guest-file-open/read/
  write (`GuestFileAccess`).
- Drivers without main-process attach (kvm, lxd, multipass, host) return an
  error; caller surfaces fail-closed.

## Network

- Edge exposes `/health` for inbound liveness probes.
- Edge initiates outbound heartbeat + WSS tunnel to the panel; the panel does
  not dial the edge directly for RPC (tunnel multiplexes panel→edge).
- Heartbeat HTTP client timeouts (10 s dial/TLS/header, 10 s hard client
  Timeout) prevent a stuck/unreachable panel from holding goroutines.
