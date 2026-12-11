# Performance

Performance characteristics and tuning guidance for KS Panel and KS Edge.

## Panel performance

### Frontend
- Route-based code splitting: every authed page is a lazy chunk (`React.lazy`).
  Auth pages (login/register/verify-email) stay static for the anonymous
  first paint; the rest load on demand. A phone only fetches the chunk it opens
  instead of a ~9 MB bundle.
- Layout mounts a single `<Suspense>` around `<Outlet/>` so sidebar/header
  chrome never unmounts while a page chunk arrives.
- Active theme is baked into YAML-page iframes as CSS vars to avoid a theme
  flash on hard reload (`window.__KSPANEL_BOOTSTRAP__.theme` inlined into
  `index.html`).

### Backend
- Single Go HTTP server (`go-chi/chi`). Middleware chain per request:
  Recoverer → RequestID → Logger → StripSlashes → CORS → SecurityHeaders →
  Security telemetry (async INSERT, never blocks the response) → Sanitize →
  RequestValidation → XSS → DynamicMaxBodySize → CSRF → route.
- Security telemetry INSERT is spawned in its own goroutine so a logging
  failure never blocks or breaks the observed response.
- DB access only through `internal/repository/`; handlers never write SQL.
- One repo per domain. DB engines: SQLite (default, file `kspanel.db`),
  Postgres, MySQL. Engine switchable at runtime via admin UI (persisted to
  `kspanel.env`); running pool keeps until launch restart.
- Mod engine boots a Goja VM per active mod at router construction; a per-mod
  failure is logged and never aborts the panel.
- Instance live state cached (`instance_live_state`); panel stores driver metric
  blobs verbatim and the SPA decodes them.
- Body size cap read from live security state (Firewall → Request Size Limit),
  not hardcoded; chunked backup PUTs get a 1 GiB lift.

### Database
- SQLite default: `./kspanel.db` (or `KSPANEL_DB`). Postgres/MySQL via DSN.
- `kspanel.env` written mode `0600` (carries DB password in DSN).
- Scheduled integrity verification: daily cron, `PRAGMA quick_check` on SQLite
  + connection probe + table-count sanity on all engines; failures write
  `activity_logs` + notify admins.
- Backups: VACUUM INTO (SQLite) / native `pg_dump` / `mysqldump` with gzip/zstd.

## Edge performance

- Telemetry collectors are stdlib-only (`/proc/*`), no `gopsutil`, to keep the
  edge binary tiny and dependency-free — important when many edges run on small
  VPSes. Degrades gracefully (returns zeros + `ok=false`) on unsupported
  platforms.
- CPU percent computed from `/proc/stat` delta between calls; first call after
  startup returns `0, ok=true` (baseline, not broken).
- Disk usage via `statvfs(2)` on the filesystem holding the edge working dir.
- Heartbeat HTTP client tuned for single-host profile:
  - DialContext 10 s, TLSHandshakeTimeout 10 s, ResponseHeaderTimeout 10 s.
  - IdleConnTimeout 120 s, MaxIdleConns / MaxIdleConnsPerHost = 2.
  - Client Timeout 10 s hard upper bound per heartbeat.
- Fires one heartbeat immediately on startup so the panel flips the node to
  "up" without waiting a full interval.
- Errors logged and swallowed; next tick retries (transient blip never kills
  the daemon).
- Drivers shell out to real local CLIs (docker, lxc, virsh, multipass, `/bin/sh`);
  missing CLIs surface at call time, not startup.

## Page action limits (edge)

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

## Tuning knobs

- Panel port: default `5050` (`config.DefaultPort()`).
- DB engine/DSN: `KSPANEL_DB_TYPE`, `KSPANEL_DB_DSN`, `KSPANEL_DB` (env or
  `kspanel.env`).
- Edge heartbeat interval: `HeartbeatIntervalOr(60 * time.Second)` (config).
- Edge token / panel URL / skip-verify / TLS: edge `config.toml`.
- Request size limit: Firewall tab → Request Size Limit (live security state).
- Auto-update: panel re-checks release manifest every 25 s when on.

## Known scaling notes

- Panel is a single process; horizontal node scaling is handled by adding edges,
  not panel instances. Fleet rolling update proceeds one node at a time with a
  canary subset first.
- Stats dashboard (`release/ks-stats`) is a separate public-overview fleet
  service (WSS heartbeat ingress + SQLite + embedded React UI), built with
  `bash stats/rebuild.sh`, not part of `rebuild.sh`.
