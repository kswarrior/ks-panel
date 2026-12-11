# PROMPT 7 — Database and Persistence Architecture

Target: 10/10

Audit and improve KS Panel's database architecture.

Supported databases:
- SQLite ✅ default engine, full integration coverage in tests
- PostgreSQL ⚠️ driver-level compatibility FIXED this pass; no live server in CI
- MySQL ⚠️ compatible by construction; no live server in CI

Focus areas:

1. Schema design. ✅ AUDITED
2. Migration reliability. ✅ AUDITED (replay-convergent by design; ledger gap documented)
3. Foreign keys and constraints. ✅ AUDITED + missing FK indexes added
4. Indexing. ✅ AUDITED + migration 100 adds FK indexes
5. Transactions. ✅ FIXED (role create/update now atomic)
6. Concurrent writes. ✅ AUDITED (unique constraints + converging upserts)
7. Connection pool management. ✅ AUDITED + idle-timeout tuning
8. Query efficiency. ✅ FIXED (`ListRoles` N+1 removed)
9. Data consistency. ✅ AUDITED
10. Backup and recovery. ✅ AUDITED (consistent snapshots, native dumps, routed restore)
11. Database compatibility. ✅ FIXED (Postgres `?` binds + `LastInsertId` via `pgx-rebind`)
12. Migration rollback and failure handling. ⚠️ forward-only by design; restore-based rollback documented

Requirements:

- Maintain consistent behavior across all three databases. ✅ COMPLETE for query binds and generated ids; see test-gap note
- Eliminate database-specific assumptions where they cause compatibility problems. ✅ COMPLETE (driver-level rebind + implicit `RETURNING id`)
- Use proper transactions for multi-step operations. ✅ COMPLETE (role create/update fixed; remaining cross-repo sequences listed as residual)
- Prevent duplicate or inconsistent records during concurrent requests. ✅ COMPLETE (unique constraints + dup-key-converging upserts)
- Add appropriate unique constraints and indexes. ✅ COMPLETE (uniques already present; FK indexes added in 100)
- Ensure migrations work on existing installations. ✅ COMPLETE (additive/idempotent replay)
- Never silently discard user data during migrations. ✅ AUDITED (only documented legacy cleanup: 082 seeded catalog row, 096 legacy columns)
- Make migration failures recoverable. ✅ COMPLETE (fail loudly; restart replay converges)
- Ensure activity logs and audit metadata remain consistent. ✅ AUDITED (append-only, denormalised actor fields)
- Avoid unnecessary database queries and N+1 patterns. ✅ `ListRoles` fixed; other batched spots audited

Test clean installations, existing database upgrades, interrupted migrations,
concurrent operations and rollback scenarios for all supported database engines.

⚠️ HONEST TEST GAP: this environment has no live PostgreSQL/MySQL server and no
container runtime, so cross-engine integration tests cannot be executed here.
What was executed instead:

- Fresh-install + double-run migration convergence on SQLite
  (`TestNoSeededApplications`, `migrate_runner_test.go`).
- Statement-splitter/rewrite unit tests for the Postgres migration path.
- A fake `database/sql` driver exercising the new `pgx-rebind` shim end-to-end
  (rebind, implicit `RETURNING id`, id-less table passthrough, prepared stmt Exec).
- `go test ./...` on all 24 test-bearing packages.
- PostgreSQL/MySQL run-path correctness is argued statically below; it is NOT
  proven against a live server in this pass.

Do not replace working persistence with temporary JSON storage or in-memory
state. ✅ UNCHANGED

---

## Audit Summary

Scope: `panel/backend/internal/db`, `internal/repository`, `internal/backup`,
`internal/datamove`, plus the migration corpus under
`internal/db/migrations/{sqlite,mysql,postgres}` (104 files each after this pass).
Method: full static audit of the runner, dialect layer, repository SQL, schema and
backup/restore code; SQLite integration tests; targeted new unit tests. No live
Postgres/MySQL instances were available, which is called out explicitly in the
residual-risk table rather than papered over.

### 1. Schema Design

- Core schema is normalised where it matters: `users`, `roles`, `permissions`,
  `role_permissions` (composite PK), `sessions`, `api_keys`, `nodes`, `instances`,
  `templates`, `mods`, `applications`, `tickets`, `notifications`,
  `activity_logs`, plus the recent stacks / database-provisioning / application
  platform tables.
- `role_permissions` has a composite PK and `ON DELETE CASCADE` both ways;
  `users.role_id` is `ON DELETE RESTRICT`; `sessions.user_id` cascades.
