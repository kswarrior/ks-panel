# Instances — all pages

**Domain folder:** `instances/`  
**Routes:** `/instances`, `/instances/new`, `/instances/new/advanced`, `/instance/:id/edit`, `/instances/stats`, `/instances/schedules`, `/instances/:id/*`  
**Gate:** `VIEW_INSTANCES` (list) / `MANAGE_INSTANCES` (deploy/edit/stats) / instance-scoped dot keys for sub-pages

---

## Instances (list) — `/instances`

**Source:** `panel/frontend/src/features/instances/pages/Instances.tsx`  
**API:** `GET /api/instances`, `GET /api/instances/cached-resources`, `GET /api/me/instances`

**Features:**
- List instances — gated by any of `VIEW_INSTANCES`, `MANAGE_INSTANCES`, `INSTANCES_VIEW`, `INSTANCES_OWN`, `INSTANCES_ALL`.
- Bulk cached live-state resources for the InstanceCard.
- Self-serve linked instances (`GET /api/me/instances`).
- Deploy action (navigates to `/instances/new`) requires `MANAGE_INSTANCES`.
- Permission-aware: instance-scoped dot keys (`terminal.*`, `files.*`, `ports.*`, `env.*`, `databases.*`, `automation.*`, `users.*`, `sftp.*`, `manage.*`, `activity.*`, `details.*`) gate what each row renders.

---

## InstanceForm (deploy) — `/instances/new`

**Source:** `panel/frontend/src/features/instances/pages/InstanceForm.tsx` (via `DeployFormShell`)  
**API:** `POST /api/instances` (deploy), template reads

**Features:**
- Choose a template from the catalog.
- Configure deploy-time spec: runtime, env, actions, healthcheck, labels, pages (TemplateForm sections).
- Select the target edge node.
- Instance page selection: link pages from the Instance Pages library into `template.spec.pages[]`; snapshot into `instance.config` at deploy.
- Advanced options sub-route (`/instances/new/advanced`).
- Submit → `POST /api/instances` (deploy) which calls the edge lifecycle deploy RPC.
- Gated by `MANAGE_INSTANCES` (`ActionCreate`).

---

## AdvanceOptionPage — `/instances/new/advanced`

**Source:** `panel/frontend/src/features/instances/pages/AdvanceOptionPage.tsx`  
**API:** Template/instance spec reads

**Features:**
- Startup terminal configuration (`advanced.startup_terminal_id`).
- Control page toggles (details/monitoring/manage/activity visibility + default tab).
- Files root / root lock / files policy for the built-in Files page.
- Resource limits and driver-specific options.
- Feeds into the deploy spec submitted to `POST /api/instances`.

---

## InstanceEditAdvanced — `/instance/:id/edit`

**Source:** `panel/frontend/src/features/instances/pages/InstanceEditAdvanced.tsx`  
**API:** `PUT /api/instances/{id}` (update spec)

**Features:**
- Edit instance identity (rename) → requires `InstPermManageRename`.
- Update spec → requires `InstPermManageUpdate`.
- Recreate workload on edge when create-time-only fields change.
- Gated by `MANAGE_INSTANCES` + instance-scoped permission keys.

---

## InstanceStats — `/instances/stats`

**Source:** `panel/frontend/src/features/instances/pages/InstanceStats.tsx`  
**API:** `GET /api/instances` (aggregated)

**Features:**
- Aggregate instance stats (count by status, by kind, by node).
- Gated by `MANAGE_INSTANCES`.

---

## InstanceSchedules — `/instances/schedules`

**Source:** `panel/frontend/src/features/instances/pages/InstanceSchedules.tsx`  
**API:** Instance schedule endpoints

**Features:**
- List/create/edit/delete instance schedules (backups, automation, restarts).
- Gated by `MANAGE_INSTANCES`.

---

## InstanceDetail (shell + dynamic resolver) — `/instances/:id/*`

**Source:** `panel/frontend/src/features/instances/pages/InstanceDetail.tsx`  
**API:** `GET /api/instances/{id}`, `GET /api/instances/{id}/access`

