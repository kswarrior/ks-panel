# Panel API reference

The panel exposes a single JSON HTTP API (default port `5050`). Routes live in
`panel/backend/internal/api/server.go`; handlers in
`panel/backend/internal/api/handlers/`.

## Conventions

- Content-Type: `application/json` for API routes.
- Auth: HttpOnly `session_id` cookie + `X-CSRF-Token` on mutating browser
  requests. Edge/public routes use token-in-body (heartbeat, tunnel, config,
  stacks announce) and sit outside session middleware.
- Errors: JSON `{ ok:false, error: "…" }` or handler-shaped responses.
- Permission gates: umbrella key implies all verbs; granular keys narrow
  routes (`requireUmbrellaOrAction`, `requirePermission`,
  `requireAnyPermission`).

## Route inventory (condensed)

### Public (no session)
| Method | Path | Handler |
|--------|------|---------|
| GET | `/health` | inline `{"status":"ok"}` |
| GET | `/api/csrf-token` | `CSRFTokenHandler` |
| POST | `/api/auth/login` | `LoginHandler` |
| POST | `/api/auth/switch-login` | `SwitchLoginHandler` |
| POST | `/api/auth/logout` | `LogoutHandler` |
| POST | `/api/auth/register` | `RegisterHandler` |
| POST | `/api/auth/send-verify` | `SendVerifyCodeHandler` |
| POST | `/api/auth/verify-email` | `VerifyEmailHandler` |
| GET | `/api/auth/flags` | `PublicAuthFlagsHandler` |
| GET | `/api/auth/device-id` | `DeviceIdHandler` |
| GET | `/api/auth/oauth/providers` | `OAuthPublicProvidersHandler` |
| GET | `/api/auth/oauth/{provider}/start` | `OAuthStartHandler` |
| GET/POST | `/api/auth/oauth/{provider}/callback` | `OAuthCallbackHandler` |
| GET | `/api/settings/panel-name` | `PanelNameHandler` |
| GET | `/api/themes` | `ListThemesHandler` |
| GET | `/api/settings/panel-logo` | `PanelLogoHandler` |
| GET | `/api/settings/favicon` | `FaviconHandler` |
| GET | `/favicon.ico` | `FaviconHandler` |
| GET | `/api/authority/branding` | `AuthorityBrandingHandler` |
| GET | `/api/users/{id}/profile` | `GetUserProfileHandler` |
| GET | `/api/users/{id}/avatar` | `UserAvatarImageHandler` |
| GET | `/api/users/{id}/banner` | `UserBannerImageHandler` |
| POST | `/api/nodes/heartbeat` | `HeartbeatIngestHandler` |
| POST | `/api/stacks/heartbeat` | `StackHeartbeatHandler` |
| POST | `/api/stacks/announce` | `StackAnnounceHandler` |
| GET | `/api/stacks/token/me` | `StackTokenMeHandler` |
| GET | `/api/stacks/token/instances` | `StackTokenInstancesHandler` |
| GET | `/api/stacks/token/metrics` | `StackTokenMetricsHandler` |
| GET | `/api/edge/tunnel` | `tunnel.Handler` |
| GET | `/api/edge/config` | `EdgeConfigHandler` |

### Protected (session) — selected

**Me / account**
- GET/PUT `/api/me`, `/api/me/change-username`, `/api/me/change-password`,
  `/api/me/auth`, `/api/me/profile`, PUT `/api/me/avatar`,
  DELETE `/api/me/avatar`, POST/DELETE `/api/me/banner`,
  GET/PUT/DELETE `/api/me/theme-settings`, GET/POST/PUT/DELETE
  `/api/me/api-keys`, GET `/api/me/instances`.

**Users / roles**
- GET/POST `/api/users`, PUT/DELETE `/api/users/{id}`,
  POST `/api/users/{id}/suspend|unsuspend`.
- GET/POST `/api/roles`, PUT/DELETE `/api/roles/{id}`.
- GET `/api/permissions`, GET `/api/roles/providers`.

**Settings / authority / AI**
- GET/PUT `/api/settings`, POST/DELETE `/api/settings/logo|favicon`.
- GET/PUT `/api/authority`,
  POST `/api/authority/app/regenerate-secret`.
