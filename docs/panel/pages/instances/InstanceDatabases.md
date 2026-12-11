# InstanceDatabases

**Route:** `/instances/:id/databases`  
**Source:** `panel/frontend/src/features/instances/pages/InstanceDatabases.tsx`  
**Gate:** `InstPermDatabaseRead|Create|Update|Delete|ViewPassword|RotatePassword|Export|Backup|Test`  
**API:** `GET/POST/PUT/DELETE /api/instances/{id}/databases/…`, reveal/rotate/test/export/backup, backups sub-resource

## Purpose
Native instance databases: external connection records + panel-provisioned databases on managed hosts, sealed credentials, backups.

## Features
- Table of databases: name, engine, allocation (managed host / external), endpoint, username, password (vaulted `••••`, audited reveal).
- Create database modal: name (regex `^[a-z][a-z0-9_]{0,31}$`), engine (mysql/mariadb/postgres/mongodb/redis), mode (External record-only / Panel-provisioned managed), host/port/username, optional password (8–128 chars or generate).
- One-time password reveal after create (copy now — list only shows via audited reveal).
- Reveal / rotate / test connection / retry provisioning (managed) / edit credentials (external).
- Delete: remove allocation only, or also drop remote database+login (confirm by typing name).
- Export modal: JSON / .env / Connection URI formats; include password (requires `view_password`); copy/download.
- Backups sub-modal: create/cancel/restore/download/delete; supported for MySQL/MariaDB/PostgreSQL only; requires `mysqldump`/`mariadb-dump`/`pg_dump` on panel host; auto-poll every 4s while a backup/restore is running.
- Max 25 database records per instance; external allocations store connection metadata only, panel never dials them.
- State badges: ACTIVE/PENDING/PROVISIONING/ROTATING/DELETING/FAILED/DELETE_FAILED/RECOVERY_REQUIRED.
