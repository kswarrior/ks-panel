# Instance Databases — Production Readiness Audit

Date: 2026-12-08
Scope: native instance Databases page (`/instances/:id/databases`), its API,
managed provisioning pipeline, administrator database-host manager and backup
pipeline.

## Verdict

The feature moved from a connection-record list to a two-mode database
manager: externally managed allocations (metadata only) and panel-provisioned
allocations with real MySQL/MariaDB, PostgreSQL, MongoDB and Redis adapters.
The implementation is production-oriented, but it has **not been exercised
against live database servers in this environment** and has no scheduled
backup or retention policy yet.

**Weighted score: 86 / 100 (B+).**

| Area | Weight | Score | Notes |
|---|---:|---:|---|
| Architecture and separation of concerns | 15 | 14 | Engine adapters isolated in `internal/dbprov`; lifecycle sidecar / repositories; handlers only orchestrate. |
| Credential security | 20 | 18 | AES-GCM vault for allocation and host admin passwords; no list/response leaks; audited reveal/export; passwords never in argv. External reveal still inherits legacy `databases.read` fallback for pre-upgrade roles. |
| Provisioning reliability | 15 | 14 | Transactional host reservation, deterministic remote names, idempotent engine DDL, operation state machine, retry and stale-operation recovery, health-priority host placement, ambiguous-rotation verification and delete-failure isolation. No distributed lock across multiple panel replicas beyond DB row state. |
| Authorization / multi-tenancy | 15 | 13 | Instance permission catalog extended with five granular keys; route + handler checks; host allow-lists and name prefixes. Legacy umbrella fallbacks retained for compatibility. |
| Multi-engine support | 10 | 9 | Four engines with real provisioning/rotation/drop/test paths. Redis isolation is prefix-scoped ACL, not per-logical-database. Mongo/Redis have no panel-managed logical backups. |
| Backups and recovery | 10 | 8 | MySQL/MariaDB + PostgreSQL logical dumps/restores with streaming, size cap, timeouts, cancellation, stale-job recovery, 0600 storage, safe filenames and async job tracking. Manual only; no schedule/retention/pre-restore snapshot. |
| UX and operability | 5 | 4 | Managed vs external flows, state badges, one-time passwords, host health, credential editor, export, backup/restore modals, admin host page. Real servers were not visually exercised. |
| Tests and documentation | 5 | 4 | Unit tests for password/name/address policy, URI escaping, command construction and no-password-in-argv; SQLite repository host, provisioning and backup-metadata lifecycle tests. Adapter network paths are compile-tested, not integration-tested. |
| Compatibility and migration safety | 5 | 2 | Additive migration 092 runs on SQLite/MySQL/PostgreSQL and re-runs safely; legacy external mode defaults unchanged. MySQL/Postgres SQL was reviewed but not executed here. |

Total: **86 / 100**.

## What changed

### Schema (migration 092, additive)

- `database_hosts` — administrator-configured engine endpoint, encrypted admin
  credential, TLS/options, enable/maintenance flags, priority, capacity,
  prefix and instance allow-lists, health/version metadata.
- `instance_database_provisioning` — 1:1 sidecar for managed allocations:
  host, remote database/login names, lifecycle state, provisioned flag,
  engine version, last error, last rotation, retry count, operation start.
- `instance_database_backups` — logical backup metadata: engine, status,
  filename, size, error, restore status/error, creator.

No shipped migration was edited. The runner's MySQL BIGINT-PK rewrite keeps
the sidecar foreign keys (INTEGER) compatible.

### Backend

- `internal/dbprov`: `Engine` interface plus MySQL/MariaDB, PostgreSQL,
  MongoDB (official driver), Redis (RESP2 client, ACL users) adapters;
  crypto-random password generation; policy validation; deterministic,
  length-safe remote names/usernames; engine-aware connection URIs; logical
  dump/restore command construction.
- `repository`: host CRUD/locking/capacity, transactional managed create,
  lifecycle transitions, stale-operation recovery, joined allocation read
  model, backup metadata.
- `api/handlers`:
  - Instance API: list/create (external or managed), reveal, rotate, test,
    export (json/env/uri, optional password with permission), credentials
    editor (external only), retry, delete (allocation only or confirmed
    remote drop).
  - Host API (`ACCESS_ADMIN_PANEL`): CRUD, connection test, allocations,
    engine capabilities.
  - Backup API: list/create/cancel/download/restore/delete with 512 MB cap,
    30-minute timeout, three concurrent jobs globally and two per database.