**Features:**
- `InstancePanel` shell: syncs the instance's own config snapshot into the global sidebar nav context; renders `<Outlet />` for the active sub-page.
- Mod Engine v2 slot injection (`instance.detail.tabs`) above the page content.
- `InstanceDynamicPage` resolves the URL slug against the instance's deploy-time `spec` and renders `CustomPageView`.
- Native built-ins (not custom `spec.pages`): Terminal, Files, Ports, Users, Databases, Automation, SFTP — each gated by its instance permission key and control-page flag.
- Control pages (details/monitoring/manage/activity) render sections of the former Overview as real pages.
- Custom slug allowed only when the instance's config lists it in `pages`; empty-by-default means no pages.
- Home uses slug `.` and renders at the index route when its page row was imported.
- SFTP card rendered before the whitelist check (masked dial params; Enable/Rotate/Disable gated behind `INSTANCES_EDIT`|`MANAGE_INSTANCES`).
- Custom-page view permission (migration 094): SPA-side mirror of backend row stripping for direct URL access.
- Instance context for the custom-page SDK: id, name, kind, status, template, node, owner, config, external_id, install state, display_name, icon, color.

---

## InstanceOverview (control pages) — `/instances/:id/{details|monitoring|manage|activity}`

**Source:** `panel/frontend/src/features/instances/pages/InstanceOverview.tsx`  
**API:** `GET /api/instances/{id}` (instance row), live metrics hook

**Features:**
- **Details tab:** one tile per fact + Controls card (uptime + Start/Stop/Restart/Kill). External ID tile click-to-copy.
- **Monitoring tab:** live CPU/RAM/disk graphs (System-page style), AreaChart/DonutChart/Sparkline, network RX/TX charts, thresholds (`cpuWarn`, `memWarn`, `diskWarn`, `diskDanger`).
- **Manage tab:** rename + reinstall + destroy.
- **Activity tab:** audit trail (`InstanceActivityTab`).
- Section selector (`OverviewSectionSelect`) in the top-right: compact select-style dropdown with search field and per-section hue + live markers.
- Identity card (name/status/type/node·template) intentionally lives in the floating Instance controls menu, not here.
- Power buttons state-aware: stopped/errored → Start only; running → Stop+Restart+Kill; transitional → none. Kill confirms first (forceful SIGKILL).
- Template allow-list for controls (`resolveInstanceControls`): `show_details_tab`, `show_monitoring_tab`, `show_manage_tab`, `show_activity_tab`, `default_tab`.
- Per-verb gates: `details.start`/`stop`/`restart`/`kill`, `manage.rename`, `manage.update`, `details.reinstall`.
- Destroy is fleet-wide (not exposed to instance sub-users).
- Live metrics via `useLiveMetrics` (15 min history, 240 samples), network rate derivation with 0.5s–2min sanity window.
- Uptime: live container uptime when metrics fresh, else DB `started_at` while running.
- External ID copy-to-clipboard (`allow_external_id_copy`).
- Node / template links clickable when the user holds `MANAGE_NODES`/`MANAGE_TEMPLATES` and the control allows it.
- `fromMore` redirect: when opened via the floating menu's More link, forwards to the template's configured `more_page` (default overview).

---

## InstanceTerminal — `/instances/:id/terminal`

**Source:** `panel/frontend/src/features/instances/pages/InstanceTerminal.tsx`  
**API:** WS terminal bridge `GET /api/instances/{id}/terminal` → ksedge `/api/edge/exec`

**Features:**
- xterm.js terminal with 20,000-line scrollback, cursor blink, block cursor, WebLinks addon.
- Multi-tab shells (new tab Ctrl+Shift+T, close Ctrl+Shift+W, next/prev tab Ctrl+Shift+Tab).
- WebSocket bridge to `GET /api/instances/{id}/terminal` → ksedge `/api/edge/exec` (panel authenticates session cookie, proxies frames).
- Reconnect with exponential backoff (500ms → 8s cap).
- Font size 9–28, maximize/restore (Ctrl+Shift+Enter).
- Find in terminal (Ctrl+Shift+F) with next/prev match.
- Copy selection (Ctrl+Shift+C), paste (Ctrl+Shift+V), select all (Ctrl+Shift+A), clear scrollback (Ctrl+Shift+K).
- Download output to `.txt`.
- Special keys: Esc, Tab, Ctrl+C (interrupt), Ctrl+D (EOF), Ctrl+Z (suspend), Ctrl+L (clear), arrows, Home/End, PgUp/PgDn.
- Quick keys row at the bottom.
- Context menu: copy selection/all, paste, select all, find, clear, download, new shell, close shell, reset, reconnect, maximize.
- Linux-style prompt init (`stty -echo`, `PS1='\w\$ '`, `stty echo`).
- `escTab` toggle: Esc sends Tab.
- Per-pane status: connecting/connected/reconnecting/closed/error with status dots.

