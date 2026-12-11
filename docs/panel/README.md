# Panel documentation

The KS Panel is the central management server: a Go API server (`panel/backend`)
serving a React+TS+Vite SPA (`panel/frontend`), owning the database, and
calling edge nodes for workload execution.

## Contents

- [`overview.md`](overview.md) — What the panel is and how it fits with the edge
- [`backend.md`](backend.md) — Go backend: router, handlers, repositories, middleware
- [`frontend.md`](frontend.md) — React SPA: router, features, shared lib, SDK
- [`api.md`](api.md) — HTTP API surface and permission gates
- [`database.md`](database.md) — DB engines, migrations, models, repositories
- [`security.md`](security.md) — Auth, MFA, CSRF, CSP, rate limiting, threat surface
- [`performance.md`](performance.md) — Panel performance characteristics and tuning

## Quick facts

- Default port: `5050` (`panel/backend/internal/config/config.go`).
- Default DB: SQLite file `kspanel.db` (overridable via `KSPANEL_DB_TYPE` /
  `KSPANEL_DB_DSN` / `KSPANEL_DB`).
- Binary: `release/kspanel` (built by `rebuild.sh`).
- Frontend served from `panel/backend/internal/ui/dist` (embedded copy of
  `panel/frontend/dist`).
- Version stamped into the binary via ldflags (`Version`, `Commit`, `BuildDate`).
