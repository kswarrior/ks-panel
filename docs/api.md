# Panel HTTP API Contract

Current version: **1**. Routes live under `/api/...`; the versioned form
`/api/v1/...` is an alias served by the same handler tree. Every `/api`
response carries `X-API-Version: 1`. The unversioned routes remain supported;
see *Backward compatibility* below.

This document covers the conventions that are stable across endpoints, plus
the extension contracts. The authoritative route table is
`panel/backend/internal/api/server.go`; domain handlers are under
`panel/backend/internal/api/handlers/`.

## Backward compatibility

- Existing clients keep using `/api/<path>`; nothing was moved or renamed to
  add versioning.
- `/api/v1/<path>` is rewritten to `/api/<path>` before routing, authentication,
  rate limiting and telemetry, so both forms share one security pipeline.
- Within v1, changes are additive: new optional query parameters, new response
  fields, new routes. Clients must ignore unknown JSON fields and unknown enum
  values.
- A future breaking change gets `/api/v2` and its own handler set; `/api/v1`
  then keeps the compatible behavior instead of silently changing. No v2
  exists today.

## Authentication and authorization

- Browser clients use the HttpOnly `session_id` cookie minted by
  `POST /api/auth/login`.
- Cookie-authenticated mutations must send `X-CSRF-Token`; fetch it from
  `GET /api/csrf-token` first. Bearer requests and the public/exempt families
  in `panel/backend/internal/api/csrf.go` are exempt.
- Machine clients may send `Authorization: Bearer <session-token>` anywhere a
  cookie would work. Edge nodes and stacks use their own bearer tokens on the
  `/api/nodes/heartbeat`, `/api/stacks/*` and `/api/edge/*` routes.
- Permission gates are enforced server-side per route (`requirePermission`,
  `requireAnyPermission`, `requireInstance`). A missing/expired credential is
  `401 Unauthorized`; an authenticated caller without the permission/key is
  `403 Forbidden`.
- API keys (`/api/me/api-keys`) can be created, listed, updated and deleted,
  but are **not** currently accepted as bearer credentials by the auth
  middleware. Treat them as stored credentials for future use / rotation
  bookkeeping, not as an auth mechanism, until that is wired explicitly.
- Account lockout applies to repeated failed logins (`Retry-After` on 429);
  per-IP rate limiting is described below.

## Requests

- Bodies are JSON unless the route is a file/package upload (multipart or
  octet-stream).
- The global body cap is operator-configurable (Firewall tab, default 10 MiB);
  backup uploads and per-instance backup chunks get a 1 GiB cap and ticket
  attachments 32 MiB.
- Unknown/invalid `Content-Type` is rejected with `415`; suspicious paths
  (`..`, script payloads) with `400`; disallowed methods with `405`.
- Handlers validate enum-like filters (ticket status/priority/category,
  notification category/priority, `is_read`, timestamps) and return `400` with
  a human-readable message.

## Responses and errors

- Successful responses are JSON objects/arrays (or file bytes for download
  routes). Some list endpoints set `X-Total-Count`.
- Errors from most existing handlers are **plain text** (`http.Error`) with the
  correct status code; a few newer handlers return a JSON object
  (`{"error": "..."}`), e.g. metrics history validation. This is deliberate:
  the SPA reads the body as text. Clients should branch on the HTTP status
  first and treat the body as an optional human-readable message. Do not
  assume every error body is JSON.
- `500` bodies are intentionally generic ("server error"); detailed causes stay
  in server logs. Do not parse them.

## Pagination, filtering, sorting

Pagination is per endpoint, but bounded everywhere server-side (handlers and/or
repositories clamp out-of-range values). Passing an oversized `limit` never
produces an unbounded query.

