# Panel security

Authentication, authorization, and the security surface of the panel.

## Authentication

- Session cookie `session_id` (HttpOnly). `internal/auth/session_manager.go`,
  `session_policy.go`, `cookie.go`.
- Login: `POST /api/auth/login` sets the cookie;
  `POST /api/auth/switch-login` returns a token in the body without clobbering
  the primary cookie (multi-account switcher).
- Logout: `POST /api/auth/logout`.
- Registration: `POST /api/auth/register`, `POST /api/auth/send-verify`,
  `POST /api/auth/verify-email`; flags via `GET /api/auth/flags`; device id
  via `GET /api/auth/device-id` (per-device account limit).
- OAuth: `GET /api/auth/oauth/providers`, `GET|POST
  /api/auth/oauth/{provider}/start|callback`.

## Authorization

- Permission engine: `internal/permissions/engine.go` + `keys.go`.
- Umbrella keys imply all verbs in an area; granular per-action keys narrow
  routes. Umbrella-or-action pattern used throughout `server.go`.
- Instance-scoped access: `handlers/instance_permissions.go` (dot keys named
  after panel pages) + `handlers/instance_native_access.go`
  (`resolveInstanceAccess`: owner / `INSTANCES_ALL` / linked subuser; legacy
  Unrestricted only for fleet-wide Instances-area key holders).
- Admin-only areas gated by `ACCESS_ADMIN_PANEL` (system, security, database,
  activity, stacks nav/assets, mods slots/assets).
- Panel self-update gated by `MANAGE_PANEL_UPDATE`.

## MFA & password policy

- TOTP authenticator-app connection: `internal/auth/mfa.go`;
  `POST /api/authority/app/regenerate-secret` (edit-gated, returns secret once
  for QR code).
- Recovery codes: generate/consume/status via security authentication tab.
- Password policy + history: `internal/auth/password_policy.go`,
  `password_history.go`.
- Account lockout: `internal/auth/account_lockout.go`;
  `GET /api/security/authentication/lockout`, `POST …/unlock`.

## CSRF

`internal/api/csrf.go`. `CSRFMiddleware(CSRFTokenInstance)` skips safe
methods, WS upgrades, static assets, Bearer auth, and public exempt families.
Browser POSTs without `X-CSRF-Token` get 403; SPA fetches token from
`GET /api/csrf-token`.

## Security headers

`internal/api/security_headers.go` + `SecurityHeadersMiddleware`:
CSP (`unsafe-inline` for script/style only — SPA inlines bootstrap + Vite
styles), HSTS, nosniff, DENY, X-XSS-Protection. Mounted before
`SecurityMiddleware` so even 429/403/503 responses carry headers. Never wraps
the ResponseWriter so WS hijacks keep working.

## Security middleware & telemetry

`internal/api/security_middleware.go` + `security_status.go`: records one
`security_requests` row per inbound request (async INSERT). Powers the
Security admin page: RPS, top IPs, blocked, errors, bandwidth, login attempts,
etc. Endpoints:
`GET /api/security`, `POST /api/security/attack` (attack-status toggle),
`GET|PUT /api/security/config`,
`POST /api/security/ddos/reset|stop`, `GET /api/security/ddos/script`,
`POST /api/security/ddos/background` (emergency port-switch script `ddos.sh`),
`GET|POST /api/security/sessions`, `DELETE /api/security/sessions/{id}`,
`POST /api/security/sessions/revoke-all`, `GET /api/security/status`,
`GET /api/security/authentication/lockout`, `POST …/unlock`,
`GET|POST …/recovery-codes`.

## Rate limiting / body size

- `internal/api/rate_limiter.go` + `internal/security/` rate-limit state.
- `DynamicMaxBodySize()`: operator-configured cap from live security state;
  chunked backup PUTs get a 1 GiB lift.
- `RequestValidationMiddleware`: rejects `../`, `<script`, unknown
  Content-Types (415); bypasses WS + static assets; allowlists octet-stream.

## Input hygiene

- `SanitizeMiddleware`: strips NUL/controls from query params (safe for WS
  handshakes + static assets).
- Page actions allow-listed per type (`pageaction` on edge); archive bomb caps
  (10k entries, 4 GiB unpacked); ZipSlip guards; 1 MB body limit; 4 MiB per-
  stream output cap; heredoc marker randomization.

## Secrets

- Provider keys never reach the browser (AI proxy; masked config read).
- `kspanel.env` mode `0600` (DB password in DSN).
- Database host credentials encrypted; application/mod/stack secrets write-only
  (GET masks to `is_set`).
- SFTP credentials masked on GET; rotate/disable via POST.
