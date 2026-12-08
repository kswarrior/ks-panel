-- 092_database_hosts_provisioning_backups.sql: managed database hosts,
-- automatic provisioning state and engine-specific backups.
--
-- See sqlite/092 for the full rationale. instance_databases.id is SERIAL
-- (int4) here, so sidecar FKs stay INTEGER.

CREATE TABLE IF NOT EXISTS database_hosts (
    id                  SERIAL PRIMARY KEY,
    name                VARCHAR(64)  NOT NULL,
    engine              VARCHAR(32)  NOT NULL,
    host                VARCHAR(255) NOT NULL,
    port                INTEGER      NOT NULL DEFAULT 0,
    public_host         VARCHAR(255) NOT NULL DEFAULT '',
    public_port         INTEGER      NOT NULL DEFAULT 0,
    admin_username      VARCHAR(128) NOT NULL DEFAULT '',
    admin_password_blob BYTEA        NOT NULL,
    tls                 INTEGER      NOT NULL DEFAULT 0,
    options             VARCHAR(1024) NOT NULL DEFAULT '',
    enabled             INTEGER      NOT NULL DEFAULT 1,
    maintenance         INTEGER      NOT NULL DEFAULT 0,
    priority            INTEGER      NOT NULL DEFAULT 0,
    max_databases       INTEGER      NOT NULL DEFAULT 0,
    allowed_prefixes    VARCHAR(512) NOT NULL DEFAULT '',
    allowed_instances   VARCHAR(1024) NOT NULL DEFAULT '',
    version             VARCHAR(128) NOT NULL DEFAULT '',
    health              VARCHAR(16)  NOT NULL DEFAULT 'unknown',
    last_health_at      TIMESTAMP    NULL,
    last_error          VARCHAR(512) NOT NULL DEFAULT '',
    created_at          TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (name)
);

CREATE TABLE IF NOT EXISTS instance_database_provisioning (
    id                  SERIAL PRIMARY KEY,
    database_id         INTEGER NOT NULL REFERENCES instance_databases(id) ON DELETE CASCADE,
    host_id             INTEGER NOT NULL REFERENCES database_hosts(id),
    remote_name         VARCHAR(128) NOT NULL,
    remote_username     VARCHAR(128) NOT NULL,
    state               VARCHAR(24)  NOT NULL DEFAULT 'PENDING',
    provisioned         INTEGER      NOT NULL DEFAULT 0,
    last_error          VARCHAR(512) NOT NULL DEFAULT '',
    engine_version      VARCHAR(128) NOT NULL DEFAULT '',
    last_rotated_at     TIMESTAMP    NULL,
    operation_started_at TIMESTAMP   NULL,
    retry_count         INTEGER      NOT NULL DEFAULT 0,
    created_at          TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (database_id),
    UNIQUE (host_id, remote_name)
);

CREATE INDEX IF NOT EXISTS idx_db_provisioning_host ON instance_database_provisioning(host_id);
CREATE INDEX IF NOT EXISTS idx_db_provisioning_state ON instance_database_provisioning(state);

CREATE TABLE IF NOT EXISTS instance_database_backups (
    id          SERIAL PRIMARY KEY,
    database_id INTEGER NOT NULL REFERENCES instance_databases(id) ON DELETE CASCADE,
    engine      VARCHAR(32)  NOT NULL DEFAULT '',
    status      VARCHAR(16)  NOT NULL DEFAULT 'PENDING',
    filename    VARCHAR(255) NOT NULL DEFAULT '',
    size_bytes  BIGINT       NOT NULL DEFAULT 0,
    error       VARCHAR(512) NOT NULL DEFAULT '',
    restore_status VARCHAR(16) NOT NULL DEFAULT '',
    restore_error  VARCHAR(512) NOT NULL DEFAULT '',
    created_by  BIGINT       NOT NULL DEFAULT 0,
    created_at  TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_db_backups_database ON instance_database_backups(database_id);
