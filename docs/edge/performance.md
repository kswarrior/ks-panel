# Edge performance

Performance characteristics and tuning for KS Edge.

## Binary size & deps

- Telemetry collectors are stdlib-only (`/proc/*`), no `gopsutil`, to keep the
  edge binary tiny and dependency-free — important when many edges run on
  small VPSes.
- Rust FFI (`native/ksedge/` crate `ksedge-ffi`, linked via cgo wrappers in
  `internal/rustffi/`) for hot paths such as `parseTarListTotal`; built
  linux/amd64 only by `scripts/build-rust.sh`.

## Telemetry

- CPU percent: delta from `/proc/stat` between calls; first call after startup
  returns `0, ok=true` (baseline, not broken) so a fresh edge doesn't flash
  "no data".
- Disk usage: `statvfs(2)` on the filesystem holding the edge working dir.
- RAM: `/proc/meminfo` (`MemTotal` − `MemAvailable`).
- Uptime: `/proc/uptime` (real host uptime, `ok=true`) with process-uptime
  fallback (`ok=false`).
- Drivers probed via `exec.LookPath` (no hanging shell-out); KVM needs both
  `virsh` and `virt-install`.
- All collectors degrade gracefully (zeros + `ok=false`) so the panel can
  distinguish idle from broken via `hw_*_ok` flags.

## Heartbeat

Tuned `http.Transport` for single-host edge→panel:
- Dial 10 s, TLS handshake 10 s, response headers 10 s.
- Client Timeout 10 s hard upper bound.
- IdleConnTimeout 120 s; MaxIdleConns / MaxIdleConnsPerHost = 2.
- Fires immediately on startup; interval default 60 s
  (`HeartbeatIntervalOr(60 * time.Second)`).
- Errors logged + swallowed; next tick retries (transient blip never kills
  the daemon).

## Drivers

- Shell out to real local CLIs; inherit whatever version semantics the local
  install provides (operator can update the daemon, ksedge keeps working).
- Missing CLIs surface at call time, not startup.

## Page-action limits

| Limit | Value |
|-------|-------|
| Request body | 1 MB |
| Default timeout | 30 s |
| Max timeout | 30 min |
| Output cap per stream | 4 MiB |
| Max archive entries | 10,000 |
| Max archive extract bytes | 4 GiB |
| Max archive names | 1,000 |
| Max path length | 4,096 |

## Concurrency

- `cpuPercent` uses `cpuMu` only for the delta read-modify-write (never across
  /proc I/O); `Collect` may run from the heartbeat ticker while an inspect
  poll calls it concurrently.
- Archive jobs are cancellable async (cancellable async jobs + sync path).

## Tuning knobs

- Edge heartbeat interval: config `HeartbeatIntervalOr(60 * time.Second)`.
- Edge token / panel URL / skip-verify / TLS: `config.toml`.
- Per-request driver timeout: 5 minutes (lifecycle).
