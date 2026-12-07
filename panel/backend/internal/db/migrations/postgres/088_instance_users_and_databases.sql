-- 088_instance_users_and_databases.sql: native instance Users + Databases pages.
--
-- See sqlite/088 for the full rationale. Types mirror the existing
-- instances/users PKs (SERIAL) and the 055 instance-ports FK style.

CREATE TABLE IF NOT EXISTS instance_users (
    id          SERIAL PRIMARY KEY,
    instance_id INTEGER NOT NULL REFERENCES instances(id) ON DELETE CASCADE,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permissions TEXT    NOT NULL,
    created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (instance_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_instance_users_instance ON instance_users(instance_id);
CREATE INDEX IF NOT EXISTS idx_instance_users_user ON instance_users(user_id);

CREATE TABLE IF NOT EXISTS instance_databases (
    id            SERIAL PRIMARY KEY,
    instance_id   INTEGER NOT NULL REFERENCES instances(id) ON DELETE CASCADE,
    name          VARCHAR(64)  NOT NULL,
    engine        VARCHAR(32)  NOT NULL DEFAULT 'mysql',
    host          VARCHAR(255) NOT NULL DEFAULT '',
    port          INTEGER      NOT NULL DEFAULT 3306,
    username      VARCHAR(128) NOT NULL DEFAULT '',
    password_blob BYTEA        NOT NULL,
    created_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (instance_id, name)
);

CREATE INDEX IF NOT EXISTS idx_instance_databases_instance ON instance_databases(instance_id);
