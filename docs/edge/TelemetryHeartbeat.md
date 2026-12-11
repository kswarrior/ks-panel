# Edge — Telemetry & Heartbeat

**Source:** `internal/telemetry/telemetry.go`, `internal/heartbeat/heartbeat.go`

## Telemetry collectors (`telemetry.go`)
Stdlib-only (`/proc/*`), no `gopsutil`. `Snapshot` fields:
- `ram_used`, `ram_total` (bytes, from `/proc/meminfo`)
- `cpu_percent` (0–100, delta from `/proc/stat` between calls; first call returns `0, ok=true` = baseline)
- `disk_used`, `disk_total` (bytes, `statvfs(2)` on edge working dir)
- `uptime_secs` (from `/proc/uptime`; process-uptime fallback with `ok=false`)
- `drivers{docker,kvm,multipass,lxd,host}` (probed via `exec.LookPath`; KVM needs both `virsh` and `virt-install`; host always true)
- `hw_ram_ok`, `hw_cpu_ok`, `hw_disk_ok`, `hw_uptime_ok`, `hw_drivers_ok` — true only when collector produced real numbers.

`detectDrivers()`: docker/dockerd/podman; virsh+virt-install; multipass; lxd/lxc; host=true.

## Heartbeat (`heartbeat.go`)
`Sender` POSTs snapshot to `POST /api/nodes/heartbeat` (token-in-body).

Tuned `http.Transport`:
- Dial 10 s, TLS handshake 10 s, response headers 10 s
- Client Timeout 10 s hard upper bound
- IdleConnTimeout 120 s; MaxIdleConns / MaxIdleConnsPerHost = 2
- ForceAttemptHTTP2 = true

`Sender.Run(ctx)` blocks, posting every `HeartbeatIntervalOr(60 * time.Second)`. Fires immediately on startup. Errors logged + swallowed; next tick retries.

## Panel ingest
`POST /api/nodes/heartbeat` (public route, outside session middleware). Stores snapshot for node cards.

## Quality flags
`hw_*_ok` let panel dim only failed metrics, distinguishing idle from broken.
