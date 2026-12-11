# Edge — Page Actions

**Source:** `edge/backend/internal/pageaction/handler.go`

Allow-listed instance-page actions executed inside the instance container:
`shell`, `read_file`, `write_file`, `list_files`, `docker`, `kvm`, `lxd`, `stat`, `chmod`, `archive`, `extract`.

## Security
- Token authenticated (constant-time compare).
- 1 MB body limit.
- 30 s default / 30 min max timeout (negative clamped to default).
- 4 MiB per-stream stdout/stderr cap (fails closed; no silent truncation).
- Both streams read under `ctx.Done()` select (no hung goroutine past deadline).
- Env keys validated: `STAGE` reserved; POSIX names only.
- Heredoc marker randomized per request (8 random bytes).
- `chmod` mode pinned to regex `^[0-7]{3,4}$` and ≤ `0o777` (rejects setuid/setgid/sticky).
- Archive bomb caps: 10k entries, 4 GiB unpacked, 1000 names.
- ZipSlip guards: entries validated before extraction.
- Path length bounded at 4096 chars.

## Driver-specific
- Docker exec/attach: container needs `-i` for stdin.
- KVM: guest agent for file ops (`GuestFileAccess`).
- Drivers without attach (kvm, lxd, multipass, host) return error; fail-closed.