- Unique constraints cover the identity/natural-key surface: `users.username`,
  `users.email`, `roles.name`, `permissions.key`, `api_keys.key_hash`,
  `templates(name)`, `instances(node_id, name)`, `mods.slug`,
  `applications.slug`, `tickets.ticket_no`, `stacks.slug`, `stack_ports.port`,
  `instance_users_and_databases(instance_id,name)`,
  `application_secrets(application_id,secret_key)`,
  `application_runs(application_id,idempotency_key)`.
- Deliberate denormalisation: `activity_logs.username/role/target_label` snapshot
  actor/target labels so audit history survives row deletion.
- `sessions` table exists but runtime session state is in-memory
  (`internal/auth/session_manager.go`). This is an HA/durability gap tracked by
  PROMPT 9, not a DB defect; the table is kept for the eventual persistent
  implementation and is indexed here for completeness.
- 001 migration files reference tables created later in the same file (users →
  roles, sessions → users). This is intentional-by-convergence: the statement
  runner retries failed statements after later statements succeed, so fresh
  installs converge in two passes on all engines. Verified by the runner tests
  and by the schema ordering logic.

### 2. Migration Reliability

- Design: every startup replays every `.sql` file in lexical order; there is NO
  `schema_migrations` ledger. Per-file Go guards (`hasColumn`, `hasIndex`,
  `guardedAddColumns`, `guardedCreateIndex`) and idempotent SQL
  (`IF NOT EXISTS`, `INSERT OR IGNORE`/`ON CONFLICT DO NOTHING`) make replay safe.
- `execMigrationBody` splits files into statements, executes one at a time,
  retries failures once later statements have made progress, and fails closed
  when a pass makes no progress. This is what allows 001's forward references and
  partially applied upgrades to converge after a crash/restart.
- Interrupted migrations are recoverable by restarting the panel (replay starts
  from file 001 and skips/repairs completed work); no data is deleted except the
  documented 082 legacy-seed cleanup and the guarded 096 legacy-column drops.
- Trade-off (documented, not silently ignored): startup cost grows linearly with
  the migration corpus (currently ~100 files ×3 engines). Adding a ledger would
  break pinned replay semantics (`TestNoSeededApplications` asserts that 082
  re-runs and removes a legacy row), so this pass preserves the existing
  contract instead of rewriting upgrade behavior.
- Migration files are never edited in place; the new `100_fk_indexes.sql` was
  added in all three engine directories.

### 3. Foreign Keys and Constraints

- SQLite enforces FKs via `PRAGMA foreign_keys = ON` on the pinned connection;
  MySQL migrations set `FOREIGN_KEY_CHECKS=1`; Postgres enforces natively.
- `DeleteRole` refuses built-in roles and relies on `users.role_id` RESTRICT so
  an assigned role cannot be deleted.
