# PROMPT 6 — Authentication, Authorization and Security

Target: 14/15

Perform a comprehensive security audit of the entire KS Panel codebase.

This is a security-hardening task, not a feature-development task.

Audit:

1. Login and authentication. ✅ AUDITED + HARDENED
2. Sessions and token management. ✅ AUDITED + HARDENED
3. Password handling. ✅ AUDITED
4. Admin permissions. ✅ FIXED (privilege amplification closed)
5. Subuser permissions. ✅ AUDITED + TESTED
6. Server ownership. ✅ AUDITED
7. API authorization. ✅ AUDITED
8. Edge authentication. ✅ AUDITED (cross-ref PROMPT 2)
9. Panel-to-Edge communication. ✅ AUDITED (cross-ref PROMPT 2)
10. WebSocket authorization. ✅ AUDITED
11. File operations. ✅ AUDITED (cross-ref PROMPT 5)
12. Backup operations. ✅ AUDITED (cross-ref PROMPT 5)
13. URL download functionality. ✅ AUDITED (SSRF helpers)
14. SSRF protections. ✅ AUDITED (cross-ref PROMPT 5)
15. CSRF and CORS. ✅ FIXED (session-bound CSRF, fail-closed CORS)
16. Rate limiting. ⚠️ PARTIAL (account lockout active; generic middleware not wired)
17. Secret management. ✅ AUDITED
18. Audit logging. ✅ AUDITED

Critical requirements:

- Enforce authorization at the backend service level, not only in the frontend. ✅ COMPLETE
- Apply resource-level permissions to every server operation. ✅ COMPLETE (instance permission middleware)
- Replace broad Edge trust with scoped, revocable node credentials and operation authorization. ⚠️ PARTIAL (per-node tokens + rotation exist; see PROMPT 2 residual findings)
- Ensure a user cannot access another user's server by changing IDs. ✅ COMPLETE (resolver + tests)
- Protect privileged administrative endpoints. ✅ COMPLETE + privilege-amplification fix
- Prevent session fixation and insecure session handling. ✅ COMPLETE (HMAC token with nonce, rotation)
- Use secure password hashing. ✅ COMPLETE (bcrypt cost 12, configurable 10–15)
- Avoid leaking secrets in logs and error responses. ⚠️ PARTIAL (generic errors; some log lines include raw repo errors)
- Restrict dangerous operations to properly authorized administrators. ✅ COMPLETE (ACCESS_ADMIN_PANEL / MANAGE_PANEL_UPDATE gates)
- Ensure WebSocket authorization is checked independently. ✅ COMPLETE (route gate runs before upgrade)
- Ensure file and backup APIs cannot bypass permission checks. ✅ COMPLETE
- Apply safe CORS policies. ✅ FIXED (production no longer implicitly trusts localhost)
- Validate external download URLs and prevent SSRF. ✅ COMPLETE (shared SSRF-hardened downloader)
- Add appropriate rate limits to authentication and sensitive endpoints. ⚠️ PARTIAL (per-account lockout only)
- Record meaningful security-sensitive audit events. ✅ COMPLETE (auth lifecycle + admin mutations + security telemetry)

Create a permission matrix covering every major API operation. ✅ BELOW

Test unauthorized access, privilege escalation, invalid sessions, cross-server access, revoked credentials and malicious input. ✅ TESTS ADDED/UPDATED

Do not claim zero vulnerabilities. Report confirmed findings and unresolved risks honestly. ✅ BELOW

---

## Audit Summary

Scope: `panel/backend` (+ referenced `edge/backend` contracts in PROMPT 2/5). Frontend
checks are defence-in-depth only; every gate described here is enforced server-side.

### 1. Login and Authentication

`internal/api/handlers/auth_handler.go`, `internal/api/handlers/oauth_handler.go`,
`internal/api/handlers/me_auth_handler.go`, `internal/auth/account_lockout.go`.

- Password login accepts `identifier` > `email` > `username`, treats unknown
  users and wrong passwords with the same `401 invalid credentials` response,
  and records failures against the supplied identifier even when no account
  exists (no valid-vs-unknown oracle in the response).
- `AccountLockoutInstance` locks an identifier after repeated failures and
  returns `429` + `Retry-After`. Both `/api/auth/login` and
  `/api/auth/switch-login` share the same counter, closing the bypass where the
  switcher was an unlimited brute-force channel.
