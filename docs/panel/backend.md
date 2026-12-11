# Panel backend

The backend is a single Go HTTP server built on `go-chi/chi` (`v5`).

## Router (`internal/api/server.go`)

`NewRouter()` builds the full route table. The middleware chain (in order):

1. `middleware.Recoverer`, `RequestID`, `Logger`
2. `StripSlashes` (trailing-slash normalization)
3. CORS — `AllowOriginFunc` echoes the request origin (spec-compliant with
   `AllowCredentials: true`; never `*` with credentials).
4. `SecurityHeadersMiddleware` — CSP/HSTS/nosniff/DENY + friends. Does not
   wrap the ResponseWriter, so WS hijacks (terminal, notifications stream,
   edge tunnel) keep working.
5. `SecurityMiddleware` — records one `security_requests` row per inbound
   request (async INSERT; logging failure never blocks the response).
6. `SanitizeMiddleware` — strips NUL/controls from query params (safe for WS
   handshakes and static assets).
7. `RequestValidationMiddleware` — rejects `../`, `<script`, unknown
   Content-Types (415); bypasses WS upgrades + static assets; allowlists
   octet-stream for chunked backup PUTs.
8. `XSSProtectionMiddleware` — nosniff + X-XSS-Protection.
9. `DynamicMaxBodySize()` — operator-configured request size cap from live
   security state.
10. `CSRFMiddleware(CSRFTokenInstance)` — skips safe methods, WS upgrades,
    static assets, Bearer auth, public exempt families (auth/*, heartbeat,
    edge tunnel, csrf-token). SPA fetches token from `GET /api/csrf-token`.

Route groups:

- **Public group** (no session): health, csrf-token, auth/login, logout,
  register, send-verify, verify-email, flags, device-id, OAuth
  (providers/start/callback), panel-name, themes, panel-logo, favicon,
  authority/branding, user profile/avatar/banner, nodes/heartbeat,
  stacks/heartbeat/announce/token/*, edge/tunnel, edge/config.
- **Protected group** (session via `AuthMiddleware`): `/api/me`, users,
  roles, permissions, settings, panel-pages, authority, AI, themes (writes),
  frontend-packages, api-keys, database-hosts, nodes, templates, mods,
  applications, stacks, instance-pages, instance-page-modules, tickets,
  stacks UI serving, instances (+ per-instance sub-resources), activity,
  notifications, system, security.

## Permission model

`internal/permissions/` defines:
- Umbrella keys per area (`MANAGE_USERS`, `MANAGE_NODES`, `MANAGE_INSTANCES`,
  `MANAGE_TEMPLATES`, `MANAGE_API_KEYS`, `MANAGE_MODS`, `MANAGE_APPLICATIONS`,
  `MANAGE_STACKS`, `MANAGE_INSTANCE_PAGES`, `MANAGE_TICKETS`,
  `MANAGE_NOTIFICATIONS`, `MANAGE_THEMES`, `MANAGE_FRONTEND_PACKAGES`,
  `ACCESS_ADMIN_PANEL`, `MANAGE_PANEL_UPDATE`, …).
- Granular per-action keys (`USERS_*`, `NODES_*`, `INSTANCES_*`, …) that
  narrow each route.
- Routes use `requireUmbrellaOrAction(group, action)` (umbrella OR verb) or
  `requirePermission(key)` / `requireAnyPermission(...)`.

Instance-scoped access is resolved in `handlers/instance_permissions.go`
(dot keys named after panel pages: `terminal.*`, `details.*`, `users.*`,
`files.*`, `sftp.*`, `ports.*`, `env.*`, `databases.*`, `automation.*`,
`manage.*`, `activity.*`), grouped in the Users modal. Resolution lives in
`handlers/instance_native_access.go` (`resolveInstanceAccess`: owner /
`INSTANCES_ALL` / linked subuser; legacy Unrestricted only for callers holding
a fleet-wide Instances-area key).

## Handlers

One file per domain under `internal/api/handlers/`. Notable:

| Handler file | Domain |
|--------------|--------|
| `auth_handler.go`, `auth_register_handler.go` | Authentication |
| `instance_handler.go` | Instance deploy/lifecycle |
| `instance_page_handler.go`, `instance_page_guard.go`, `instance_page_permissions.go` | Custom instance pages |
| `instance_terminal_handler.go`, `terminal_events_test.go` | Terminal bridge |
| `instance_files_handler.go` | Instance file manager |
| `instance_port_handler.go` | Port allocation |
| `instance_databases_handler.go`, `instance_database_backup_handler.go` | Databases |
| `instance_users_handler.go` | Instance users (access roster) |
| `automation_exec.go` | Automation jobs |
| `backup_schedule_handler.go` | Backup schedules |
| `node_handler.go`, `node_update_handler.go`, `node_rolling_update.go` | Node management |
| `template_handler.go` | Templates |
| `mod_handler.go`, `mod_events.go`, `mod_hostops.go`, `mod_settings_handler.go`, `mod_status_handler.go`, `mod_storage_handler.go` | Mods |
| `application_handler.go`, `application_installation_handler.go`, `application_run.go`, `application_schedule_handler.go`, `application_secret_handler.go` | Applications |
| `stack_handler.go`, `stack_op.go`, `stack_proxy.go`, `stack_remote.go`, `stack_serve.go`, `stack_token_api.go`, `stack_files.go` | Stacks |
| `theme_handler.go`, `theme_settings_handler.go` | Themes |
| `security_handler.go`, `security_status.go` | Security telemetry |
| `system_handler.go` | System snapshot |
| `update_handler.go`, `update_auto_handler.go`, `update_verify.go`, `update_window_handler.go` | Panel updates |
| `notification_handler.go`, `notification_hub.go` | Notifications |
| `ticket_handler.go`, `ticket_sla_handler.go`, `ticket_attachment_handler.go` | Tickets |
| `ai_chat_handler.go`, `ai_chat_extra.go` | AI assistant |
| `settings_handler.go`, `authority_handler.go`, `authentication_admin_handler.go`, `authority_branding_handler.go` | Settings / authority |
| `api_key_handler.go` | API keys |
| `user_handler.go` (users), `role_*`, `admin_handler.go` | Users / roles / admin |
| `database_handler.go`, `database_host_handler.go`, `database_verify_handler.go` | DB inspector + hosts |
| `sftp_handler.go` | SFTP credentials |
| `files_handler.go` | Files |
| `wss_channel_handler.go` | WSS channels |
| `activity_handler.go`, `activity_retention_handler.go` | Activity |
| `me_handler.go`, `me_auth_handler.go`, `profile_handler.go` | Self-service |

## Mod engine

`internal/modengine/`: `engine.go` (Goja VM runtime), `eventbus.go`,
`hostops.go`, `pkgstore.go`, `runtime.go`, `runtime_noop.go`,
`sandbox.go`, `schedules.go`, `settings.go`, `storage.go`, `status.go`,
`ui_bundle_test.go`. Mods install INACTIVE and activate only after the admin
approves every requested capability (`internal/repository/mod_repo.go`).

## Config

`internal/config/config.go`: DB config (`sqlite` default, `postgres`/`mysql`),
engine selection order (CLI flags → env → SQLite default), `kspanel.env`
persistence (`SaveDBConfig`, mode `0600`), `BuildDSNFromURL` for the
`--url host:port` form. `internal/config/engine.go` handles the dotenv file
and DSN building.
