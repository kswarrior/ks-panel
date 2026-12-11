# KS Panel & Edge — Complete Reference

Master document consolidating all panel and edge documentation. Covers architecture, every page/feature, APIs, database, security, performance, and futures.

---

## PART 1 — PANEL

### 1.1 Architecture

KS Panel is a two-part system: a central management **panel** and a lightweight **edge** agent on each host.

```
Browser (SPA) ◀── HTTP/WSS :8080 ──▶ Panel (Go) ◀── edge RPC ──▶ Edge (Go) per node
                                      │    SQLite/PG/MySQL              │ drivers
                                      └────────────────────────────────┘ docker/lxd/kvm/multipass/host
```

**Panel** (`panel/backend/`): Single Go HTTP server (`go-chi/chi`), serves embedded React SPA, owns DB, calls edge via `internal/edge/client.go`, runs background jobs (cron, scheduler, probe, health, telemetry, backup, datamove), hosts Mod Engine (Goja VM), instance-pages/themes embed libs (`pagelib`, `themelib`).

**Panel Frontend** (`panel/frontend/src/`): React + TS + Vite SPA. Entry `main.tsx` → `App.tsx` → `router.tsx`. Lazy-loads every authed page chunk. Styling: Tailwind + `--ks-*` CSS variables. Shared UI in `src/shared/components/ui/`; domain screens in `src/features/<domain>/pages/`.

**Edge** (`edge/backend/`): Go agent, no DB/UI. Exposes `/health`, accepts panel RPCs (lifecycle, exec, files, pageaction, inspect, ports, telemetry, heartbeat, tunnel, snapshot, install, update, sftp). Drivers shell out to real CLIs (docker, lxc, virsh, multipass, `/bin/sh`).

**Request flow**: Browser → panel API (`internal/api/handlers/`) → repository → DB. Cross-node → panel `internal/edge/client.go` → HTTP/WSS → edge `internal/<domain>/` → driver/exec → result back.

**Build**: `rebuild.sh` bumps `VERSION`, syncs `instance_pages/` → `pagelib/library/`, `themes_market/` → `themelib/library/`, builds frontend (Vite) → `internal/ui/dist`, builds `release/kspanel` + `release/ksedge` (Rust FFI via `scripts/build-rust.sh`), generates sha256 + `release/version.json`.

---

### 1.2 Panel Pages (consolidated per domain)

#### Auth — `Auth.md`
**Routes:** `/auth/login`, `/auth/register`, `/auth/verify-email` | **Gate:** Public

**Login:** Email/password + "switch login" (adds 2nd account without clobbering session cookie). OAuth buttons from `/api/auth/oauth/providers`. CSRF token from `/api/csrf-token`. Panel brand/theme/logo/favicon/authority branding read publicly for first paint. Device-id cookie for per-device limit.

**Register:** Form → `POST /api/auth/register`. Per-device limit via device-id. Email verification: `POST /api/auth/send-verify` → `POST /api/auth/verify-email`. Short-circuits when `verify_required` off.

**Verify Email:** Submit code → `POST /api/auth/verify-email`. Success → login.

#### Account — `Account.md`
**Route:** `/account` | **Gate:** `VIEW_ACCOUNT`

Edit profile scalars (about, social links, accent) via `PUT /api/me/profile`. `VIEW_ACCOUNT` umbrella implies all sub-caps; narrowed roles can hold `ACCOUNT_EDIT_BANNER`/`ACCOUNT_EDIT_ABOUT`/`ACCOUNT_EDIT_ACCENT`/`ACCOUNT_USE_AVATAR_SYMBOL`/`ACCOUNT_UPLOAD_AVATAR`. Field-level enforcement: role with only `ACCOUNT_EDIT_BANNER` cannot ship bio change on same PUT. Avatar/banner upload/delete via multipart (`POST|DELETE /api/me/avatar|banner`). Theme settings per theme: `GET|PUT|DELETE /api/me/theme-settings/{themeId}`.

#### Users — `Users.md`
**Routes:** `/users`, `/users/new`, `/users/:id/edit`, `/user/:id`, `/users/stats`, `/users/schedules` | **Gate:** `MANAGE_USERS`

List/create/edit/delete/suspend/unsuspend users. Umbrella-or-action gate per route. `UserForm` reused for new/edit. `UserDetail` read-only. `UserStats`/`UserSchedules` aggregated.

#### Roles — `Roles.md`
**Routes:** `/roles`, `/roles/new`, `/roles/:id/edit`, `/role/:id`, `/roles/stats`, `/roles/schedules` | **Gate:** `MANAGE_ROLES`

List/create/edit/delete roles. Permissions listing (`GET /api/permissions`) for role editor. Authorized providers picker (`GET /api/roles/providers`). `RoleForm` reused. `RoleDetail` read-only. `RoleStats`/`RoleSchedules` aggregated.

#### API Keys — `ApiKeys.md`
**Routes:** `/api-keys`, `/api-keys/new`, `/api-keys/:id/edit`, `/api-key/:id`, `/api-keys/stats`, `/api-keys/schedules` | **Gate:** `MANAGE_API_KEYS` (admin); self-serve via `/api/me/api-keys`

