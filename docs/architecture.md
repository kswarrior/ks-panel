# Architecture

KS Panel is a two-part system: a central management **panel** and a lightweight
**edge** agent that runs on every host. The panel never SSHes into nodes; it
talks to each edge over HTTP (and WSS for tunnels/terminals).

## High-level diagram

```
┌─────────────────┐        HTTP / WSS        ┌──────────────────┐
│   Browser (SPA) │◀────────────────────────▶│   Panel (Go)     │
│  React+TS+Vite  │   :8080 (default)        │  release/kspanel │
└─────────────────┘                          │  SQLite/PG/MySQL │
                                             └────────┬─────────┘
                                                      │ edge RPC
                                              ┌───────▼───────┐
                                              │   Edge (Go)   │
                                              │ release/ksedge│
                                              │  per node     │
                                              └───────┬───────┘
                                                      │ drivers
                                          ┌───────────▼───────────┐
                                          │ docker / lxd / kvm /  │
                                          │ multipass / host      │
                                          └───────────────────────┘
```

## Parts

### Panel (`panel/backend/`)

Single Go HTTP server built on `go-chi/chi`. It:

- Serves the embedded React SPA (`panel/backend/internal/ui/`), populated by
  `rebuild.sh` from `panel/frontend/dist`.
- Owns the database (SQLite by default; Postgres/MySQL via `KSPANEL_DB_TYPE` /
  `KSPANEL_DB_DSN`). One repo per domain under `internal/repository/`; handlers
  never write SQL directly.
- Calls edge nodes through `internal/edge/client.go` (panel-side RPC client).
- Runs background jobs: heartbeat consumers, cron, scheduler, probe, health,
  telemetry client, update windows, backup, datamove.
- Hosts the mod engine (`internal/modengine/`) with a Goja VM runtime and the
  instance-pages / theme embed libraries (`pagelib`, `themelib`).

### Panel frontend (`panel/frontend/src/`)

React SPA. Entry `main.tsx` → `App.tsx` → `router.tsx`. Lazy-loads every
authed page chunk so a client only fetches what it opens. Styling via Tailwind
plus `--ks-*` CSS variables. Shared UI kit in `src/shared/components/ui/`;
domain screens in `src/features/<domain>/pages/`.

### Edge (`edge/backend/`)

Go agent with no DB and no UI. Entry `cmd/ksedge/main.go` → CLI. It exposes
`/health` for liveness and accepts panel RPCs:

- `lifecycle` — deploy/start/stop/kill/destroy/status via drivers.
- `exec` / `attach` — one-shot command and main-process stdio streaming.
- `files` — read/write/list/stat/search, tar.gz download, atomic staged writes.
- `pageaction` — allow-listed instance-page actions (shell, file ops, docker,
  kvm, lxd, archive/extract).
- `inspect` / `ports` / `telemetry` — live processes, metrics, ports.
- `heartbeat` — pushes telemetry to the panel on a cadence.
- `tunnel` — WSS reverse tunnel so the panel can multiplex RPCs back without
  dialing the edge directly.
- `snapshot`, `install`, `update`, `version`, `sftp`, `health`, `cli`.

Drivers (`internal/drivers/`) shell out to the real local CLIs: docker, lxc,
virsh, multipass, and `/bin/sh` (host). Missing CLIs surface at call time,
not startup, so ksedge boots on minimal containers.

### Request flow (panel → edge)

1. Browser → panel API (`internal/api/handlers/`) → repository → DB.
2. Cross-node work → panel `internal/edge/client.go` → HTTP/WSS to edge.
3. Edge `internal/<domain>/` handler → driver/exec → result back over HTTP.
4. Edge → panel heartbeat (`/api/nodes/heartbeat`) telemetry push.

## Data flow

```
Deploy instance:
  Browser POST /api/instances
    → handlers.DeployInstanceHandler
    → panel internal/edge client (lifecycle deploy RPC)
    → edge drivers.Registry[kind].Deploy(ctx, name, config)
    → docker/lxd/kvm/multipass/host CLI
    → panel stores instance row + external_id
```

## Build pipeline

`rebuild.sh` (final gate after every edit):
1. Bumps `VERSION`.
2. Syncs `instance_pages/` → `panel/backend/internal/pagelib/library/`.
3. Syncs `themes_market/` → `panel/backend/internal/themelib/library/`.
4. Builds frontend (Vite) → `panel/backend/internal/ui/dist`.
5. Builds `release/kspanel` + `release/ksedge` (edge includes Rust FFI via
   `scripts/build-rust.sh`).
6. Generates sha256 checksums + `release/version.json`.

Never hand-edit generated trees: `release/`, `panel/backend/internal/ui/`,
`panel/backend/internal/pagelib/library/`, `panel/backend/internal/themelib/library/`.

## Security boundaries

- Panel session: HttpOnly `session_id` cookie; CSRF token via `X-CSRF-Token`.
- Edge RPC: shared token compared constant-time; no session cookie.
- Public routes (auth, OAuth, heartbeat, theme/logo reads) sit outside the
  session middleware.
- Body size limits, path traversal rejection, NUL stripping, CSP/HSTS headers.
- Page actions allow-listed per type; archive bomb caps; ZipSlip guards.
