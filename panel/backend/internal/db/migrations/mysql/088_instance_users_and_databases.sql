-- 088_instance_users_and_databases.sql: native instance Users + Databases pages.
--
-- See sqlite/088 for the full rationale. MySQL has no CREATE INDEX IF NOT
-- EXISTS; the runtime migration runner owns the hasIndex guard and strips
-- nothing, so the index statements below are bare and safe to re-run.

CREATE TABLE IF NOT EXISTS instance_users (
    id          BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    instance_id BIGINT NOT NULL REFERENCES instances(id) ON DELETE CASCADE,
    user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permissions TEXT   NOT NULL,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY instance_users_link_uniq (instance_id, user_id)
);

CREATE INDEX idx_instance_users_instance ON instance_users(instance_id);
CREATE INDEX idx_instance_users_user ON instance_users(user_id);

CREATE TABLE IF NOT EXISTS instance_databases (
    id            BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    instance_id   BIGINT NOT NULL REFERENCES instances(id) ON DELETE CASCADE,
    name          VARCHAR(64)  NOT NULL,
    engine        VARCHAR(32)  NOT NULL DEFAULT 'mysql',
    host          VARCHAR(255) NOT NULL DEFAULT '',
    port          INTEGER      NOT NULL DEFAULT 3306,
    username      VARCHAR(128) NOT NULL DEFAULT '',
    password_blob BLOB         NOT NULL,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY instance_databases_name_uniq (instance_id, name)
);

CREATE INDEX idx_instance_databases_instance ON instance_databases(instance_id);