- GET `/api/ai/config` (masked), PUT `/api/ai/config`,
  POST `/api/ai/test`, POST `/api/ai/chat|/chat/stream`,
  GET/POST `/api/ai/threads`, GET/PUT/DELETE
  `/api/ai/threads/{id}`, DELETE `/api/ai/ticket/{id}`,
  GET `/api/ai/usage`.

**Themes**
- POST `/api/themes|/themes/url`, GET `/api/themes/market`,
  POST `/api/themes/market/install`, POST `/api/themes/validate`,
  PUT/DELETE `/api/themes/{id}`, GET `/api/themes/{id}/download|/revisions`,
  POST `/api/themes/{id}/rollback/{rev}`,
  PUT `/api/themes/assignments`, GET `/api/themes/owners`.

**Frontend packages / API keys (admin)**
- GET `/api/frontend-packages`, POST `/api/frontend-packages/install-url|/upload`,
  POST `/api/frontend-packages/{id}/activate|/default`,
  DELETE `/api/frontend-packages/{id}`.
- GET/POST `/api/api-keys`, PUT/DELETE `/api/api-keys/{id}`.

**Database hosts**
- GET/POST `/api/database-hosts`, GET `/api/database-hosts/engines`,
  PUT/DELETE `/api/database-hosts/{host_id}`, POST `/api/database-hosts/{host_id}/test`,
  GET `/api/database-hosts/{host_id}/allocations`.

**Nodes**
- GET/POST `/api/nodes`, PUT/DELETE `/api/nodes/{id}`,
  POST `/api/nodes/{id}/rotate-token|setup-local|purge-local`,
  GET `/api/nodes/{id}/heartbeats`,
  POST `/api/nodes/{id}/probe`, GET `/api/nodes/{id}/ping`,
  POST `/api/nodes/probe`.
- GET/POST/PUT/DELETE `/api/nodes/{id}/wss-channels/{cid}`.
- GET `/api/nodes/{id}/update-info|update-check`,
  POST `/api/nodes/{id}/update-apply|reinstall|reinstall-background`.
- GET/POST `/api/nodes/{id}/files` (view/edit), POST `/api/nodes/{id}/files/url|clone`,
  GET/POST `/api/nodes/update-windows`, PUT/DELETE `/api/nodes/update-windows/{wid}`,
  POST `/api/nodes/update-windows/toggle-all`.

**Templates / Mods / Applications / Stacks**
- Full CRUD under `/api/templates`, `/api/mods`, `/api/applications`,
  `/api/stacks` plus from-URL install, grants, activate/deactivate,
  install/reinstall, runs, schedules, secrets, env.

**Instance Pages**
- GET/POST `/api/instance-pages`, POST `/api/instance-pages/bulk`,
  POST `/api/instance-pages/execute-action`,
  POST `/api/instance-pages/execute-module-action`,
  GET/PUT/DELETE `/api/instance-pages/kv`,
  POST `/api/instance-pages/import|/import/url|/import/marketplace|/import/local`,
  GET `/api/instance-pages/marketplace|/local`,
  POST `/api/instance-pages/import/marketplace/resync`,
  GET/PUT/DELETE `/api/instance-pages/{id}`,
  POST `/api/instance-pages/{id}/link|/actions`, POST `/api/instance-pages/{id}/build`,
  GET `/api/instance-pages/{id}/bundle.js|bundle.css`.
- `/api/instance-page-modules/…` (upload/install/uninstall/serve assets).

**Instances** (per-instance access resolved server-side)
- GET `/api/instances`, POST `/api/instances` (deploy),
  GET `/api/instances/cached-resources`.
- GET `/api/instances/{id}`, GET `/api/instances/{id}/access`.
- POST `/api/instances/{id}/start|stop|kill|restart|reinstall|suspend|unsuspend`,
  PUT `/api/instances/{id}/identity`, PUT `/api/instances/{id}`,
  DELETE `/api/instances/{id}`.
- POST `/api/instances/{id}/actions/{actionId}/invoke|stop|stdin`,
  POST `/api/instances/{id}/install/stdin`.