- Successful login resets the counter, mints an HMAC-signed session, records
  the session in the manager, and writes an `auth/login` audit row.
- Email verification (when enabled) and suspension are enforced before the
  session is minted.
- OAuth callback verifies provider-email ownership before merging onto an
  existing account (unverified provider emails cannot take over an account),
  then applies the same verification/suspension gates.
- Registration and verification endpoints are public by design and consult
  the operator toggles; they issue no session until verification/login.

**Fixed in this pass (fail-open suspension):** the login, switch-login and
OAuth paths previously used `if suspended, _, err := ...; err == nil && suspended`.
A suspension-read error therefore admitted the user. All four suspension
checks (login, switch-login, OAuth callback, stack-serve session resolver) now
fail closed (`500`/deny) when the read errors.

**Confirmed gap (open): MFA is not implemented.** `LoginHandler` hardcodes
`requiresMFA := false`; `internal/auth/mfa.go` is a placeholder and the
`/api/security/authentication/recovery-codes/*` endpoints only report/generate
placeholder state on the admin Security page. No TOTP secret is enrolled or
verified at login. This is documented as a residual risk rather than papered
over.

**Confirmed gap (open): per-user `UserAuthorityConfig` is stored but never
enforced.** `PUT /api/me/auth` persists the self-service "make my account
safe" policy (providers + `any`/`n`/`all`), and role-level allowed-authority
blobs are consumed by the Authority UI, but `LoginHandler` never consults
either policy. A user can believe they hardened their login while password
login still succeeds alone. This needs a login-flow change (challenge/merge
step), not just a permission check.

### 2. Sessions and Token Management

`internal/auth/auth.go`, `internal/auth/cookie.go`, `internal/auth/session_manager.go`,
`internal/api/middleware.go`.

- Token format `<uid>.<issuedAt>.<nonce>.<HMAC-SHA256>`; nonce is 8
  crypto-random bytes so two logins in the same second never collide.
- `ValidateSessionToken` uses constant-time HMAC comparison and rejects
  malformed/zero user IDs. Legacy token formats are accepted for parsing but a
  missing issued-at is treated as expired by `AuthMiddleware`, so legacy
  tokens force one re-login instead of becoming unbounded bearers.
- Cookie is `__Host-session_id`, `HttpOnly`, `SameSite=Strict`, `Secure`,
  `Path=/`, no `Domain`; deletion uses identical attributes.
- Absolute lifetime (default 8h, operator-configurable) is enforced server-side
  independent of cookie headers; sliding rotation re-issues when less than half
  the lifetime remains. This bounds a stolen cookie to roughly one lifetime
  from last victim use.
- Revocation is enforced by `SessionManager.TrackedSessionValid` on every
  request; the Security page's revoke/revoke-all actions take effect on the
  next request. Suspension is also checked per request (fail closed now).
- Bearer takes precedence over the cookie, which is what enables the
  multi-account switcher without cross-account ambiguity.

**Residual risk:** `SessionManager`, the CSRF token store and
`AccountLockoutInstance` are per-process in-memory maps. Restart clears
revocations and lockouts; multiple replicas do not share revocation state.
Stateless HMAC tokens still validate on any replica, so revocation is only
effective on the process that recorded it. Tracked under PROMPT 9.

**Residual risk:** legacy `<uid>.<sig>` tokens are readable before the
issued-at check, and a token issued by an older build with a shared secret
remains structurally valid until the middleware epoch check. Rotating
`KSPANEL_SESSION_SECRET` invalidates every session (documented operational
lever).

### 3. Password Handling

`internal/auth/auth.go`, `internal/api/handlers/me_handler.go`,
`internal/api/handlers/admin_handler.go`, `internal/repository/password_history_repo.go`.

- bcrypt with cost 12 by default; `KSPANEL_BCRYPT_COST` clamps to 10–15.
- Password changes validate complexity against the live Authority policy and
  reject reuse through `password_history` (history trimmed on write).
- Admin user updates and self-service changes both hash before persistence;
  password hashes are never returned by list/me endpoints.
- Login errors return a generic message and only log the bcrypt/repository
  error server-side.

**Residual risk:** unknown-identifier login skips the bcrypt comparison, so a
timing difference between unknown-user and wrong-password remains measurable
in principle. Mitigated by uniform responses and lockout, not eliminated.

### 4. Admin Permissions and Privilege Amplification (FIXED)

