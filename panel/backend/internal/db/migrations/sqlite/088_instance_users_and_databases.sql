-- 088_instance_users_and_databases.sql: native instance Users + Databases pages.
--
-- instance_users links existing panel accounts to an instance and stores the
-- per-instance permission keys granted to that account. The owner is implicit
-- (instances.owner_id) and never stored here. Permissions are a JSON array of
-- catalog keys validated by the handler.
--
-- instance_databases stores the connection record for a database allocated to
-- the instance. password_blob is AES-256-GCM ciphertext (nonce||ciphertext)
-- produced by the panel vault; it is never returned by list endpoints.

CREATE TABLE IF NOT EXISTS instance_users (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    instance_id INTEGER NOT NULL REFERENCES instances(id) ON DELETE CASCADE,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permissions TEXT    NOT NULL,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (instance_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_instance_users_instance ON instance_users(instance_id);
CREATE INDEX IF NOT EXISTS idx_instance_users_user ON instance_users(user_id);

CREATE TABLE IF NOT EXISTS instance_databases (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    instance_id   INTEGER NOT NULL REFERENCES instances(id) ON DELETE CASCADE,
    name          VARCHAR(64)  NOT NULL,
    engine        VARCHAR(32)  NOT NULL DEFAULT 'mysql',
    host          VARCHAR(255) NOT NULL DEFAULT '',
    port          INTEGER      NOT NULL DEFAULT 3306,
    username      VARCHAR(128) NOT NULL DEFAULT '',
    password_blob BLOB         NOT NULL,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (instance_id, name)
);

CREATE INDEX IF NOT EXISTS idx_instance_databases_instance ON instance_databases(instance_id);
