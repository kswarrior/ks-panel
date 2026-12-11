# Features

Full feature inventory for KS Panel and KS Edge, grouped by domain.

## Panel — Instance management

- One-click deploy/start/stop/kill/restart/reinstall/suspend/unsuspend.
- Instance identity editor (rename) and config spec editor.
- Live status reconciliation: panel detects externally-deleted containers and
  flips the DB row to the real state.
- Per-instance access control: owner / `INSTANCES_ALL` / linked subuser /
  legacy global instance manager; instance-scoped page.action keys gate every
  `/api/instances/{id}/...` route.
- Native instance pages: Terminal (xterm.js, full ANSI), Files (syntax
  highlighting), Ports, Env/secrets vault, Automation, Users, Databases,
  SFTP, Activity.
- Custom instance pages authored as YAML (`instance_pages/pages/*.yaml`), linked
  into `template.spec.pages[]`, snapshotted into `instance.config`, rendered via
  `CustomPageView` + `KSPageSDK`, actions executed on edge via allow-list.
- Instance-page server KV store (per-page, per-instance).
- File manager: read/write/list/stat/search, monolithic tar.gz download,
  upload-from-URL (SSRF-hardened), atomic staged writes.
- Port allocation editor (host ↔ container bindings), SFTP enable/rotate/disable.
- Secrets/env vault with reveal/delete audited in per-instance timeline.
- Automation jobs + runs with cron schedules, import/from-URL, pause/resume,
  cancel.
- Snapshots (driver-managed) + snapshot schedules + retention.
- File-level tar backups with chunked upload (Content-Range resume) + Range
  download, S3 push/pull, schedules, prune.
- Processes list + kill; metrics + history; live instance state.
- Instance audit timeline.

## Panel — Templates, Applications, Mods, Stacks

- **Templates**: JSON deploy specs interpreted by edge drivers
  (docker/lxd/kvm/multipass/host). Template catalog with stats, detail, forms.
- **Applications**: admin-curated bot/service templates (Discord, WhatsApp,
  Telegram, Slack, custom) installed under user accounts. Install INACTIVE,
  activate after admin approves every requested capability. Grants, schedules,
  secrets, env, runs, installations.
- **Mods**: admin-uploaded add-on packages (`.kspm`) extending the panel.
  Install INACTIVE, capability approval before activation (database r/w,
  terminal, container/VM control, …). Slots registry, asset streaming,
  typed settings, history, rollback, logs.
- **Stacks**: isolated full-stack apps (dashboards, tools, trackers). Catalog
  lifecycle, grants, activate/deactivate, install/reinstall, workdir file
  manager, UI/page/SDK serving, remote pairing + async op console.

## Panel — Nodes

- Node list/detail/form/stats/schedules.
- Node pairing, token rotate, setup-local / purge-local.
- Probe (`/health`) and ping (lightweight, no DB write, no audit) for live ms
  badge.
- Named WSS channels per node (name/task/transport/fallback).
- Edge self-update: update-info, update-check, update-apply, reinstall,
  reinstall-background.
- Node instance-files browser (jailed to edge `instances_dir`).
- Fleet rolling update: order nodes (canary first), per-node check→apply→poll
  until healthy/timeout, stop on first failure.
- Fleet update windows (cron schedules + maintenance-window guard).

## Panel — Users, Roles, Permissions, API keys

- Role-based permissions with granular per-action keys + umbrella keys.
- User CRUD, suspend/unsuspend, profile, avatar/banner.
- Role CRUD + schedules.
- API keys (self-serve `/api/me/api-keys` + admin cross-user management).
- MFA (TOTP authenticator app), recovery codes, lockout, password policy/
  history, unlock.
- OAuth providers (Sign in with …), SMTP, registration toggles, OTP/SMS
  channels, registration requirement policy.

## Panel — Settings, Themes, Branding

- Panel settings (name, logo, favicon, branding), panel pages (About, Docs…).
- Theme system: global themes, scope bindings, theme studio (accent, background,
  button, card, typography, sidebar…), revisions + rollback, assignments,
  marketplace install/validate.
- Frontend packages: install from URL/upload, activate/deactivate/remove.
- Authority page: SMTP, OAuth, OTP/SMS, TOTP, registration policy.

## Panel — Security, Activity, Notifications, Tickets, AI

- Security page: per-request telemetry (RPS, top IPs, blocked, errors,
  bandwidth, login attempts), attack-status toggle, DDoS reset/stop/emergency
  port-switch script, config, sessions list/revoke, lockout status/unlock,
  recovery codes generate/consume.
- Activity feed (ACCESS_ADMIN_PANEL gated), retention config.
- Notifications: inbox, unread count, stats, realtime WSS bell + poll fallback,
  delivery prefs (realtime/digest/off), broadcast, read-all, clear.
- Tickets: support system, owner-vs-staff visibility, assign, comments,
  attachments (25 MiB, MIME allowlist, SHA256 dedupe), SLA config, chat page.
- AI assistant: provider-key proxy (key never reaches browser), masked config
  read, chat/stream/threads, rate-limited per user, ticket deny/usage.

## Panel — System, Database, Updates

- System snapshot (single fetch for all System tiles), update windows.
- Panel self-update: update-info, update-check, update-apply, reinstall,
  reinstall-script, reinstall-background, stop, auto-update toggle.
- Database inspector (SQLite-flavoured), engine switch (sqlite/postgres/mysql),
  engines list, verify (PRAGMA quick_check + connection probe), scheduled
  integrity verification.
- Database backups: VACUUM INTO / pg_dump / mysqldump, gzip/zstd, upload
  (multipart or remote URL), restore, schedules, S3 remote.
- Database hosts manager: external managed DB servers with encrypted admin
  credentials, allocations, capabilities, test.

## Edge — Workload drivers

- Docker, LXD, KVM (virsh + virt-install), Multipass, Host (`/bin/sh`).
- Each driver: deploy/start/stop/kill/status/destroy/exec/attach/runner/
  update-ports/snapshot.
- Host driver runs a shell service directly on the edge host filesystem (no
  isolation).

## Edge — Exec, files, pageaction

- One-shot exec inside container or on host filesystem, shared env/file staging.
- Terminal attach (PTY + WinSize resize).
- Files: read/write/list/stat/search, tar.gz download, disk usage, atomic
  staged writes, archive/extract (sync + cancellable async jobs), host-path
  fast path, SFTP.
- Page actions: shell, read_file, write_file, list_files, docker, kvm, lxd,
  stat, chmod, archive, extract. Allow-list checked; 1 MB body limit; 30 s
  default / 30 min max timeout; 4 MiB per-stream output cap; archive bomb caps
  (10k entries, 4 GiB unpacked); ZipSlip guards; heredoc marker randomization.

## Edge — Telemetry, heartbeat, tunnel

- Telemetry collectors read `/proc/*` (stdlib-only, no gopsutil): RAM, CPU
  percent, disk, uptime, driver availability, with `hw_*_ok` quality flags so
  the panel can distinguish "idle" from "broken".
- Heartbeat pushes snapshot to panel on a cadence (default 60 s), immediate on
  startup, tuned HTTP client (10 s dial/TLS/header timeouts, 2-slot keep-alive
  pool).
- Reverse WSS tunnel: edge dials panel, panel multiplexes RPCs back without
  dialing the edge directly; one-time config bootstrap via WSS config token.