Admin cross-user key management. `MANAGE_API_KEYS` umbrella implies all; `API_KEYS_*` narrow. Self-serve keys under `VIEW_ACCOUNT`.

#### Nodes — `Nodes.md`
**Routes:** `/nodes`, `/nodes/new`, `/nodes/:id/edit`, `/node/:id`, `/nodes/stats`, `/nodes/schedules` | **Gate:** `MANAGE_NODES`

List/create/edit/delete nodes. Rotate token, setup-local/purge-local. Heartbeats, probe (`/health` dial), ping (lightweight). Named WSS channels per node (migration 062). Edge self-update: update-info/check/apply/reinstall. Node instance-files browser (jailed to edge `instances_dir`). Fleet rolling update (canary-first, check→apply→poll). Fleet update windows (cron + maintenance-window).

#### Instances — `Instance.md`
**Routes:** `/instances`, `/instances/new`, `/instances/new/advanced`, `/instance/:id/edit`, `/instances/stats`, `/instances/schedules`, `/instances/:id/*` | **Gate:** `VIEW_INSTANCES` (list) / `MANAGE_INSTANCES` (deploy/edit/stats) / instance-scoped dot keys for sub-pages

**Instances (list):** List instances (`GET /api/instances`) gated by any `VIEW_INSTANCES`/`MANAGE_INSTANCES`/`INSTANCES_VIEW`/`INSTANCES_OWN`/`INSTANCES_ALL`. Bulk cached resources for InstanceCard. Self-serve linked instances (`GET /api/me/instances`). Deploy → `/instances/new` requires `MANAGE_INSTANCES`.

**InstanceForm (deploy):** Choose template, configure spec (runtime, env, actions, healthcheck, labels, pages), select edge node, link Instance Pages library pages into `spec.pages[]`. Advanced options sub-route. Submit → `POST /api/instances` (edge lifecycle deploy RPC).

**AdvanceOptionPage:** Startup terminal, control page toggles, files root/lock/policy, resource limits, driver options.

**InstanceEditAdvanced:** Edit identity (rename, `InstPermManageRename`), update spec (`InstPermManageUpdate`). Recreate workload on create-time-only field changes.

**InstanceStats/InstanceSchedules:** Aggregated stats/schedules, gated by `MANAGE_INSTANCES`.

**InstanceDetail (shell + dynamic resolver):** `InstancePanel` shell syncs instance config into sidebar nav context. `InstanceDynamicPage` resolves URL slug against instance's deploy-time `spec` → `CustomPageView`. Native built-ins (Terminal, Files, Ports, Users, Databases, Automation, SFTP) gated by instance permission keys + control-page flags. Control pages (details/monitoring/manage/activity) as real pages. Custom slug only when `spec.pages` lists it. Home = slug `.`. SFTP card before whitelist check. Custom-page view permission (migration 094). Instance context for KSPageSDK.

**InstanceOverview (control pages):** Details tab (tiles + Controls card: uptime + Start/Stop/Restart/Kill, External ID copy). Monitoring tab (live CPU/RAM/disk graphs, AreaChart/DonutChart/Sparkline, network RX/TX, thresholds). Manage tab (rename/reinstall/destroy). Activity tab (audit trail). Section selector dropdown with search + live markers. Power buttons state-aware (stopped→Start; running→Stop/Restart/Kill; Kill confirms). Template allow-list for controls. Per-verb gates. Destroy fleet-wide. Live metrics via `useLiveMetrics` (15 min history, 240 samples). Uptime: live container uptime or DB `started_at`. External ID copy. Node/template links when user holds `MANAGE_NODES`/`MANAGE_TEMPLATES`. `fromMore` redirect to template's `more_page`.

**InstanceTerminal:** xterm.js, 20k scrollback, cursor blink, WebLinks. Multi-tab shells (Ctrl+Shift+T/W, Ctrl+Shift+Tab). WS bridge to `/api/instances/{id}/terminal` → ksedge `/api/edge/exec`. Reconnect with backoff. Font 9–28, maximize (Ctrl+Shift+Enter). Find (Ctrl+Shift+F). Copy/paste/select all/clear. Download output. Special keys (Esc, Tab, Ctrl+C/D/Z/L, arrows, Home/End, PgUp/Dn). Quick keys row. Context menu. Linux prompt init (`stty -echo`, `PS1='\w\$ '`, `stty echo`). `escTab` toggle. Per-pane status dots.

**InstanceFiles:** Directory listing with breadcrumbs, sort, show-hidden, limit 200. File kinds with glyphs. Monaco-based `FileCodeEditor` with syntax highlighting, multiple tabs, unsaved warnings, save with mtime check. Read cap `MAX_EDITOR_BYTES`. Image preview. Create file/folder (policy-gated). Rename, copy-to, chmod (octal `[0-7]{3,4}` ≤ `0o777`), delete (single+bulk). Upload: drag/drop, folder, multi-file concurrent (capacity 3), from-URL (SSRF-hardened), progress+speed, retry/cancel. Download single/bulk (tar.gz). Archive/extract (cancellable async, archive bomb caps, ZipSlip guards). Search (debounced 320ms). Disk usage. Clipboard copy/cut/paste (move = rename). Root lock/policy. Read-only mode. Job polling with backoff.

