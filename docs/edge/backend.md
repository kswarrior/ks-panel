# Edge backend

Detail on the edge's internal packages.

## Drivers (`internal/drivers/`)

`docker.go`, `lxd.go`, `kvm.go`, `multipass.go`, `host.go`, `helpers.go`,
`inspect_helpers.go`. Shell-out layer invoking the real local CLI
(docker, lxc, virsh, multipass, `/bin/sh`). Returns `Result{ExternalID,
Status}`. `PortAllocation{Host, Container, Protocol, IP}` for the port editor.

## Lifecycle (`internal/lifecycle/lifecycle.go`)

`POST` handler authenticated by shared token (constant-time compare against
`config.Token`). Actions: deploy/start/stop/kill/status/destroy. Each call
wrapped in a 5-minute timeout. Returns `200 + {ok, external_id, status,
error}` — uniform body shape so the panel inspects `OK` first, not the status
code.

## Exec / attach (`internal/exec/`, `internal/attach/`)

`exec/handler.go`: one-shot exec inside container or on host filesystem, with
shared env/file-staging builder (`internal/execstage/`).
`internal/execrpc/` + `internal/hostexec/`: exec variants.
`attach/handler.go`: attaches to the instance's MAIN process stdio
(PTY + WinSize resize; docker started with `-i`).

## Files (`internal/files/`)

`handler.go` (read/write/list/stat/search, tar.gz download, disk usage,
atomic staged writes, host-path fast path), `archive_ops.go`, `atomic_write.go`,
`download.go`, `jobs.go` (cancellable async archive jobs), `hostfiles.go`,
`usage_linux.go`/`usage_other.go`, `job_http.go`.

## Page actions (`internal/pageaction/handler.go`)

Allow-listed instance-page actions executed inside the instance container:
`shell`, `read_file`, `write_file`, `list_files`, `docker`, `kvm`, `lxd`,
`stat`, `chmod`, `archive`, `extract`.

Security properties:
- Token authenticated (constant-time compare).
- 1 MB body limit.
- 30 s default / 30 min max timeout (negative clamped to default).
- 4 MiB per-stream output cap (fails closed; no silent truncation).
- Both stdout/stderr read with `ctx.Done()` select (no hung goroutine past
  deadline).
- Env keys validated (`STAGE` reserved; POSIX names only).
- Heredoc marker randomized per request (no content collision).
- Archive bomb caps: 10k entries, 4 GiB unpacked, 1000 names; ZipSlip guards
  (no absolute/`..` entries) before extraction.
- `chmod` mode pinned to `[0-7]{3,4}` and ≤ `0o777` (no setuid/setgid/sticky).

## Snapshot / install (`internal/snapshot/`, `internal/install/`)

`snapshot/handler.go`: create/restore/delete snapshots via driver.
`install/engine.go` + `handler.go` + `stream.go`: template deploy engine
(`template.spec → instance.config`), substitute env, live install streaming.

## Inspect / ports (`internal/inspect/`, `internal/ports/`)

Live processes, metrics, ports, info. Driver `Runner` returns raw JSON blobs;
panel caches verbatim in `instance_live_state`.

## Telemetry (`internal/telemetry/telemetry.go`)

Stdlib-only collectors (`/proc/*`), no `gopsutil`. Snapshot:
`RAMUsed`, `RAMTotal`, `CPUPercent`, `DiskUsed`, `DiskTotal`, `UptimeSecs`,
`Drivers{docker,kvm,multipass,lxd,host}`, plus `hw_*_ok` quality flags so the
panel can distinguish "idle" (real 0) from "broken" (couldn't read /proc).

## Heartbeat (`internal/heartbeat/heartbeat.go`)

Pushes snapshot to `POST /api/nodes/heartbeat` with token-in-body. Tuned
HTTP client (10 s dial/TLS/header timeouts, 2-slot keep-alive pool, 10 s
hard client Timeout). Fires immediately on startup; errors logged + swallowed;
next tick retries.

## Tunnel (`internal/tunnel/client.go`)

WSS reverse tunnel: edge dials panel; panel multiplexes RPCs back without
dialing the edge directly. One-time config bootstrap via WSS config token
(`/api/edge/config`).

## Health / update / version / sftp / appsvc / cli

- `internal/health/`: `/health` liveness endpoint.
- `internal/update/` + `internal/version/`: self-update + version stamp.
- `internal/sftp/`: SFTP server.
- `internal/appsvc/`: stack appsvc (Phase-0 catalog lifecycle).
- `internal/cli/`: edge CLI commands (`config`, etc.).