- Permissions: `databases.view_password`, `databases.rotate_password`,
  `databases.test_connection`, `databases.export`, `databases.backup`.

### Frontend

- Rewritten Databases page with managed/external create modes, host selector,
  lifecycle badges/errors, retry, credential editing, test, export, audited
  reveal, confirmed destructive delete and a backups/restore panel.
- New `/database/hosts` admin page for host CRUD, health testing and
  allocation visibility.
- Permission catalog mirror updated; Sidebar and router entries added.

## Security model

- The panel only dials targets stored by an administrator in `database_hosts`.
  Externally managed allocations are never contacted for test/rotate/drop,
  blocking SSRF from user-supplied targets.
- Host admin credentials and allocation passwords are sealed with the panel
  vault; no list endpoint returns ciphertext or plaintext.
- Reveal/rotate/export/delete/create/restore are individually permissioned and
  written to instance activity.
- Backup passwords use `MYSQL_PWD`/`PGPASSWORD` in the child environment, never
  argv. Command arguments use fixed flags plus validated names.
- Backup files are server-named, stored under
  `<DataDir>/databases/backups/<database_id>/` with 0600 permissions; download
  and deletion re-validate the basename against the directory.
- Remote deletion requires both `delete_database=true` and an exact
  `confirm_name`; external allocations can never drop the remote database.
- Rotation changes the remote credential first, then the vault; on local
  failure it attempts rollback, otherwise marks `RECOVERY_REQUIRED`. If the
  remote call reports an error, the panel verifies which credential actually
  works before returning: old credential -> restored, new credential -> saved
  and marked active, neither -> `RECOVERY_REQUIRED`.
- Delete failures move to `DELETE_FAILED`, keeping remote names for a retry
  without letting a provisioning retry recreate a database being deleted.

## Reliability model

- Host reservation is transactional; MySQL/Postgres lock the host row and
  re-check capacity. Duplicate remote names are constrained by
  `(host_id, remote_name)`.
- Provisioning/rotation/deletion use conditional state transitions, so a
  second concurrent operation receives 409 rather than racing.
- Provisioning, rotation and deletion run detached from the request context so
  a dropped client connection does not strand or half-apply an operation; stale
  `PROVISIONING` rows return to `FAILED`, stale `DELETING` rows to
  `DELETE_FAILED`, other stale in-flight rows to `RECOVERY_REQUIRED`.
- Host selection prefers healthy hosts, then priority; at-capacity or failed
  hosts are skipped during automatic placement.
- Interrupted backup/restore rows older than two hours are marked failed before
  new work, so a panel restart cannot permanently block a database.
- Adapters are idempotent where engines allow (`CREATE ... IF NOT EXISTS`,
  user create/alter, marker collection) so retry converges.

## Known limitations / follow-ups

1. **No live integration run** in this environment: MySQL/PostgreSQL/MongoDB/
   Redis servers were unavailable. Adapter network code is compile-verified and
   command construction is unit-tested; run a staging matrix before rollout.
2. **Backups are manual.** Add scheduling, retention/pruning and a pre-restore
   safety dump before calling this fully production-grade.
3. **MongoDB and Redis backups are reported unsupported** (Mongo has no dump
   tool in the panel image; Redis ACL users are prefix scoped). Native snapshot
   tooling is required for those engines.
4. **Redis logical isolation** is an ACL user scoped to `~<prefix>:*`, not a
   separate numbered database; this is documented rather than emulated.
5. **External-mode compatibility:** reveal/test/export fall back to legacy
   `databases.read`/`update` when a role predates the granular keys. Remove the
   fallback once existing `instance_users` rows have been migrated.
6. **Multi-replica panels** rely on DB row state only; no advisory lock/lease
   prevents two replicas from both attempting stale recovery simultaneously
   (conditional update makes only one win, but the remote operation may run
   twice against idempotent adapters).
7. **Export is a returned payload**, not a signed download URL; the SPA builds
   the file client-side. Password export requires password-view rights.

## Verification performed

- `go build ./...` and `go test ./...` in `panel/backend` — pass.
- Added unit tests: credential policy, address validation, bounded/stable
  remote identifiers, URI escaping, dump/restore commands (no password in
  argv), host repository lifecycle, managed lifecycle/capacity, managed
  immutability and backup metadata/restore/stale-job lifecycle.
- `npm run build`, `npm run typecheck`, `npm run lint` in `panel/frontend` —
  pass after dependency install.
- Migration 092 applied during SQLite-backed repository tests.
- `bash rebuild.sh` — passes, including frontend build, backend binaries and
  checksum/version stamping.
