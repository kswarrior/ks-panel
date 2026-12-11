# Edge telemetry & heartbeat

## Telemetry collectors (`internal/telemetry/telemetry.go`)

Stdlib-only (`/proc/*`), no `gopsutil`, to keep the edge binary tiny and
dependency-free — important when many edges run on small VPSes. Degrades
gracefully: returns zeros + `ok=false` on unsupported platforms.

`Snapshot` fields:
- `ram_used`, `ram_total` (bytes, from `/proc/meminfo`).
- `cpu_percent` (0–100, delta from `/proc/stat` between calls; first call
  after startup returns `0, ok=true` = baseline, not broken).
- `disk_used`, `disk_total` (bytes, `statvfs(2)` on the filesystem holding
  the edge working dir).
- `uptime_secs` (from `/proc/uptime`; best-effort process-uptime fallback
  with `ok=false`).
- `drivers{docker,kvm,multipass,lxd,host}` (probed via `exec.LookPath`;
  KVM requires both `virsh` and `virt-install`; host always true).
- `hw_ram_ok`, `hw_cpu_ok`, `hw_disk_ok`, `hw_uptime_ok`, `hw_drivers_ok`
  quality flags — true only when the collector actually produced real numbers.

`detectDrivers()`: `docker` = docker/dockerd/podman on PATH; `kvm` = virsh &&
virt-install; `multipass` = multipass; `lxd` = lxd/lxc; `host` = true.

## Heartbeat (`internal/heartbeat/heartbeat.go`)

`Sender` POSTs the telemetry snapshot to the panel's
`POST /api/nodes/heartbeat` (token-in-body authenticates the push).

Tuned `http.Transport` for the single-host edge→panel profile:
- `DialContext` timeout 10 s (DNS + TCP + connect).
- `TLSHandshakeTimeout` 10 s.
- `ResponseHeaderTimeout` 10 s.
- `IdleConnTimeout` 120 s (close idle keep-alive across panel restarts).
- `MaxIdleConns` / `MaxIdleConnsPerHost` = 2 (one persistent socket; cap of 2
  tolerates idle-close mid-flight).
- `ForceAttemptHTTP2` = true.
- Client `Timeout` = 10 s hard upper bound per heartbeat.

`Sender.Run(ctx)` blocks until cancelled, posting every interval
(`HeartbeatIntervalOr(60 * time.Second)`). Fires one heartbeat immediately on
startup so the panel flips the node to "up" without waiting a full interval.
Errors are logged and swallowed; the next tick retries — a transient blip
never kills the daemon. Response body drained (4 KiB cap) so the 2-slot
keep-alive pool is reused. `targetLog()` redacts nothing beyond the panel URL.

## Panel ingest

`POST /api/nodes/heartbeat` (public route, outside session middleware — the
edge authenticates with its edge token in the body). Handler stores the
snapshot so node cards can render RAM/CPU/disk/uptime and the driver
availability ring.

## Quality-flag contract

The `hw_*_ok` flags let the panel dim only the metrics that actually failed
rather than blanking the whole card. A half-broken edge (e.g. `/proc`
unreadable) is distinguishable from a fully-healthy idle host (real zeros,
flags true).
