# Panel database

The panel owns a single relational database. SQLite is the default; Postgres
and MySQL are supported via `KSPANEL_DB_TYPE` / `KSPANEL_DB_DSN`.

## Configuration (`internal/config/config.go`)

Engine selection order (highest priority wins):
1. `--type` / `--dsn` CLI flags (seed/launch) via `SetDatabaseType`.
2. `KSPANEL_DB_TYPE` / `KSPANEL_DB_DSN` env vars.
3. SQLite default.

`KSPANEL_DB` (legacy shortcut) still maps to the DSN when only it is set.
Engine aliases canonicalised: `postgresql`/`pg` → `postgres`; `mariadb` →
`mysql`.

`kspanel.env` persists the engine + DSN choice (written mode `0600` — carries
the DB password inside the persisted DSN). Lives next to `kspanel.db`.

## Engines

| Engine | DSN form | Notes |
|--------|----------|-------|
| sqlite | file path (`./kspanel.db` or `KSPANEL_DB`) | default; no external server |
| postgres | `postgres://user:pass@host:port/db?sslmode=disable&connect_timeout=10` | libpq URL form |
| mysql | `user:pass@tcp(host:port)/db?parseTime=true&loc=UTC&timeout=10s` | go-sql-driver form |

`BuildDSNFromURL` turns `--url host:port` (+ `--user`/`--password`/`--database`)
into the engine-native DSN.

## Migrations (`internal/db/migrations/`)

Three engines must stay in sync: `mysql/`, `postgres/`, `sqlite/`.
Rule: never edit a shipped migration; add a new one in all three engines.

Notable migrations referenced in code:
- `067` theme version history.
- `062` named WSS channels per node.
- `075` instance page React pages.
- `078` per-page server KV store.
- `088` instance users and databases.
- `090` instance permission key rename.
- `091` instance permission page names.
- `092` database hosts provisioning + backups.

## Models (`internal/models/`)

Shared DB structs used by handlers + repository:
`activity.go`, `api_key.go`, `authority.go`, `frontend_package.go`,
`instance.go`, `instance_advanced.go`, `mod.go`, `moddeps.go`, `modmanifest_validate.go`,
`modver.go`, `models.go`, `node.go`, `notification.go`, `security.go`,
`stack.go`, `theme.go`, `ticket.go`.

## Repositories (`internal/repository/`)

One repo per domain; handlers never write SQL directly. ~83 repo files:
`activity_repo.go`, `api_key_repo.go`, `application_repo.go`,
`application_installation_repo.go`, `application_schedule_repo.go`,
`application_secret_repo.go`, `authority_repo.go`, `automation_repo.go`,
`backup_repo.go`, `database_host_repo.go`, `database_provisioning_repo.go`,
`database_verify_repo.go`, `db.go` (DB provider + `SetLogoURLBuilder`),
`device_registration_repo.go`, `frontend_package_repo.go`,
`instance_advanced_repo.go`, `instance_database_backup_repo.go`,
`instance_database_provisioning_repo.go`, `instance_database_repo.go`,
`instance_page_repo.go`, `instance_port_repo.go`, `instance_repo.go`,
`instance_user_repo.go`, `metrics_history_repo.go`, `mod_repo.go`,
`mod_settings_repo.go`, `node_config_token_repo_test.go` / `node_repo.go`,
`notification_repo.go`, `notify_mail.go`, `page_kv_repo.go`,
`panel_page_repo.go`, `panel_update_auto_repo.go`, `password_history_repo.go`,
`permission_repo.go`, `pg_compat.go`, `recovery_code_repo.go`,
`role_auth_repo.go`, `role_quota_repo.go`, `role_repo.go`, `secret_repo.go`,
`security_repo.go`, `settings_repo.go`, `sftp_repo.go`, `smtp_sender.go`,
`stack_repo.go`, `template_repo.go`, `theme_repo.go`, `ticket_repo.go`,
`ticket_attachment_repo.go`, `ticket_sla_repo.go`, `update_window_repo.go`,
`user_auth_repo.go`, `user_repo.go`, `verification_repo.go`,
`wss_channel_repo.go`.

## Database page (admin)

`GET /api/database` (read-only inspector), `GET /api/database/engines`,
`POST /api/database/engine` (switch engine; running pool keeps until launch
restart). Scheduled integrity verification:
`GET|PUT /api/database/verify/config` + `GET|POST /api/database/verify`
(`PRAGMA quick_check` on SQLite + connection probe + table-count sanity on all
engines; failures write `activity_logs` + notify admins).

Database backups (`ACCESS_ADMIN_PANEL`): VACUUM INTO (SQLite) / native
`pg_dump` / `mysqldump` with gzip/zstd; upload multipart or remote URL
(SSRF-hardened); restore (destructive, needs panel restart); schedules;
S3 remote push/pull (SigV4, secret never logged).