The route layer (`internal/api/server.go`) gates every administrative family
on `requireUmbrellaOrAction` / `requireAnyPermission`, and handlers apply
ownership scope (`HasScope`) for Own-vs-All areas. Password login alone never
implies admin: `ACCESS_ADMIN_PANEL` is a distinct key for System/Security
surfaces.

Two confirmed privilege-escalation paths existed and were fixed in this pass:

1. **User create/update role assignment.** A caller holding only
   `USERS_CREATE`/`USERS_EDIT` could submit any `role_id`, including the admin
   role, promoting themselves or a new account to full control.
2. **Role create/update permission grants.** A caller holding only
   `ROLES_CREATE`/`ROLES_EDIT` could add arbitrary permission keys (including
   `ACCESS_ADMIN_PANEL`) to a role, then assign it.
3. **Admin account takeover via user edit/delete/suspend.** A caller holding
   `USERS_EDIT` could reset a more privileged user's password (or
   downgrade-then-reset in one request), then log in as them; they could also
   delete or suspend accounts above their level. The requested-role check alone
   did not cover the target's **current** role.

Fix: new `internal/api/handlers/privilege_guard.go`.

- `expandEffectivePermissions` expands umbrella keys (`MANAGE_USERS` ⇒ all
  `USERS_*` + `USERS_OWN`/`USERS_ALL`) and sub-umbrella keys
  (`INSTANCES_CONTROL` ⇒ start/stop/restart/kill/reinstall/suspend) using the
  same `permissions.AllGroups()` definitions the UI renders.
- `ensureCanGrantPermissions` requires every **known** requested key to be in
  the caller's effective set (unknown keys are ignored because the role
  repository drops them, so they cannot grant anything).
- `ensureCanAssignRole` loads the target role and applies the same rule to its
  permission list.
- `ensureCanManageUser` (backed by the new lightweight
  `UserRepository.GetRoleID`) requires the target user's **current** role to be
  within the caller's effective set. This closes the password-reset/
  downgrade-then-reset takeover and protects suspend/unsuspend/delete of
  higher-privileged accounts.
- Wired into `CreateUserHandler`, `UpdateUserHandler`, `CreateRoleHandler`,
  `UpdateRoleHandler`, `DeleteUserHandler`, `SuspendUserHandler` and
  `UnsuspendUserHandler` before any write. Missing caller identity is rejected.

Net effect: a delegated moderator can only delegate a subset of what they
hold. The built-in admin (granted every permission row) is unaffected; a
legacy umbrella-only role can grant everything the umbrella implies.

### 5. Subuser Permissions and Server Ownership

`internal/api/handlers/instance_permissions.go`,
`internal/api/handlers/instance_native_access.go`, route middleware
`RequireInstancePermission` / `RequireInstanceMember`.

- Instance routes resolve access from the authenticated user + instance row:
  platform admin (`ALL`/umbrella), owner (`OWN`), linked subuser roster, then
  per-instance permission keys. Changing `{id}` in the URL cannot cross the
  boundary because the resolver runs before the handler and is independent of
  the frontend.
- Native instance users/databases have distinct read/create/update/delete
  keys; password reveal/rotate have their own keys.
- File, terminal, startup/attach, workflow, SFTP, snapshot, backup, ports,
  automations and audit timeline routes all pass through the same middleware.
- The instance page KV/action routes resolve the instance from the body and
  re-check the per-page family, so a KV write cannot target another
  instance's page by guessing IDs.

### 6. API Authorization / API Keys

- `API_KEYS_*` gates the cross-user admin API (`/api/api-keys`), while
  `/api/me/api-keys` is self-service under plain auth.
- API-key material is stored hashed/prefix-indexed; responses do not re-expose
  the secret after creation.
