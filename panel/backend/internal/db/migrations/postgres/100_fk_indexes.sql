-- 100_fk_indexes.sql: cover foreign-key columns that hot paths scan.
--
-- Postgres/MySQL do not index the referencing side of a FOREIGN KEY
-- automatically. Without these, deleting a role, permission or user scans
-- users / role_permissions / sessions end-to-end, and the admin role editor
-- (which resolves users by role) does a sequential scan. Index creation is
-- idempotent so the startup replay stays safe.

CREATE INDEX IF NOT EXISTS users_role_idx ON users(role_id);
CREATE INDEX IF NOT EXISTS role_permissions_permission_idx ON role_permissions(permission_id);
CREATE INDEX IF NOT EXISTS sessions_user_idx ON sessions(user_id);