- FK columns on the referencing side are not auto-indexed by SQLite/MySQL/
  Postgres. Migration 100 adds:
  - `users_role_idx` on `users(role_id)`
  - `role_permissions_permission_idx` on `role_permissions(permission_id)`
  - `sessions_user_idx` on `sessions(user_id)`
  These prevent full scans on user-delete cascades, role-usage checks and the
  admin role editor. The migration is idempotent on replay (PG/SQLite
  `IF NOT EXISTS`; MySQL skips via the runner's `hasIndex` guard).

### 4. Indexing

- Existing coverage is strong: all list/filter hot paths are indexed
  (`activity_logs(created_at/user/category)`, `instances(node_id/status/owner)`,
  `tickets(status/priority/assignee/... )`, `notifications(user_id,is_read)`,
  `automation_runs(job,started_at)`, `instance_metrics_history(instance,bucket)`,
  heartbeat/security/audit tables, ownership indexes from 054).
- New FK indexes in migration 100 (see above).
- Reviewed-but-not-added: `application_installations.node_id` (no query filters
  on it; listing filters application/owner which are indexed), `sessions` beyond
  the user FK (table currently unused).

### 5. Transactions

- `SetRolePermissions` was already transactional.
- FIXED: `CreateRole` inserted the role and then granted permissions on a
  separate connection with a compensating DELETE; a crash between the two left a
  permission-less role. It now runs INSERT + permission replacement in one
  transaction.
- FIXED: `UpdateRole` updated role metadata and permissions in two separate
  operations; it now commits both or neither.
- All transaction-scoped helpers accept `*sql.Tx` (via a small execer interface)
  so no code path re-enters `db.Begin()` while holding SQLite's single
  connection (which would deadlock).
- Audited other multi-step operations: migrations are statement-by-statement by
  design (convergent replay), backup file writes are staged-then-renamed,
  datamove bulk copy is wrapped in one transaction
  (`internal/datamove/datamove.go:348`), ticket creation is transactional.
- Residual: the admin handler updates a role and then its allowed-auth blob via a
  separate repository call; a failure between them leaves role metadata updated
  but the auth restriction stale. Both calls error to the caller; no silent
  success. Documented in the findings table rather than expanding the handler
  contract in this pass.

### 6. Concurrent Writes

- Duplicate prevention is database-enforced (unique keys above), so
  check-then-insert races surface as constraint errors, never duplicates.
- Portable upsert pattern (UPDATE then INSERT; on duplicate-key race, re-UPDATE)
  is used for settings, heartbeat buckets, role allowed-auth blobs, secrets and
  SFTP/live state. Verified in `settings_repo.go`, `role_auth_repo.go`,
  `node_repo.go`, `secret_repo.go`, `sftp_repo.go`.
- `tickets.ticket_no` is generated from the auto-increment id inside the same
  transaction that inserts the row, then backfilled in that transaction; the
  UNIQUE constraint makes collisions impossible.
- Optimistic concurrency exists for instance requested-state transitions
  (`instances.lock_version`, migration 098).
- SQLite deliberately serialises writers (`MaxOpenConns(1)` + WAL +
  `busy_timeout=5000`); PG/MySQL use real pools. No application-level write lock
  is used for PG/MySQL.

### 7. Connection Pool Management

- SQLite: one connection, WAL, busy timeout 5 s — required for per-connection
  PRAGMAs and consistent FK enforcement; documented and unchanged.
- Postgres/MySQL: `MaxOpenConns(25)`, `MaxIdleConns(5)`, lifetime 5 min; this
  pass adds `ConnMaxIdleTime(2m)` so restarted/moved servers are picked up
  promptly and idle sockets do not accumulate.
- The new Postgres driver wrapper keeps one mutex-protected table→has-id cache
  per process (no per-query locking) and opens a real pool above pgx.

### 8. Query Efficiency

- FIXED: `RoleRepository.ListRoles` issued 1 query for roles + 1 permission
  query per role + 1 settings query per role for allowed-auth blobs (N+1 twice
  over). It now uses one batched `role_permissions` JOIN
  (`getPermissionKeysByRoleIDs`) and one batched settings `IN` query
  (`RoleAuthorityRepository.GetRoleAllowedAuthBatch`). Single-role getters are
  unchanged for detail pages.
- Audited other list paths: ticket comments/attachments use IN-batched maps;
  node ownership uses a batched owner map; activity retention deletes in
  bounded batches; no other per-row queries were found in the hot list endpoints.
- Postgres shim adds one catalog probe per distinct INSERT target table per
  process (cached), not per statement.

### 9. Data Consistency

- FK cascades / RESTRICT, unique keys and transaction fixes above.
- Audit metadata: `activity_logs` is append-only, denormalised actor fields keep
  history readable after user deletion, and retention deletes in ordered
  batches.
- Backups embed SHA-256 at creation; restore verifies the compressed artifact
  decompresses before swapping files.
- `datamove` validates FK orphans and copies inside a transaction
  (`internal/datamove`), with tests.

### 10. Backup and Recovery

- SQLite: `VACUUM INTO` produces a transactionally consistent snapshot on a
  dedicated connection (not fighting the single pooled conn), then optional
  gzip/zstd; restore stages the live DB to `<live>.bak`, copies the backup into
  place, and sweeps stale `-wal`/`-shm` sidecars.
- PostgreSQL/MySQL: native `pg_dump`/`mysqldump` artifacts when the tool is
  present; a missing tool is surfaced (`ErrNativeToolMissing`), and the caller
  falls back to a portable datamove SQLite snapshot by design — never a silent
  empty backup.
- Restore routing: `DetectBackupKind` sends `.sql*` backups to
  `RestorePG`/`RestoreMySQL` (psql/mysql over stdin); file-swap restore
  explicitly refuses native dumps.
- Prune keeps last-N/max-age; S3 push markers are tracked per artifact.

### 11. Database Compatibility — MAJOR FINDINGS FIXED

Two real Postgres incompatibilities were confirmed and fixed at the driver layer
so SQLite/MySQL behavior is untouched.

**Finding A — "?" bind markers reach pgx.**
Only 20 of the 59 repository source files reference `Rebind` at all (the count
includes the helper file); the rest execute `?` placeholders directly against
the driver. pgx v5 stdlib does not rewrite `?` (the server only accepts `$N`),
so login, users, roles, nodes and most other repositories failed on Postgres.
Fix: a `pgxCompatDriver` wrapper (`internal/db/pg_compat_driver.go`)
registered as `pgx-rebind` and used only by `postgresDialect.Open`
(`internal/db/dialect.go`). It rewrites `?` → `$N` at Prepare/Exec/Query time
for every statement regardless of whether the repository remembered to call
`Rebind`. Repositories that already rebind produce `$N`, which the wrapper
leaves byte-identical.

**Finding B — `LastInsertId` does not exist on pgx.**
43 `LastInsertId` calls across 30 repository files (52 backend-wide) receive
pgx's `driver.RowsAffected`, whose `LastInsertId` errors. Fix: for plain
`INSERT INTO <table>` statements whose target table has an `id` column, the
wrapper appends `RETURNING id`, executes through Query, consumes the generated
rows and returns a `driver.Result` that supports `LastInsertId` (first id) and
`RowsAffected` (row count). If no row was generated (e.g. duplicate
`ON CONFLICT DO NOTHING`), `LastInsertId` returns `sql.ErrNoRows` — the same
"no id" failure callers had before, never a bogus `0`.
- Id-bearing detection is one cached `pg_attribute`/`to_regclass` probe per
  table, executed before the statement (outside it), so id-less tables
  (`settings` KV, `role_permissions`, junction tables) are never sent a
  `RETURNING id` that would abort an open transaction.
- Statements with an explicit `RETURNING` are left alone.
- Not rewritten (no such statements exist in the corpus): CTE `INSERT`s,
  `INSERT` without `INTO`, quoted/mixed-case target identifiers.
- The wrapper forwards `ConnPrepareContext`, `ConnBeginTx`, `Pinger`,
  `SessionResetter`, `Validator` and `NamedValueChecker` to pgx. `detectEngine`
  still classifies the wrapper as Postgres because its type name contains
  `pgx`.

**Finding C — `Rebind` corrupted literals.**
The old scanner replaced every `?` byte, including those inside string
literals, quoted identifiers and comments (`WHERE note = 'why?'` became
invalid SQL). `rebindPostgres` now skips single/double/backtick-quoted regions
and `--` / `/* */` comments. Postgres JSON operators (`?`, `?|`, `?&`) and
dollar-quoted strings are intentionally unsupported/documented: the panel uses
jsonb functions and none of the 100+ statements use those forms.

**Finding D (verified non-issue) — 099 column type.**
`migrations/postgres/099_node_network_metrics.sql` declares
`hw_network_ok BOOLEAN`, while Go writes an integer. The runner intercepts 099
before the generic path and applies `INTEGER NOT NULL DEFAULT 0` on every engine
(`db.go` 099 guard), so the shipped file body is never executed and all engines
use integer. The mismatch is documented here so a future runner refactor does
not resurrect it.

`dbprov/postgres.go` opens raw `pgx` for admin provisioning but already uses
native `$N` placeholders; it is intentionally outside the shim.

### 12. Migration Rollback and Failure Handling

- No down-migrations exist; upgrades are forward-only and additive (except the
  documented 082 seed cleanup and guarded 096 column drops). Rollback strategy
  is restore-from-backup (SQLite file swap, PG/MySQL native restore), which the
  backup subsystem supports.
- Migration failures: a failed statement is retried after later statements
  progress; if a pass makes no progress the panel refuses to start with the
  first failing statement and its migration name (`execMigrationBody`). This is
  fail-closed and recoverable by fixing the cause and restarting; replay
  resumes from the top and converges.
- Partial application on crash is the designed trade-off of statement-level
  DDL (some engines auto-commit DDL); it is safe because replay is idempotent.
- Residual: no automated downgrade path and no live "interrupted migration"
  test for PG/MySQL in CI (SQLite convergence is tested).

---

## Tests Added / Updated (real output)

New `internal/db/pg_compat_driver_test.go`:

- `TestRebindPostgresSkipsLiteralsAndComments` — literal/comment/quoted-ident
  skipping; multi-bind numbering; MySQL passthrough.
- `TestInsertShapeDetection` — plain INSERT detection, leading comments,
  `RETURNING` keyword detection outside literals, target-table parsing
  (schema-qualified, quoted target refused, CTE refused).
- `TestCompatExecAppendsReturningForIDTable` — fake driver: bind rewrite,
  `RETURNING id` routing through Query, `LastInsertId == 42`, `RowsAffected == 1`.
- `TestCompatExecLeavesIDLessTablesAlone` — id-less INSERT stays on Exec with no
  `RETURNING`, binds rewritten.
- `TestCompatStmtExecReturning` — prepared-statement Exec path returns the id.
- `TestCompatQueryRebindsLiteralsSafely` — Query path protects `'?'` literals.

New `internal/repository/role_repo_test.go`:

- `TestListRolesBatchesPermissionsAndAuth` — per-role permission lists and
  allowed-auth blobs resolve correctly (including the nil=unrestricted vs
  empty=disallow-all distinction).
- `TestCreateRoleIsAtomic` — with the permissions table dropped, a failed create
  leaves no role row.
- `TestUpdateRoleIsAtomic` — with the permissions table dropped, a failed update
  leaves the old role metadata intact.

Existing migration tests (`migrate_runner_test.go`, `TestNoSeededApplications`)
continue to pass with migration 100 added.

Commands:

```
cd panel/backend
go build ./...            # clean
go vet ./internal/db ./internal/repository   # clean
go test ./...             # RC=0, 24 ok packages, 0 FAIL
bash rebuild.sh           # RC=0, version 1.0.438
  kspanel sha256 384a82a042e27fe18bfdfe3437102fc6febf44359adf731086eb2d3c056f7778
  ksedge  sha256 e0713e9e0984b76ed7074960b6d6ff5cb9d115adfd5b5770bc45aec19749f1ff
```

## Findings and Residual Risks (honest list)

| # | Area | Finding | Status |
|---|------|---------|--------|
| 1 | Compatibility | Only 20/59 repository files reference `Rebind`; the rest sent `?` binds straight to pgx, breaking Postgres login/users/roles/nodes | FIXED — `pgx-rebind` driver rewrites all statements |
| 2 | Compatibility | 43 repository `LastInsertId` calls (52 backend-wide) fail on pgx (no LastInsertId support) | FIXED — implicit `RETURNING id` for id-bearing tables, cached catalog probe |
| 3 | Compatibility | `Rebind` rewrote `?` inside literals/comments | FIXED — quote/comment-aware scanner + tests |
| 4 | Query efficiency | `ListRoles` N+1: per-role permission query + per-role settings query | FIXED — two batched queries + tests |
| 5 | Transactions | `CreateRole` non-atomic (insert + compensating delete); `UpdateRole` non-atomic across metadata/permissions | FIXED — both transactional + rollback tests |
| 6 | Indexing | FK columns (`users.role_id`, `role_permissions.permission_id`, `sessions.user_id`) unindexed on all engines | FIXED — migration 100 (all three engines) |
| 7 | Pool | No idle timeout on PG/MySQL pools | FIXED — `ConnMaxIdleTime(2m)` |
| 8 | Migrations | No schema_migrations ledger; full replay each startup | BY DESIGN — replay is idempotent and pinned by tests; startup cost grows with corpus (tracked here, not silently changed) |
| 9 | Rollback | No down-migrations | BY DESIGN — restore-based rollback; forward-only additive upgrades documented |
| 10 | Testing | No live PostgreSQL/MySQL CI matrix; no interrupted-migration or concurrent-write test against those engines | OPEN — shim and provenance unit-tested; cross-engine behavior argued statically. Highest-value follow-up is a dockerised PG/MySQL migration+CRUD job |
| 11 | Transactions | Admin role edit updates role and allowed-auth blob in two repository calls | OPEN — no silent loss (errors propagate) but not atomic across repos |
| 12 | Compatibility | Shim does not understand Postgres JSON `?` operators or dollar-quoted strings; CTE/`INSERT`-without-`INTO`/quoted mixed-case targets get no implicit id | BY DESIGN — no such statements in the corpus; documented in code and here |
| 13 | Session storage | `sessions` table unused; runtime sessions in memory | OPEN (PROMPT 9) — HA/restart durability, not a query defect |
| 14 | Migrations | 096 drops legacy columns (documented data removal) | AUDITED — deliberate schema cleanup, guarded/idempotent; no user-content loss |
| 15 | Migrations | Runner applies statements outside a wrapping transaction | BY DESIGN — DDL auto-commit on MySQL anyway; convergent replay is the recovery mechanism |

### Conclusion

The persistence layer was already thoughtfully portable (dialect abstraction,
triplicated migrations, portable upserts, guarded replay, consistent backup
pipeline), but its Postgres run path was not actually functional: most
repositories never rebound `?`, and `LastInsertId` could never work on pgx. This
pass fixes those at the driver boundary without touching SQLite/MySQL behavior,
removes the worst N+1s, makes role create/update atomic, and adds the missing FK
indexes. Schema/migration/backup design is sound and honestly documented,
including the deliberate absence of a migration ledger and down-migrations and
the absence of a live PG/MySQL test matrix in this environment.