**InstancePorts:** Two views: Host→container mappings + Listening sockets. Mappings table: host/container port, protocol (tcp/udp), IP, remove. Add modal: ports 1–65535, valid IP, duplicate rejection. Live sockets: proto, local/remote addr, state. Non-docker: live sockets only, no reconciliation. Optimistic add → `PUT /api/instances/{id}/ports`.

**InstanceAutomation:** Three tabs: Tasks, Upcoming, Run history. Job cards: name, summary, status dot, schedule, next/last run, secrets, timeout, retries, overlap. Run now (`runAutomationNow`), pause/resume, edit (navigate to `/automation/edit?id=N`), delete, download YAML, import file/URL. Run history table with filters. Run detail modal: per-task expandable (stdout/stderr, exit code, attempts, duration), overall output/errors, cancel active. Auto-refresh 5s while active. `resolveAutomationControls` gates `allowEdit`.

**InstanceAutomationEditor:** Create/edit job (`?id=N`). Job: name, kind (shell/power/action/backup), command, steps (name/kind/if/timeout/retries), cron, timezone. Steps editor with conditional `if`. Secret refs, timeout, max retries, overlap policy. Save → `PUT /api/instances/{id}/automation/{job_id}`.

**InstanceUsers:** Linked users table (username, email, permissions badges, added date; owner = Full access). Add user modal: username/email + permission checkboxes grouped by catalog (terminal, details, files, sftp, ports, env, databases, automation, manage, activity). `DEFAULT_INSTANCE_USER_PERMISSIONS` pre-selected. Edit/remove (confirm). `can_manage` flag controls buttons. Owner always full access.

**InstanceDatabases:** Table: name, engine, allocation (managed/external), endpoint, username, password (vaulted `••••`, audited reveal). Create modal: name regex, engine (mysql/mariadb/postgres/mongodb/redis), mode (External/Panel-provisioned), host/port/username, password (8–128 or generate). One-time password reveal. Reveal/rotate/test/retry/edit creds. Delete: remove allocation or drop remote DB+login (confirm by typing name). Export: JSON/.env/URI, include password (requires `view_password`), copy/download. Backups sub-modal: create/cancel/restore/download/delete; MySQL/MariaDB/PostgreSQL only; requires `mysqldump`/`mariadb-dump`/`pg_dump`; auto-poll 4s. Max 25 records/instance. External = metadata only, panel never dials. State badges: ACTIVE/PENDING/PROVISIONING/ROTATING/DELETING/FAILED/DELETE_FAILED/RECOVERY_REQUIRED.

**InstanceAdvancedOptionsFullScreen:** Control page toggles, startup terminal, files root/lock/policy, resource limits, driver options.

#### Templates — `Templates.md`
**Routes:** `/templates`, `/templates/new`, `/templates/:id/edit`, `/template/:id`, `/templates/stats`, `/templates/schedules` | **Gate:** `MANAGE_TEMPLATES`

List/create/edit/delete/download templates. Install from URL (SSRF-guarded). TemplateForm sections: runtime, env, actions, healthcheck, labels, pages (links Instance Pages library). `TemplateForm` reused. `TemplateDetail` read-only. `TemplateStats`/`TemplateSchedules` aggregated.

#### Applications — `Applications.md`
**Routes:** `/applications`, `/applications/studio`, `/applications/new`, `/applications/:id/edit`, `/application/:id`, `/applications/:id/configure`, `/applications/stats`, `/applications/schedules` | **Gate:** `MANAGE_APPLICATIONS`

App catalog (Discord, WhatsApp, Telegram, Slack, custom). Install INACTIVE, activate after admin approves every capability. Install from URL (SSRF-guarded). Installations list. Detail/edit/delete/restore/purge. Grants per-capability; activation refuses until all granted. Activate/deactivate. Env/secrets/schedules/runs/logs/cancel/one-shot run. Studio (`/applications/studio`), configure (`/:id/configure`). Grant lifecycle mirrors mods.

#### Mods — `Mods.md`
**Routes:** `/mods`, `/mods/studio`, `/mods/view/:slug/*`, `/mod/:id`, `/mods/stats`, `/mods/schedules` | **Gate:** `MANAGE_MODS`; `ACCESS_ADMIN_PANEL` for mod screens

`.kspm` add-on packages. Install INACTIVE, activate after capability approval (DB r/w, terminal, container/VM control). Install from URL (SSRF-guarded `.kspm`). Samples. Engine status/enable. Storage root. Slots registry (`ACCESS_ADMIN_PANEL` + mods view). Asset streaming. Grants, activate/deactivate. Logs, history, status, rollback, download. Typed settings (secrets write-only). Mod Studio, mod-provided full-screen pages at `/mods/view/<slug>/<path>` (`ACCESS_ADMIN_PANEL`).

#### Stacks — `Stacks.md`
**Routes:** `/stacks`, `/stacks/new`, `/stack/:id`, `/stack/:id/files`, `/stacks/:slug/*`, `/stacks/stats`, `/stacks/schedules` | **Gate:** `MANAGE_STACKS`; `ACCESS_ADMIN_PANEL` for nav/assets

