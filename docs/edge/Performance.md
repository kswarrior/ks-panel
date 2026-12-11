# Edge — Performance

**Source:** `internal/telemetry/telemetry.go`, `internal/heartbeat/heartbeat.go`, `internal/pageaction/handler.go`, `internal/drivers/`

## Binary size & deps
- Telemetry: stdlib-only (`/proc/*`), no `gopsutil` — tiny, dependency-free.
- Rust FFI (`native/ksedge/` crate `ksedge-ffi`, cgo wrappers in `internal/rustffi/`) for hot paths (`parseTarListTotal`); linux/amd64 only.

## Telemetry
- CPU: delta from `/proc/stat`; first call returns `0, ok=true` (baseline).
- Disk: `statvfs(2)` on edge working dir.
- RAM: `/proc/meminfo` (`MemTotal` − `MemAvailable`).
- Uptime: `/proc/uptime` (real) with process-uptime fallback (`ok=false`).
- Drivers probed via `exec.LookPath`; KVM needs both `virsh` and `virt-install`.
- All collectors degrade gracefully (zeros + `ok=false`); `hw_*_ok` flags distinguish idle from broken.

## Heartbeat
- Tuned `http.Transport`: 10 s dial/TLS/header, 10 s hard Timeout, 120 s idle, 2-slot keep-alive pool.
- Fires immediately on startup; interval default 60 s.
- Errors logged + swallowed; next tick retries.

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
- `cpuPercent` uses `cpuMu` only for delta read-modify-write (never across /proc I/O).
- Archive jobs cancellable async (cancellable + sync path).
- `Collect` may run from heartbeat ticker while inspect poll calls it concurrently.

## Tuning
- Heartbeat interval: `HeartbeatIntervalOr(60 * time.Second)`.
- Token / panel URL / skip-verify / TLS: `config.toml`.
- Per-request driver timeout: 5 minutes (lifecycle).