---

## InstanceFiles — `/instances/:id/files`

**Source:** `panel/frontend/src/features/instances/pages/InstanceFiles.tsx`  
**API:** `GET/POST/DELETE /api/instances/{id}/files`, `GET /api/instances/{id}/files/read`, `POST /api/instances/{id}/files/url`

**Features:**
- Directory listing with breadcrumbs, sort (name/size/mod_time), show-hidden toggle, limit (200).
- File kinds with glyphs: folder, image, code, text, archive, binary.
- Open text/code files in a lazy-loaded `FileCodeEditor` (Monaco-based) with syntax highlighting via `languageForFile`; multiple editor tabs; unsaved-change warnings; save with "file changed on disk" detection (mtime check) and overwrite confirm.
- Read file size cap (`MAX_EDITOR_BYTES`); larger files download instead.
- Image preview modal; copy file contents to clipboard.
- Create new file/folder (policy-gated: `allowWrite`/`allowMkdir`).
- Rename, copy-to, chmod (octal `[0-7]{3,4}` ≤ `0o777`), delete (single + bulk).
- Upload: drag/drop, folder upload, file input, multi-file concurrent (capacity 3), upload-from-URL (SSRF-hardened), progress + speed, retry/cancel/remove/cancel-all.
- Download single file or folder (tar.gz); bulk download selected.
- Archive current folder or selection (.zip/.tar.gz) — cancellable async job with archive bomb caps; extract archive — ZipSlip-guarded.
- Search files (debounced 320ms), truncation flag.
- Disk usage per directory.
- Clipboard copy/cut + paste between directories (move/cut is `renamePath`).
- Root lock / root policy: navigation confined to `filesRoot` when locked; per-action allow-list + blocked formats/names (`FilesPagePolicy`).
- Read-only mode disables write verbs and forces editor tabs read-only.
- Job polling (`getFileJob`) with exponential backoff.

---

## InstancePorts — `/instances/:id/ports`

**Source:** `panel/frontend/src/features/instances/pages/InstancePorts.tsx`  
**API:** `GET /api/instances/{id}/ports`, `PUT /api/instances/{id}/ports`

**Features:**
- Two view modes: "Host → container mappings" and "Listening sockets".
- Mappings table: host port, container port, protocol (tcp/udp), IP (optional), remove button (edit-gated).
- Add port modal with validation: ports 1–65535, valid IPv4/IPv6 IP, duplicate host+IP+protocol rejection.
- Live sockets table: proto, local address, remote address, state (from edge inspect).
- Supported/not-supported hints: non-docker instances report live sockets but only docker mappings are reconciled.
- `canManage = instanceAllows(access, 'ports.update')`; `canEdit = canManage && supported`.
- Optimistic add then `PUT /api/instances/{id}/ports`.

---

## InstanceAutomation — `/instances/:id/automation`

**Source:** `panel/frontend/src/features/instances/pages/InstanceAutomation.tsx`  
**API:** `GET/POST/PUT/DELETE /api/instances/{id}/automation/…`, runs, trigger/pause/resume/cancel, download, import file/URL

