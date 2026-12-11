-- 100_fk_indexes.sql: cover foreign-key columns that hot paths scan.
-- MySQL does not index the referencing side of a FOREIGN KEY automatically;
-- see the Postgres file for rationale. The migration runner's hasIndex guard
-- makes CREATE INDEX idempotent on replay.

CREATE INDEX users_role_idx ON users(role_id);
CREATE INDEX role_permissions_permission_idx ON role_permissions(permission_id);
CREATE INDEX sessions_user_idx ON sessions(user_id);