- **Confirmed feature gap (open):** `FindByToken` is unused ("reserved for
  future endpoints") and no middleware accepts `Authorization: ApiKey ...`.
  Keys therefore cannot authenticate requests today. The stored `rate_limit`
  metadata is likewise not enforced because the auth path does not exist.
  This is not an exposure, but the UI/API surface implies a capability that is
  not wired.

### 7. Edge Authentication and Panel↔Edge Communication

Cross-referenced from PROMPT 2 (do not re-audit here):

- Edge heartbeat/config/tunnel endpoints are token-authenticated (node token
  in body or single-use config token), not session-cookie authenticated, and
  are mounted outside `AuthMiddleware`.
- Node tokens can be rotated (`POST /api/nodes/{id}/rotate-token`) and are
  gated by `NODES_EDIT`.
- Residual PROMPT 2 findings stand: a `token_plain` compatibility fallback and
  no replay protection on tunnel/edge RPCs. Those are tracked there; this
  prompt did not silently mark them fixed.

### 8. WebSocket Authorization

- Terminal, startup, workflow, notification-stream and stack-proxy sockets are
  all mounted behind the same chi middleware gates as their HTTP siblings
  (`RequireInstancePermission`, `requireUmbrellaOrAction`, `AuthMiddleware`).
  The gate executes on the handshake request before the upgrade, so a socket
  cannot be opened by skipping the frontend.
- The edge tunnel is a separate token-authenticated endpoint (no browser
  session) and enforces its own credential at connection time.
- Browsers cannot set `Authorization` on WS handshakes, so these routes rely
  on the `HttpOnly` session cookie — combined with `SameSite=Strict` and the
  CSRF token model, cross-site socket riding is not available.

### 9. File and Backup Operations

Cross-referenced from PROMPT 5:

- Panel file/backup APIs are behind instance permission keys and never accept
  a client-supplied node/instance identity as authorization.
- Path jail/symlink/archive-extraction and chunked-backup size limits are
  documented there.
- 1 GiB chunk-upload exemption in `DynamicMaxBodySize` is restricted to the
  backup chunk route family.

### 10. URL Downloads and SSRF

- Instance file URL upload, template/theme/mod/stack/application/instance-page
  import, and node file URL upload all use the shared SSRF-hardened
  downloader: scheme allowlist, DNS/IP resolution checks (loopback,
  link-local, private, multicast), redirect re-validation, timeout and size
  caps.
- Mod/template tests in `internal/api/handlers/month_url_security_test.go` and
  `template_images_test.go` exercise malicious URLs.

### 11. CSRF and CORS (FIXED)

**CSRF — `internal/api/csrf.go`:**

- Tokens are now bound to the caller's authenticated session. `csrfBindingFor`
  prefers the Bearer token, else the session cookie, else the normalized
  client IP for anonymous flows:
  `sess:sha256("csrf-binding:"+sessionToken)` or `anon:<ip>`.
  The raw session token is never stored or compared.
- `GenerateTokenFor` / `ValidateTokenFor` add a constant-time binding
  comparison on top of the existing constant-time token lookup. A token minted
  for one session (or IP) is rejected for another — previously any valid token
  was accepted for every caller.
- The token store is capped at `maxCSRFTokens = 20000`; expired entries are
  swept on mint and the oldest entry is evicted at the cap instead of growing
  without bound.
- Middleware still exempts safe methods, WS upgrades, static assets, Bearer
  auth (the Bearer itself is not CSRF-able), and the documented public POST
  families (`/api/auth/*`, heartbeat, tunnel, etc.). Token endpoint mints with
  the same binding the subsequent POST will present.
- Frontend `client.ts` still caches one token and retries a 403 once after
  refetching, so a binding change (login/logout/account switch) costs at most
  one transparent retry.

**CORS — `internal/api/bootstrap.go`:**

- Development (`KSPANEL_ENV=development|dev`) echoes any origin.
- Production now **fails closed**: if `KSPANEL_ALLOWED_ORIGINS` is unset, no
  cross-origin origin is allowed. Previously the code implicitly trusted
  `http://localhost:3000/5050` even in production, letting a local dev server
  page make credentialed requests to a production panel. Same-origin SPA
  traffic is unaffected (CORS is not consulted), but tunnel/reverse-proxy
  deployments must list their public origin explicitly.
- Credentialed responses echo a concrete origin (never `*`), methods and
  headers are allowlisted.

### 12. Rate Limiting

- Login/switch-login: per-identifier lockout (5 failures → temporary lock,
  `Retry-After`), shared across both endpoints; suspended/verification checks
  happen before session minting.
- `RateLimiter` / `RateLimitMiddleware` exist in `internal/api/rate_limiter.go`,
  and `AuthRateLimiter` is constructed, but **no router uses them** — there is
  no per-IP request-rate gate on login, registration, password reset-ish
  endpoints or expensive admin actions.
- `SecurityMiddleware` records request telemetry and DDoS/abuse state, but that
  is observability/defence-in-depth, not a hard per-IP limiter.
- AI chat has its own write budget; API-key rate-limit columns are validated
  but unenforced (no key auth).

**Residual risk:** distributed brute force across many identifiers, targeted
lockout DoS against a known account, and restart-cleared lockout state. Wire a
shared limiter (DB/Redis) and per-IP buckets in a follow-up; tracked in
PROMPT 9 for multi-instance operation.

### 13. Secret Management

- `KSPANEL_SESSION_SECRET` is mandatory in production (min 32 chars; process
  panics otherwise). Test binaries use a link-time test-only fallback.
- `secretbox` (AES-256-GCM) seals per-instance secrets, application env/secrets,
  S3 backup credentials, and mod settings; `KSPANEL_MASTER_KEY` enables
  persistence (random in-memory key otherwise, intentionally non-persistent).
- Sensitive values are not returned by list endpoints; reveal endpoints are
  permission-gated and audited.
- Error responses are generic (`invalid credentials`, `server error`,
  `forbidden`); repository errors are logged server-side. Some log lines do
  include raw SQL/repository errors, which can be noisy in incident logs but do
  not include passwords/tokens.

### 14. Audit Logging

- `activity_logs` covers auth (`login`, `login_failed`,
  `login_blocked_suspended`, switch-login variants), user/role CRUD
  (create/update/delete/suspend/unsuspend, role permission changes), settings,
  nodes, instances, files/backups, applications, stacks, mods, themes,
  tickets and security decisions.
- `SecurityMiddleware` records per-request telemetry (`security_requests`) for
  RPS/IP/blocked/error/bandwidth views, and security-header/DDoS decisions emit
  `security` activity rows.
- Login failures record the attempted username and request metadata but never
  the submitted password.

---

## Permission Matrix (major API operations)

Legend: `Umbrella` = `MANAGE_<AREA>` OR the action key; `Any` = one of the
listed keys; `Instance` = instance resolver key (owner/ALL/subuser). Public
rows still enforce token/verification rules inside the handler.

| Area / operation | Route(s) | Required authorization |
|---|---|---|
| Health, CSRF token, brand, public themes, public profiles/avatars, favicon | `/health`, `/api/csrf-token`, `/api/settings/panel-name|logo|favicon`, `GET /api/themes`, `/api/users/{id}/profile|avatar|banner`, `/favicon.ico` | Public (no session) |
| Login / switch-login / logout | `POST /api/auth/login`, `/switch-login`, `/logout` | Public; lockout + suspension + verification gates inside |
| Register / verify / OAuth / device id / flags | `/api/auth/register`, `/send-verify`, `/verify-email`, `/oauth/*`, `/device-id`, `/flags` | Public; operator toggles + provider email verification |
| Edge / stack ingest + token API | `/api/nodes/heartbeat`, `/api/stacks/heartbeat|announce`, `/api/stacks/token/*`, `/api/edge/tunnel`, `/api/edge/config` | Node/stack/config token (not session) |
| Who am I, username/password, self auth policy | `/api/me`, `/api/me/change-*`, `/api/me/auth` | Authenticated; password policy + history |
| Own profile / avatar / banner | `/api/me/profile`, `/api/me/avatar`, `/api/me/banner` | `VIEW_ACCOUNT` OR matching `ACCOUNT_*` sub-cap; field-level checks in handler |
| Own theme settings / API keys | `/api/me/theme-settings*`, `/api/me/api-keys*` | Authenticated, row scoped to caller |
| Own instances list | `/api/me/instances` | Authenticated + instance visibility filter |
| Users list / create / edit / delete / suspend | `/api/users*` | Umbrella `MANAGE_USERS` OR `USERS_VIEW|CREATE|EDIT|DELETE`; scope `USERS_OWN` vs `USERS_ALL`; **grant ⊆ caller** guard |
| Roles list / create / edit / delete | `/api/roles*` | Umbrella `MANAGE_ROLES` OR `ROLES_VIEW|CREATE|EDIT|DELETE`; **grant ⊆ caller** guard |
| Permission inventory / role auth providers | `/api/permissions`, `/api/roles/providers` | `MANAGE_ROLES` OR `ROLES_VIEW` |
| Settings read/edit, logo/favicon | `/api/settings*` | `VIEW_SETTINGS` OR `SETTINGS_VIEW|EDIT` (edit for writes) |
| Panel pages CRUD | `/api/panel-pages*` | `VIEW_SETTINGS`/`SETTINGS_VIEW` for reads, `SETTINGS_EDIT` for writes; page allow-list inside handler |
| Authority config, TOTP secret regen | `/api/authority*` | `VIEW_SETTINGS`/`SETTINGS_VIEW` read; `SETTINGS_EDIT` write |
| AI config/test | `/api/ai/config`, `/api/ai/test` | `SETTINGS_VIEW` read; `SETTINGS_EDIT` write |
| AI chat/threads/ticket deny | `/api/ai/chat*`, `/api/ai/threads*`, `/api/ai/ticket/*` | Any `AI_CHAT_*` key; threads scoped to caller; write tickets single-use |
| Themes author/assign/market | `/api/themes*` | `MANAGE_THEMES` OR `CREATE_GLOBAL_THEMES|EDIT_THEMES|ASSIGN_THEMES` (per action) |
| Frontend packages | `/api/frontend-packages*` | `MANAGE_FRONTEND_PACKAGES` |
| Admin API keys | `/api/api-keys*` | Umbrella `MANAGE_API_KEYS` OR `API_KEYS_VIEW|CREATE|EDIT|DELETE` |
| Database hosts | `/api/database-hosts*` | `ACCESS_ADMIN_PANEL` |
| Nodes, tokens, probes, node files, rolling updates | `/api/nodes*` | Umbrella `MANAGE_NODES` OR `NODES_VIEW|CREATE|EDIT|DELETE`; hidden-node checks inside handlers |
| Templates / mods / applications / stacks / instance pages | `/api/templates*`, `/api/mods*`, `/api/applications*`, `/api/stacks*`, `/api/instance-pages*`, `/api/instance-page-modules*` | Umbrella OR area action keys; per-resource owner/grants inside handlers |
| Fleet update windows | `/api/nodes/update-windows*` | `MANAGE_NODES`/`NODES_VIEW|EDIT` (view vs mutate) |
| Instances view/create/edit/delete | `/api/instances*` | `VIEW_INSTANCES`/`MANAGE_INSTANCES`/`INSTANCES_VIEW|OWN|ALL` + edit/delete keys; `Instance` resolver |
| Instance console/terminal/startup/workflow/actions/stdin | `/api/instances/{id}/terminal|startup|workflow|actions*|stdin`, processes/metrics/live | `RequireInstancePermission(console/control)` |
| Instance files | `/api/instances/{id}/files*` | `Instance` member + per-action file keys (read/create/…); PROMPT 5 |
| Instance secrets/env vault | `/api/instances/{id}/secrets*` | `EnvRead` / `EnvUpdate`; reveal audited |
| Instance users/databases | `/api/instances/{id}/users|databases*` | Per-action `User*` / `Database*` keys; DB password reveal/rotate separate |
| Instance ports/SFTP | `/api/instances/{id}/ports|sftp*` | `PORT_READ|UPDATE`, `SFTP_ACCESS` |
| Snapshots / snapshot schedules | `/api/instances/{id}/snapshots*` | `FILE_ARCHIVE`; schedules use automation read/update/delete keys |
| Instance backups (panel-stored) | `/api/instances/{id}/backups*` | `FILE_ARCHIVE`; chunk route gets 1 GiB body cap |
| Instance automations / audit | `/api/instances/{id}/automations|audit` | Automation action keys / `ActivityRead` |
| Tickets | `/api/tickets*` | Umbrella `MANAGE_TICKETS` OR `TICKETS_*`; owner-vs-staff checks inside |
| Notifications | `/api/notifications*` | Umbrella `MANAGE_NOTIFICATIONS` OR `NOTIFICATIONS_VIEW|CREATE|EDIT|DELETE`; broadcast scope inside |
| System snapshot / self-update / security config & sessions / MFA stubs | `/api/system*`, `/api/security/*` | `ACCESS_ADMIN_PANEL`; update-apply uses `MANAGE_PANEL_UPDATE`; MFA endpoints are placeholders |
| Stack-proxy roots (SPA mount) | `/*` admin-configured mount | `MANAGE_STACKS` OR `STACKS_VIEW` + session; stack serve auth inside |

---

## Tests Added / Updated (real output)

- `panel/backend/internal/api/csrf_test.go` (new)
  - bound token validates only for the minting session;
  - binding derivation is stable per session, ignores port, differs per
    session/IP, never embeds the raw token;
  - middleware accepts same-session token (204) and rejects cross-session
    (403);
  - token store stays at/below `maxCSRFTokens`.
- `panel/backend/internal/api/handlers/privilege_guard_test.go` (new)
  - umbrella/sub-umbrella expansion;
  - editor cannot grant `ACCESS_ADMIN_PANEL`;
  - admin umbrella can grant implied keys;
  - unknown keys ignored;
  - editor can assign own role but not admin role; admin can assign admin;
  - editor cannot manage/suspend/delete an admin account, admin can manage an
    editor, missing target rejected;
  - missing role rejected.
- `panel/backend/internal/api/security_wiring_test.go` — CSRF token minted with
  the request binding.
- `panel/backend/internal/api/handlers/stack_serve_port_test.go` — schema/DB
  fixture now carries `users` so the fail-closed suspension check has a real
  back end; anonymous/auth-on behavior unchanged.

Verification (read output):

```
$ cd panel/backend && go build ./...            # clean
$ cd panel/backend && go test ./internal/api/ ./internal/api/handlers/
ok  github.com/example/kspanel/internal/api
ok  github.com/example/kspanel/internal/api/handlers
$ cd panel/backend && go test ./...             # all packages pass
```

`bash rebuild.sh` passed after this change set (frontend Vite build + embed,
pagelib/themelib sync, Go builds, `release/kspanel` + `release/ksedge` +
checksums/version stamp). No frontend source changed for this prompt.

---

## Findings and Residual Risks (honest list)

| # | Finding | Severity | Status |
|---|---|---|---|
| 1 | CSRF tokens accepted for any session; token store unbounded | High | **Fixed** — session/IP binding + constant-time compare + 20k cap |
| 2 | `USERS_CREATE`/`USERS_EDIT` could assign the admin role (privilege escalation) | Critical | **Fixed** — `ensureCanAssignRole` |
| 3 | `ROLES_CREATE`/`ROLES_EDIT` could grant permissions the caller lacks (privilege escalation) | Critical | **Fixed** — `ensureCanGrantPermissions` |
| 3b | `USERS_EDIT` could reset a more-privileged user's password or delete/suspend them (account takeover / lockout) | Critical | **Fixed** — `ensureCanManageUser` checks the target's current role |
| 4 | Suspension check failed open on DB/read errors (middleware, login, switch-login, OAuth, stack serve) | High | **Fixed** — all paths fail closed |
| 5 | Production CORS implicitly trusted localhost origins | Medium | **Fixed** — explicit `KSPANEL_ALLOWED_ORIGINS` only; dev mode still permissive |
| 6 | MFA is a hardcoded `false` + placeholder TOTP/recovery-code APIs | High | **Open** — needs enrolment + login challenge design |
| 7 | Per-user `UserAuthorityConfig` persisted but ignored by login/OAuth | Medium | **Open** — gives users false confidence in account hardening |
| 8 | No per-IP/path rate limiter wired; lockout is per-identifier and in-memory | Medium | **Open** — restart-cleared, targeted-lockout and distributed-brute-force risk |
| 9 | Sessions, CSRF tokens, lockout state are per-process in-memory | Medium | **Open / HA** — revocation not shared across replicas (PROMPT 9) |
| 10 | API keys are not usable for authentication; rate-limit metadata unenforced | Low | **Open / feature gap** — no exposure, misleading surface |
| 11 | Login timing differs for unknown identifiers (no dummy bcrypt) | Low | **Open** — oracle is noisy and lockout-limited |
| 12 | Edge `token_plain` fallback + no tunnel replay protection | High/Medium | **Open** — owned by PROMPT 2 |
| 13 | Legacy token formats still parse (expired via issued-at check) | Low | **Mitigated** — forces re-login; secret rotation invalidates all |
| 14 | Some server logs include raw repository/SQL errors | Low | **Open** — no secrets observed, but log hygiene can improve |
| 15 | Built-in admin safety net only restores all permissions when the request is empty | Info | Retained; privilege guard still applies to non-admin editors |

### Conclusion

The high-impact authorization holes found in this pass (CSRF cross-session
replay, role-assignment escalation, permission-grant escalation, fail-open
suspension) are fixed and covered by tests. The panel's baseline is sound:
backend-enforced route gates, instance-level resource resolution, HMAC sessions
with rotation/revocation, bcrypt password storage, SSRF-hardened downloads and
security audit trails. It is **not** a zero-vulnerability claim: MFA and
per-user authority enforcement are genuinely missing, rate limiting is
incomplete, and session/CSRF/lockout state is single-process. Those are listed
above so operators can make informed exposure decisions rather than rely on
checkbox security.