**Features:**
- Three tabs: Tasks, Upcoming, Run history.
- Job cards: name, summary (steps / power / action / backup / command), status dot (enabled/paused/disabled), schedule, next/last run, secrets, timeout, retries, overlap policy.
- Run a job now (`runAutomationNow`), toast result with exit code.
- Pause/resume a job (`pauseAutomation`/`resumeAutomation`).
- Edit job → navigates to `/instances/:id/automation/edit?id=N`.
- Delete job (confirm).
- Download job YAML.
- Import job from file (`.yaml/.yml/.json`) or URL.
- Run history table: job, status badge, trigger, attempt, duration, started; filters by job/status/trigger/search.
- Run detail modal: per-task expandable details (stdout/stderr, exit code, attempts, duration), overall output/errors, cancel run (for active statuses).
- Auto-refresh runs every 5s while any run is active.
- `resolveAutomationControls(config)` gates `allowEdit`; permission + template control both required.

---

## InstanceAutomationEditor — `/instances/:id/automation/edit`

**Source:** `panel/frontend/src/features/instances/pages/InstanceAutomationEditor.tsx`  
**API:** `POST/PUT /api/instances/{id}/automation/{job_id}`

**Features:**
- Create new job or edit existing (`?id=N`).
- Job definition: name, kind (shell/power/action/backup), command, steps (name/kind/if/timeout/retries), cron schedule, timezone.
- Steps editor with conditional `if` (default `success`).
- Secret refs, timeout seconds, max retries, overlap policy.
- Save → `PUT /api/instances/{id}/automation/{job_id}`.
- Gated by `InstPermAutomationUpdate` and `allowEdit` from `resolveAutomationControls`.

---

## InstanceUsers — `/instances/:id/users`

**Source:** `panel/frontend/src/features/instances/pages/InstanceUsers.tsx`  
**API:** `GET/POST/PUT/DELETE /api/instances/{id}/users/{user_id}`

**Features:**
- Table of linked users: username, email, permissions badges, added date; owner row marked "Full access".
- Add user modal: username/email of an existing panel account + permission checkboxes grouped by catalog group (`DEFAULT_INSTANCE_USER_PERMISSIONS` pre-selected).
- Edit user modal: adjust permissions.
- Remove user (confirm): user loses the permissions recorded for this instance.
- Permission catalog groups: terminal, details, files, sftp, ports, env, databases, automation, manage, activity.
- `can_manage` flag controls add/edit/remove buttons.
- Owner always has full access; linked users keep the permission set recorded here for instance-scoped actions.

---

## InstanceDatabases — `/instances/:id/databases`

**Source:** `panel/frontend/src/features/instances/pages/InstanceDatabases.tsx`  
**API:** `GET/POST/PUT/DELETE /api/instances/{id}/databases/…`, reveal/rotate/test/export/backup, backups sub-resource

**Features:**
- Table of databases: name, engine, allocation (managed host / external), endpoint, username, password (vaulted `••••`, audited reveal).
- Create database modal: name (regex `^[a-z][a-z0-9_]{0,31}$`), engine (mysql/mariadb/postgres/mongodb/redis), mode (External record-only / Panel-provisioned managed), host/port/username, optional password (8–128 chars or generate).
- One-time password reveal after create (copy now — list only shows via audited reveal).
- Reveal / rotate / test connection / retry provisioning (managed) / edit credentials (external).
- Delete: remove allocation only, or also drop remote database+login (confirm by typing name).
- Export modal: JSON / .env / Connection URI formats; include password (requires `view_password`); copy/download.
- Backups sub-modal: create/cancel/restore/download/delete; supported for MySQL/MariaDB/PostgreSQL only; requires `mysqldump`/`mariadb-dump`/`pg_dump` on panel host; auto-poll every 4s while a backup/restore is running.
- Max 25 database records per instance; external allocations store connection metadata only, panel never dials them.
- State badges: ACTIVE/PENDING/PROVISIONING/ROTATING/DELETING/FAILED/DELETE_FAILED/RECOVERY_REQUIRED.

---

## InstanceAdvancedOptionsFullScreen — (advanced options panel)

**Source:** `panel/frontend/src/features/instances/pages/InstanceAdvancedOptionsFullScreen.tsx`  
**API:** Template/instance spec reads

**Features:**
- Control page toggles (details/monitoring/manage/activity) + default tab.
- Startup terminal (`advanced.startup_terminal_id`).
- Files root / root lock / files policy.
- Resource limits and driver-specific deploy options.
- Feeds into `template.spec` / `instance.config`.
