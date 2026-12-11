# Panel overview

The panel is a single Go HTTP server that administrators and end users access
through a browser. It owns the database, issues sessions, authorizes every
action through the permission engine, and proxies workload operations to edge
agents running on each node.

## Core responsibilities

| Responsibility | Location |
|----------------|----------|
| HTTP routing + global middleware | `internal/api/server.go`, `internal/api/middleware.go` |
| API handlers (one per domain) | `internal/api/handlers/` |
| DB access (one repo per domain) | `internal/repository/` |
| DB models | `internal/models/` |
| Session tokens, cookies, MFA, lockout, password policy | `internal/auth/` |
| Permission engine + keys | `internal/permissions/` |
| Panel→edge RPC client | `internal/edge/` |
| Background jobs (cron, scheduler, probe, health, telemetry, backup…) | `internal/cron/`, `internal/scheduler/`, `internal/probe/`, `internal/health/`, `internal/telemetry/`, `internal/backup/` |
| Mod engine (Goja VM runtime) | `internal/modengine/` |
| Instance-pages + themes embed libs | `internal/pagelib/`, `internal/themelib/` |
| Config load (DB engine, env file) | `internal/config/` |

## Request flow

```
Browser
  │
  ▼
panel API (internal/api/)
  ├─ middleware: CORS, security headers, telemetry, sanitize, validation,
  │            body-size, CSRF, auth (session cookie)
  ▼
handler (internal/api/handlers/<domain>_handler.go)
  └─ repository (internal/repository/<domain>_repo.go)
      └─ models + DB (sqlite / postgres / mysql)
  │
  └─ cross-node → internal/edge/client.go → HTTP/WSS → edge agent
```

## Parts map

```
panel/backend/
├── cmd/kspanel/           # binary entrypoint
├── internal/api/          # router, server, middleware (auth, CSRF, rate-limit, security headers)
├── internal/api/handlers/ # one folder per domain (auth, instances, nodes, templates, mods, applications, instance-pages, security, system, files, terminal, …)
├── internal/auth/         # sessions, cookies, MFA, password policy/history, lockout
├── internal/models/       # DB structs shared by handlers + repository
├── internal/repository/   # DB access only (one repo per domain); handlers never write SQL
├── internal/db/migrations/# mysql/, postgres/, sqlite/ (never edit shipped migrations — add new ones)
├── internal/permissions/  # permission engine + keys
├── internal/edge/         # panel-side client that calls edge nodes (exec, files, inspect, page-action)
├── internal/modengine/    # plugin/mod runtime (engine, eventbus, sandbox, storage)
├── internal/pagelib/      # instance-page library loader + embed target (instance_pages/)
├── internal/themelib/     # theme library loader + embed target (themes_market/)
├── internal/ui/           # embedded frontend (built by rebuild.sh — never edit by hand)
├── internal/config/       # config load, DB engine selection, kspanel.env
├── internal/cron/         # background jobs
├── internal/scheduler/    # scheduled work
├── internal/telemetry/    # telemetry client
├── internal/backup/       # backups
├── internal/health/       # health endpoints
├── internal/version/      # version stamp
└── internal/security/     # rate-limit state, security surface
```

## Version

`panel/backend/internal/version/` holds the version stamp, populated at build
time by `rebuild.sh` ldflags.