Isolated full-stack apps (dashboards, tools, trackers). Phase-0 catalog lifecycle; Phase-2 sidecar supervisor + UI/api proxy. Install from URL. Nav (`ACCESS_ADMIN_PANEL`). Engine status/enable. Grants, activate/deactivate, install/reinstall. Remote pairing: probe/rotate-token/pairing. Async op console (start/poll/stop). Workdir file manager. UI/page/SDK serving (`/api/stacks/v1/...`). Stack detail, files, view.

#### Instance Pages — `InstancePages.md`
**Routes:** `/instance-pages`, `/instance-pages/studio`, `/instance-pages/:id/studio`, `/instance-pages/:id`, `/instance-pages/stats`, `/instance-pages/schedules` | **Gate:** `MANAGE_INSTANCE_PAGES`

Reusable page definitions (HTML/markdown/blocks/react) for instance sidebar. List/bulk create. Execute custom/module action (access from body's `instance_id`). Per-page KV store (migration 078). Import file/URL/marketplace/local; resync marketplace. Link into templates. Execute action against instance (proxies to edge page-action). Build React page; serve bundle.js/bundle.css. Instance Page Studio: sub-editors (Main, Sub-pages, Components, Actions, Preview). KSPageSDK preview. Theme head for iframe HTML.

#### Themes — `Themes.md`
**Routes:** `/themes`, `/themes/studio`, `/theme/:id`, `/themes/stats`, `/themes/schedules` | **Gate:** `MANAGE_THEMES`; public read `/api/themes` open

Global themes, scope bindings, Theme Studio, marketplace, revisions+rollback. Public read for logged-out visitors. Create/install from URL/validate. Edit/delete/download. Revisions/rollback (migration 067). Assignments (scope→theme). Admin list with owners. Sub-caps: `CREATE_GLOBAL_THEMES`/`EDIT_THEMES`/`ASSIGN_THEMES`/`USE_GLOBAL_THEMES`. Theme Studio: accent, background, button, card, typography, sidebar. Active theme baked into YAML-page iframes as CSS vars.

#### System — `System.md`
**Route:** `/system` | **Gate:** `ACCESS_ADMIN_PANEL`

System snapshot (single fetch for all tiles). Update windows. Panel self-update: update-info/check/apply/reinstall/reinstall-script/reinstall-background/stop/auto-update toggle. Charts for host CPU/RAM/disk/network. Panel version/commit/build date.

#### Security — `Security.md`
**Route:** `/security` | **Gate:** `ACCESS_ADMIN_PANEL`

Per-request telemetry (RPS, top IPs, blocked, errors, bandwidth, login attempts). Attack-status toggle. DDoS emergency: reset/stop, generate/download `ddos.sh`, run in background. Sessions list+revoke single/all (revocation via `TrackedSessionValid`). Auth tab: lockout status/unlock, recovery codes generate/consume. Config GET/PUT.

#### Activity — `Activity.md`
**Route:** `/activity` | **Gate:** `ACCESS_ADMIN_PANEL`

Activity feed (admin-only). Retention config for activity logs and monitoring data.

#### Notifications — `Notifications.md`
**Routes:** `/notifications`, `/notifications/stats`, `/notifications/schedules`, `/notifications/broadcast`, `/notification/:id` | **Gate:** `MANAGE_NOTIFICATIONS`

Inbox, unread count, stats. Realtime bell: WS push (`/api/notifications/stream`) replaces 20s poll; fallback to polling. Delivery prefs: realtime|digest|off + email opt-out. Broadcast/single-user create. Read-all, clear, mark read, delete. Owner-vs-staff visibility.

#### Tickets — `Tickets.md`
**Routes:** `/tickets`, `/tickets/new`, `/tickets/:id/edit`, `/tickets/:id`, `/tickets/:id/chat`, `/tickets/stats`, `/tickets/schedules` | **Gate:** `MANAGE_TICKETS`

List (owner sees own, staff sees all). Create. SLA config. Assign dropdown (staff-only). Stats. Form for new/edit. Detail: comments+attachments (25 MiB, MIME allowlist, SHA256 dedupe, inline download, owner-vs-staff gate, uploader-or-staff delete). Chat page. Stats/schedules.

#### Settings — `Settings.md`
**Routes:** `/settings`, `/settings/frontend-packages`, `/pages/:slug` | **Gate:** `VIEW_SETTINGS`/`SETTINGS_EDIT` (settings); `MANAGE_FRONTEND_PACKAGES` (frontend packages); auth-only for panel pages (visibility per-page server-side)

Panel settings (name, branding) + logo/favicon upload/delete. Authority: SMTP, OAuth, OTP/SMS, TOTP, registration policy (same gates). TOTP app secret regen (edit-gated, returns secret once). Frontend packages: install from URL/upload, activate/deactivate/remove. Panel pages: custom pages (About, Docs...), visibility per-page server-side (enabled + role allow-list).

#### Database — `Database.md`
**Routes:** `/database`, `/database/hosts` | **Gate:** `ACCESS_ADMIN_PANEL`

Read-only SQLite inspector. Engine switch: list backends, switch engine (running pool keeps until restart). Scheduled integrity verification: daily cron, run now — `PRAGMA quick_check` (SQLite) + connection probe + table-count sanity; failures → `activity_logs` + notify admins. Backups: VACUUM INTO (SQLite) / `pg_dump` / `mysqldump` with gzip/zstd; upload multipart/remote URL (SSRF-hardened); restore (destructive, needs restart); schedules; S3 push/pull (SigV4, secret never logged). Database hosts: managed DB servers with encrypted credentials, allocations, test, capabilities.

---

### 1.3 Panel Backend

**Router** (`internal/api/server.go`): `go-chi/chi`. Middleware chain: Recoverer → RequestID → Logger → StripSlashes → CORS (AllowOriginFunc echoes origin) → SecurityHeaders (CSP/HSTS/nosniff/DENY, no ResponseWriter wrap) → SecurityMiddleware (async INSERT per request) → Sanitize (strip NUL/controls) → RequestValidation (reject `../`, `<script`, unknown Content-Type) → XSSProtection → DynamicMaxBodySize (live security state) → CSRF (skips safe methods, WS, static, Bearer, public exempt) → route.

**Route groups:** Public (health, csrf-token, auth/*, OAuth, panel-name, themes, logo, favicon, authority branding, user profile/avatar/banner, nodes/heartbeat, stacks/heartbeat/announce/token/*, edge/tunnel, edge/config) + Protected (session via `AuthMiddleware`: `/api/me`, users, roles, permissions, settings, panel-pages, authority, AI, themes writes, frontend-packages, api-keys, database-hosts, nodes, templates, mods, applications, stacks, instance-pages, instance-page-modules, tickets, stacks UI, instances + per-instance sub-resources, activity, notifications, system, security).

**Permission model** (`internal/permissions/`): Umbrella keys per area (`MANAGE_USERS`, `MANAGE_NODES`, `MANAGE_INSTANCES`, `MANAGE_TEMPLATES`, `MANAGE_API_KEYS`, `MANAGE_MODS`, `MANAGE_APPLICATIONS`, `MANAGE_STACKS`, `MANAGE_INSTANCE_PAGES`, `MANAGE_TICKETS`, `MANAGE_NOTIFICATIONS`, `MANAGE_THEMES`, `MANAGE_FRONTEND_PACKAGES`, `ACCESS_ADMIN_PANEL`, `MANAGE_PANEL_UPDATE`, …). Granular per-action keys (`USERS_*`, `NODES_*`, `INSTANCES_*`, …) narrow routes. `requireUmbrellaOrAction` / `requirePermission` / `requireAnyPermission`.

**Instance-scoped access** (`handlers/instance_permissions.go`): Dot keys named after panel pages (`terminal.*`, `details.*`, `users.*`, `files.*`, `sftp.*`, `ports.*`, `env.*`, `databases.*`, `automation.*`, `manage.*`, `activity.*`). Resolution in `handlers/instance_native_access.go` (`resolveInstanceAccess`: owner / `INSTANCES_ALL` / linked subuser; legacy Unrestricted only for fleet-wide Instances-area key holders).

**Handlers** (`internal/api/handlers/`): One file per domain (auth, instances, nodes, templates, mods, applications, instance-pages, security, system, files, terminal, …).

**Mod Engine** (`internal/modengine/`): Goja VM runtime, eventbus, hostops, pkgstore, runtime_noop, sandbox, schedules, settings, slots, sqlguard, status, storage, ui_bundle. Mods install INACTIVE, activate after admin approves every capability.

**Config** (`internal/config/`): DB config (sqlite default, postgres/mysql), engine selection (CLI → env → SQLite default), `kspanel.env` persistence (mode `0600`), `BuildDSNFromURL` for `--url host:port`.

---

### 1.4 Panel Frontend

**Router** (`src/app/router.tsx`): Public auth routes (`/auth/login|register|verify-email`). Protected routes in `<Layout />` with `<RequireAuth>` + `<RequirePermission>` per page. Lazy page chunks via `React.lazy`; single `<Suspense>` around `<Outlet/>`. `/instances/:id/*` → `InstanceDynamicPage` (custom pages from instance's deploy-time `spec.pages`; index = slug `.`). Native terminal at `/instances/:id/terminal` (`InstanceTerminal.tsx`). Catch-all: anonymous → login; authenticated → `/instances`.

**Features** (`src/features/`): One folder per domain: `pages/` + `components/` + `api/` + `types/` (+ `hooks/`).

**Shared** (`src/shared/`): `components/ui/` (Card, Modal, Field, Loading, MetricsChart, CustomPageView, RequireAuth, RequirePermission, RichMenu…), `components/layout/` (Layout, Sidebar, Header, InstanceNavContext, ThemeSync, Background), `components/forms/` + `components/brand/`, `api/` (base + admin client), `lib/` (`customPageSdk.ts` — KSPageSDK injected into every instance page + React-page transpiler), `hooks/`, `stores/` (auth, prefs, settings), `types/` + `utils/` (instance-page resolution).

**KSPageSDK** (`src/shared/lib/customPageSdk.ts`): `window.KSPageSDK` — `runAction`, `fetchPanel`, `shell/readFile/writeFile/listFiles`, `navigate`, `toast/confirm/modal`, `chart`, `markdown`, `storage`, `kv`, `connectWS`.

**Theme** (`src/theme/`): Defaults + Studio controls. Active theme baked into YAML-page iframes as CSS vars. Tailwind + `--ks-*` CSS variables.

---

### 1.5 Panel API Reference

**Conventions:** JSON content-type. Auth: HttpOnly `session_id` cookie + `X-CSRF-Token` on mutating browser requests. Edge/public routes use token-in-body (heartbeat, tunnel, config, stacks announce). Errors: `{ ok:false, error: "…" }`. Permission gates: umbrella implies all verbs; granular narrow.

**Key endpoints:**
- Public: `/health`, `/api/csrf-token`, `/api/auth/*`, `/api/settings/panel-name`, `/api/themes`, `/api/settings/panel-logo|favicon`, `/api/authority/branding`, `/api/users/{id}/profile|avatar|banner`, `/api/nodes/heartbeat`, `/api/stacks/heartbeat|announce|token/*`, `/api/edge/tunnel|config`.
- Protected: `/api/me*`, `/api/users*`, `/api/roles*`, `/api/permissions`, `/api/roles/providers`, `/api/settings*`, `/api/panel-pages*`, `/api/authority*`, `/api/ai*`, `/api/themes*` (writes), `/api/frontend-packages*`, `/api/api-keys*`, `/api/database-hosts*`, `/api/nodes*`, `/api/templates*`, `/api/mods*`, `/api/applications*`, `/api/stacks*`, `/api/instance-pages*`, `/api/instance-page-modules*`, `/api/tickets*`, `/api/stacks/v1/*`, `/api/instances*` (per-instance access resolved server-side), `/api/system*`, `/api/security*`, `/api/database*`, `/api/notifications*`.
- Instance-scoped: lifecycle (start/stop/kill/restart/reinstall/suspend), actions invoke/stop/stdin, terminal/workflow/startup WS, files/read/url, secrets, users, databases (+ backups), automation (+ runs), processes/metrics/history/live/ports, snapshots/schedules, backups, audit, SFTP.

---

### 1.6 Panel Database

**Config:** Engine selection: CLI `--type/--dsn` → env `KSPANEL_DB_TYPE`/`KSPANEL_DB_DSN` → SQLite default. `KSPANEL_DB` legacy shortcut. Aliases: `postgresql`/`pg`→`postgres`, `mariadb`→`mysql`. `kspanel.env` (mode `0600`) persists engine+DSN.

**Engines:** SQLite (file path), Postgres (`postgres://user:pass@host:port/db?sslmode=disable&connect_timeout=10`), MySQL (`user:pass@tcp(host:port)/db?parseTime=true&loc=UTC&timeout=10s`). `BuildDSNFromURL` for `--url host:port`.

**Migrations:** Three engines (`mysql/`, `postgres/`, `sqlite/`) must stay in sync. Never edit shipped migration; add new in all three. Notable: 067 (theme history), 062 (WSS channels), 075 (React pages), 078 (page KV), 088 (instance users/databases), 090/091 (permission keys), 092 (DB hosts/provisioning/backups).

**Models** (`internal/models/`): Shared structs (activity, api_key, authority, frontend_package, instance, instance_advanced, mod, moddeps, modmanifest_validate, modver, models, node, notification, security, stack, theme, ticket).

**Repositories** (`internal/repository/`): One per domain; handlers never write SQL. ~83 files (activity, api_key, application, application_installation, application_schedule, application_secret, authority, automation, backup, database_host, database_provisioning, database_verify, db, device_registration, frontend_package, instance_advanced, instance_database_backup, instance_database_provisioning, instance_database, instance_page, instance_port, instance, instance_user, metrics_history, mod, mod_settings, node_config_token, node, notification, notify_mail, page_kv, panel_page, panel_update_auto, password_history, permission, pg_compat, recovery_code, role_auth, role_quota, role, secret, security, settings, sftp, smtp_sender, stack, template, theme, ticket, ticket_attachment, ticket_sla, update_window, user_auth, user, verification, wss_channel).

**Database page (admin):** `GET /api/database` (inspector), `GET /api/database/engines`, `POST /api/database/engine` (switch). Scheduled integrity verification. Backups: VACUUM INTO / pg_dump / mysqldump with gzip/zstd; upload multipart/remote; restore (needs restart); schedules; S3 push/pull (SigV4).

---

### 1.7 Panel Security

**Auth:** Session cookie `session_id` (HttpOnly). `internal/auth/` — session_manager, session_policy, cookie, mfa, password_history, password_policy, account_lockout. Login/logout/switch-login. Registration/verify-email. OAuth providers/start/callback. MFA TOTP app (`POST /api/authority/app/regenerate-secret` edit-gated, returns secret once). Recovery codes generate/consume/status. Password policy+history. Lockout (`GET /api/security/authentication/lockout`, `POST …/unlock`).

**CSRF:** `CSRFMiddleware` skips safe methods, WS, static, Bearer, public exempt. Browser POSTs without `X-CSRF-Token` → 403. SPA fetches from `GET /api/csrf-token`.

**Security headers:** CSP/HSTS/nosniff/DENY + friends. Mounted before SecurityMiddleware so 429/403/503 carry headers. No ResponseWriter wrap → WS hijacks work.

**Security middleware:** Async INSERT per request → Security admin page (RPS, top IPs, blocked, errors, bandwidth, login attempts). Endpoints: `/api/security`, `/api/security/attack`, `/api/security/config`, `/api/security/ddos/reset|stop`, `/api/security/ddos/script|background`, `/api/security/sessions*`, `/api/security/status`, `/api/security/authentication/lockout|unlock|recovery-codes*`.

**Rate limiting / body size:** `DynamicMaxBodySize()` from live security state (Firewall tab). Chunked backup PUTs get 1 GiB lift. `RequestValidationMiddleware` rejects `../`, `<script`, unknown Content-Type (415); bypasses WS + static; allowlists octet-stream.

**Input hygiene:** `SanitizeMiddleware` strips NUL/controls from query params. Page actions allow-listed; archive bomb caps (10k entries, 4 GiB); ZipSlip guards; 1 MB body limit; 4 MiB per-stream output cap; heredoc marker randomization.

**Secrets:** Provider keys never reach browser (AI proxy; masked config read). `kspanel.env` mode `0600`. DB host credentials encrypted. App/mod/stack secrets write-only (GET masks to `is_set`). SFTP credentials masked on GET.

---

### 1.8 Panel Performance

**Frontend:** Route-based code splitting (lazy chunks per authed page). Auth pages static for first paint. Layout `<Suspense>` around `<Outlet/>`. Active theme baked into YAML-page iframes as CSS vars (`window.__KSPANEL_BOOTSTRAP__.theme`).

**Backend:** Single Go HTTP server. Middleware chain per request (see above). Security telemetry async INSERT. DB access only through repositories. One repo per domain. SQLite default; Postgres/MySQL via DSN. Engine switchable at runtime (persisted to `kspanel.env`); running pool keeps until launch restart. Mod engine boots Goja VM per active mod at router construction; per-mod failure logged, never aborts panel. Instance live state cached (`instance_live_state`); panel stores driver metric blobs verbatim. Body size cap from live security state.

**Database:** SQLite default (`./kspanel.db`). Postgres/MySQL via DSN. `kspanel.env` mode `0600`. Scheduled integrity verification: daily cron, `PRAGMA quick_check` (SQLite) + connection probe + table-count sanity. Backups: VACUUM INTO / native dumps with gzip/zstd.

**Tuning knobs:** Panel port (default 5050). DB engine/DSN. Edge heartbeat interval (60s). Edge token/panel URL/skip-verify/TLS. Request size limit (Firewall tab). Auto-update (re-check every 25s when on).

---

## PART 2 — EDGE

### 2.1 Edge Overview

**Binary:** `release/ksedge` (built by `rebuild.sh`, includes Rust FFI). Entry: `cmd/ksedge/main.go` → `internal/cli`. Config: `config.toml` (Pterodactyl-style) from panel at node-create. Liveness: `GET /health`. Default heartbeat: 60s. Drivers: docker, lxd, kvm, multipass, host. Linux/amd64 for Rust FFI.

### 2.2 Edge Domains

#### Drivers — `Drivers.md`
Shell-out to real local CLIs. `Registry = map[string]Driver` built in `init()`: `newDocker()`, `newLXD()`, `newKVM()`, `newMultipass()`, `newHost()`. Missing CLIs surface at call time (`binMissing`), not startup. Host driver needs only `/bin/sh`.

**Driver interface:** `Name()`, `Deploy/Start/Stop/Kill/Status/Destroy`, `Exec` (pty + stdio pipes), `Attach` (main-process stdio), `Runner` (metrics/processes/ports/info JSON blobs), `UpdatePorts`, `Snapshot`.

**Per-driver:** Docker (`docker` CLI, port reconcile recreates container), LXD (`lxc`/`lxd`), KVM (`virsh` + `virt-install`, guest agent for file ops), Multipass (`multipass`), Host (`/bin/sh` only, no isolation).

**Config:** `config.toml` (panel URL, token, heartbeat interval, TLS). Rust FFI (`ksedge-ffi`) for hot paths (`parseTarListTotal`).

#### Lifecycle — `Lifecycle.md`
`POST` handler, token auth (constant-time compare). Actions: deploy/start/stop/kill/status/destroy. 5-min timeout per call. Returns `200 + {ok, external_id, status, error}`. Single origin (panel).

#### Exec & Attach — `ExecAttach.md`
**Exec:** One-shot command inside container/host. Shared env/file-staging builder (`execstage.Script`). **Attach:** Main-process stdio (PTY + WinSize). PTY when `tty=true`. Drivers without attach (kvm, lxd, multipass, host) → error, fail-closed. `ExecSession`: stdin/stdout/stderr, Resize, Wait, Close. Host exec runs on edge host filesystem.

#### Files & SFTP — `Files.md`
Read/write/list/stat/search, tar.gz download, disk usage, atomic staged writes, host-path fast path, SFTP. Atomic writes, upload concurrent (capacity 3), upload-from-URL (SSRF-hardened). Archive/extract cancellable async (archive bomb caps: 10k entries, 4 GiB, ZipSlip guards). Policy per-action allow-list + blocked formats/names. Root lock confines navigation. Read-only mode forces editor tabs read-only. Job polling with backoff.

#### Page Actions — `PageActions.md`
Allow-listed: `shell`, `read_file`, `write_file`, `list_files`, `docker`, `kvm`, `lxd`, `stat`, `chmod`, `archive`, `extract`. 1 MB body, 30s default/30min max timeout, 4 MiB per-stream cap, `ctx.Done()` select, env validation, randomized heredoc marker, chmod `[0-7]{3,4}` ≤ `0o777`, archive caps, ZipSlip guards, path ≤4096. Docker needs `-i` for stdin. KVM uses guest agent. No-attach drivers → error.

#### Snapshot, Install, Inspect, Ports — `SnapshotInstallInspect.md`
**Snapshot:** Driver `Snapshot(ctx, name, action, snapName, snapType, location)` → `(ref, size, error)`. **Install:** Template deploy engine (`template.spec → instance.config`), substitute env, live streaming. **Inspect/Ports:** `Driver.Runner` → raw JSON blobs (cached in `instance_live_state`); `Driver.UpdatePorts` reconciles bindings (docker recreates container).

#### Telemetry & Heartbeat — `TelemetryHeartbeat.md`
**Telemetry:** Stdlib-only (`/proc/*`). Snapshot: ram_used/total, cpu_percent (delta, first call `0,ok=true`), disk_used/total (`statvfs`), uptime_secs (`/proc/uptime`, fallback process-uptime `ok=false`), drivers (probed via `exec.LookPath`; KVM needs virsh+virt-install; host=true), `hw_*_ok` flags (true only when real numbers produced). **Heartbeat:** `Sender` POSTs to `/api/nodes/heartbeat` (token-in-body). Tuned `http.Transport`: 10s dial/TLS/header, 10s hard Timeout, 120s idle, 2-slot keep-alive. Fires immediately on startup; interval 60s; errors logged+swallowed; next tick retries. **Panel ingest:** Stores snapshot for node cards. Quality flags distinguish idle from broken.

#### Tunnel, Health, Update, Version, Apps, CLI — `TunnelHealthUpdate.md`
**Tunnel:** WSS reverse tunnel (edge dials panel, panel multiplexes RPCs back). One-time config bootstrap via WSS config token. **Health:** `/health` liveness. **Update/Version:** Self-update + version stamp (ldflags). **Apps:** Stack appsvc (Phase-0). **CLI:** Edge commands (`config`, etc.).

#### Security — `Security.md`
Token auth constant-time compare. Single origin (panel). Heartbeat token-in-body. WSS config token + tunnel token-auth. No secrets logged. Drivers shell out to CLIs; host driver = no isolation (trusted hosts only). Missing CLIs at call time. Page-action sandbox: allow-listed, 1MB body, 30s/30min timeout, 4MiB stream cap, `ctx.Done()` select, env validation, randomized heredoc, chmod pinned, archive caps, ZipSlip guards, path≤4096. Docker needs `-i`. KVM guest agent. No-attach drivers → error. `/health` for probes. Edge initiates outbound; panel never dials edge directly.

#### Performance — `Performance.md`
Stdlib-only telemetry (no gopsutil). Rust FFI for hot paths. CPU delta (baseline `0,ok=true`). Disk `statvfs`. RAM `/proc/meminfo`. Uptime `/proc/uptime`. Drivers via `exec.LookPath`. Graceful degradation + `hw_*_ok` flags. Heartbeat tuned transport (10s dial/TLS/header, 10s hard Timeout, 120s idle, 2-slot pool). Fires immediately; 60s interval; errors swallowed. Page-action limits table. `cpuMu` only for delta. Cancellable async archive jobs. Tuning: heartbeat interval, config.toml, 5min driver timeout.

---

## PART 3 — ARCHITECTURE

See `architecture.md` for full diagram and request flows.

---

## PART 4 — FEATURES

See `features.md` for complete inventory.

---

## PART 5 — PERFORMANCE

See `performance.md` for combined panel+edge tuning.

---

## PART 6 — FUTURES

See `futures.md` for roadmap: Applications deep-dive, Stacks Phase-2, Mod Engine v2, Instance Page modules, Frontend packages, AI expansion, Notifications realtime, DB engine switching, S3 backups, DB hosts manager, Rust FFI hot paths, additional hypervisors, cancellable async archive, host-path fast path, WSS tunnel, embed libraries, Stats dashboard.

---

## PART 7 — VERSIONING

Shared semver in `VERSION`, auto-bumped by `rebuild.sh` (patch unless `VERSION=` set). Stamped into `release/version.json` + `kspanel`/`ksedge` ldflags (`Version`, `Commit`, `BuildDate`).

---

*Generated from all docs/ panel and edge domain files.*