| Endpoint family | Params | Effective cap |
|---|---|---|
| `GET /api/tickets` | `limit`, `offset` | limit ≤ 100 (default 100) |
| `GET /api/notifications` | `limit`, `offset` | limit ≤ 100 (default 50); `X-Total-Count` |
| `GET /api/activity` | `limit` | ≤ 500 |
| `GET /api/nodes/{id}/heartbeats` | `limit` | ≤ 288 (default 60) |
| `GET /api/instances/{id}/metrics/history` | `limit`, `minutes` | ≤ 1000 (default 500) |
| `GET /api/instances/{id}/audit` | `limit`, filters | ≤ 100 (page mode) / ≤ 500 (export mode) |
| `GET /api/instances/{id}/runs` (automation) | `limit`, `offset` | repository clamps to ≤ 200 |
| `GET /api/applications/{id}/runs` | `limit`, `status` | repository clamps to ≤ 200 |
| `GET /api/mods/{id}/history` | `limit` | repository clamps to ≤ 200 |
| `GET /api/me/instances` | `page`, `page_size` | pagination only when either param is present; `page_size` ≤ 200 |

Filtering is explicit per endpoint (examples: tickets `category`, `priority`,
`status`, `search`, `mine`; activity `category`, `action`, `user_id`;
instance audit `action`, `actor`, `source`, `ip`, `from`, `to`; notifications
`is_read`, `category`, `priority`, `q`). Sort order is fixed by the server —
there is no client-controlled `ORDER BY`/column parameter, so sorting cannot be
used for SQL injection or expensive arbitrary sorts.

## Rate limiting and request protection

- Global middleware (`internal/api/security_middleware.go`) applies the
  Firewall's per-IP requests-per-minute cap (default 600; `0` disables), an
  optional global ceiling while Under-Attack is enabled, and an optional
  auto-stop/DDoS reaction. Static assets are exempt.
- Exceeding a limit returns `429` with `Retry-After`; the DDoS stop returns
  `503`; policy blocks return `403`.
- Login also has per-account lockout with `Retry-After` (accounts are locked
  after repeated failures for a cooldown window).
- CSRF, body-size, content-type and path validation run before handlers as
  described above.

## Event delivery

- `GET /api/notifications/stream` is a server-sent-events stream scoped to the
  authenticated user (permission-gated). Events are in-process pushes; an SSE
  reconnect re-reads current rows via the normal list endpoint. There is no
  replay cursor guarantee — clients should refetch the list after reconnect.
- AI chat exposes an SSE twin of the JSON chat endpoint; its contract is
  request/response streaming only, not a durable event log.
- Email notifications are enqueued after handler response and delivered by an
  in-process worker with retries (3 attempts, 2s/10s backoff). Delivery is
  best-effort and not deduplicated across retries; there is no outbound
  webhook API in v1.
- Mod runtime events (`internal/modengine/eventbus.go`) are in-process only and
  are not exposed as webhooks.

## Extension boundaries

Extensions are declarative packages that run through the same auth pipeline as
core features; none of them receive a bypass.

- **Mods (`.kspm`, `internal/modengine`)** — ZIP with a strict root
  `manifest.json`; typed settings/scopes, slots, assets, lifecycle
  (`activate`/`deactivate`/`upgrade`) and cron schedules. Scripts run in a Goja
  sandbox with capability-gated host bindings; mods do not get direct database
  handles or arbitrary panel state access. Install/upgrade/backup-and-swap is
  transactional at the file-tree level (rollback on failure, `.data/`
  preserved).
- **Instance pages (`instance_pages/`)** — YAML-authored tabs with content
  types `html` (sandboxed iframe), `markdown`, `blocks`, `react`. Page actions
  are allow-listed and executed through panel/edge endpoints that re-check
  instance permissions; the injected `window.KSPageSDK` is the only supported
  bridge (actions, files, shell, navigate, KV/storage, websocket). Authoring
  rules and limits are in `instance_pages/GUIDE.md`; the SDK contract is
  `panel/frontend/src/shared/lib/customPageSdk.ts`.
- **Themes (`themes_market/`)** — JSON theme documents validated by
  `internal/themeval`; applied as CSS variables/design tokens, not executable
  code.
- **Applications / Stacks** — manifests with a config schema and declared
  permissions; packages are installed into edge runtimes via the edge RPC
  client. Manifest/package URLs go through the shared SSRF-hardened downloader,
  and every install/run endpoint is permission-gated in the panel.
- Core behavior does not depend on any optional mod/theme/page being present;
  a missing extension degrades to its empty state.

## Documentation maintenance

When a route family's contract changes (pagination cap, error shape, auth
requirement, event semantics), update this file and
`docs/features.md` in the same change. The route table remains the source of
truth in `panel/backend/internal/api/server.go`.