- GET `/api/instances/{id}/terminal|workflow|startup` (WS bridges).
- GET/POST/DELETE `/api/instances/{id}/files`,
  GET `/api/instances/{id}/files/read`,
  POST `/api/instances/{id}/files/url`.
- Secrets: GET/POST `/api/instances/{id}/secrets`, GET/DELETE
  `/api/instances/{id}/secrets/{key}`.
- Users: GET/POST/PUT/DELETE `/api/instances/{id}/users/{user_id}`.
- Databases: full CRUD + reveal/rotate/update/test/export/delete/retry +
  backups (list/create/download/restore/cancel/delete) under
  `/api/instances/{id}/databases/{db_id}/backups`.
- Automation: GET/POST/PUT/DELETE `/api/instances/{id}/automation/…`,
  runs, trigger/pause/resume/cancel.
- Processes: GET `/api/instances/{id}/processes`, POST `…/processes/kill`.
- Metrics: GET `/api/instances/{id}/metrics|/metrics/history`,
  GET `/api/instances/{id}/live`, GET `/api/instances/{id}/ports`,
  PUT `/api/instances/{id}/ports`.
- Snapshots: GET/POST/DELETE `/api/instances/{id}/snapshots/…` +
  schedules under `…/snapshots/schedules`.
- Backups: GET/POST/PUT/GET-DOWNLOAD/POST-restore/DELETE under
  `/api/instances/{id}/backups/…`.
- Audit: GET `/api/instances/{id}/audit`.
- SFTP: GET/POST-enable/POST-rotate/POST-disable
  `/api/instances/{id}/sftp`.

**System / security / database (ACCESS_ADMIN_PANEL)**
- GET `/api/system`, GET/POST update-info|update-check, POST update-apply,
  POST reinstall, GET reinstall-script, POST reinstall-background,
  POST stop, GET/POST/PUT/DELETE update-windows,
  GET/PUT update-auto.
- GET `/api/security`, POST `/api/security/attack`,
  GET/PUT `/api/security/config`, POST `/api/security/ddos/reset|stop`,
  GET `/api/security/ddos/script`, POST `/api/security/ddos/background`.
- GET/DELETE `/api/security/sessions/{id}`, POST
  `/api/security/sessions/revoke-all`, GET
  `/api/security/status`.
- GET/POST unlock, GET/POST generate/consume recovery codes,
  GET lockout.
- GET/POST `/api/database`, GET `/api/database/engines`,
  POST `/api/database/engine`, GET/PUT
  `/api/database/verify/config`, GET/POST `/api/database/verify`.
- Backups: GET/POST `/api/database/backups`,
  POST `/api/database/backups/upload|/upload/url`,
  GET/POST/PUT/DELETE schedules, POST prune, GET/PUT s3,
  POST s3/pull|push, GET/POST/DELETE `{id}` download|restore.

**Notifications**
- GET `/api/notifications`, GET unread-count|stats,
  GET `/api/notifications/stream` (WS), GET/PUT prefs,
  PUT read-all, DELETE all, GET/PUT/DELETE `/{id}`,
  POST create (broadcast).

## Permission gates on key areas

- `ACCESS_ADMIN_PANEL`: system, security, database, activity, stacks
  nav/assets, mods slots/assets.
- `MANAGE_INSTANCES` / instance-scoped keys: instance lifecycle, files,
  ports, secrets, users, databases, automation, snapshots, backups, SFTP.
- `MANAGE_TEMPLATES` / `MANAGE_MODS` / `MANAGE_APPLICATIONS` /
  `MANAGE_STACKS` / `MANAGE_INSTANCE_PAGES`: respective catalog CRUD +
  grants/activate.
- `MANAGE_USERS` / `MANAGE_ROLES` / `MANAGE_API_KEYS` / `MANAGE_NODES` /
  `MANAGE_TICKETS` / `MANAGE_NOTIFICATIONS` / `MANAGE_THEMES` /
  `MANAGE_FRONTEND_PACKAGES`: respective admin areas.
- `VIEW_SETTINGS` / `SETTINGS_EDIT`: settings + authority.
- `MANAGE_PANEL_UPDATE`: panel self-update.
- `VIEW_ACCOUNT`: own profile.
