-- 092_database_hosts_provisioning_backups.sql: managed database hosts,
-- automatic provisioning state and engine-specific backups.
--
-- database_hosts holds administrator-configured target servers. The admin
-- password blob is AES-256-GCM ciphertext (nonce||ciphertext) produced by the
-- panel vault and is never returned by any list/detail endpoint.
--
-- instance_database_provisioning is a 1:1 sidecar for instance_databases
-- rows created by the panel. External (manually managed) allocations have no
-- sidecar row. The state column drives the provisioning lifecycle:
-- PENDING | PROVISIONING | ACTIVE | FAILED | ROTATING | DELETING |
-- RECOVERY_REQUIRED.
--
-- instance_database_backups tracks engine-specific logical backups stored
-- under <DataDir>/databases/backups; filename is always server-generated.

CREATE TABLE IF NOT EXISTS database_hosts (
    id                  INTEGER PRIMARY KEY AUTOINCREMENT,
    name                VARCHAR(64)  NOT NULL,
    engine              VARCHAR(32)  NOT NULL,
    host                VARCHAR(255) NOT NULL,
    port                INTEGER      NOT NULL DEFAULT 0,
    public_host         VARCHAR(255) NOT NULL DEFAULT '',
    public_port         INTEGER      NOT NULL DEFAULT 0,
    admin_username      VARCHAR(128) NOT NULL DEFAULT '',
    admin_password_blob BLOB         NOT NULL,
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
    last_health_at      DATETIME     NULL,
    last_error          VARCHAR(512) NOT NULL DEFAULT '',
    created_at          DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (name)
);

CREATE TABLE IF NOT EXISTS instance_database_provisioning (
    id                  INTEGER PRIMARY KEY AUTOINCREMENT,
    database_id         INTEGER NOT NULL REFERENCES instance_databases(id) ON DELETE CASCADE,
    host_id             INTEGER NOT NULL REFERENCES database_hosts(id),
    remote_name         VARCHAR(128) NOT NULL,
    remote_username     VARCHAR(128) NOT NULL,
    state               VARCHAR(24)  NOT NULL DEFAULT 'PENDING',
    provisioned         INTEGER      NOT NULL DEFAULT 0,
    last_error          VARCHAR(512) NOT NULL DEFAULT '',
    engine_version      VARCHAR(128) NOT NULL DEFAULT '',
    last_rotated_at     DATETIME     NULL,
    operation_started_at DATETIME    NULL,
    retry_count         INTEGER      NOT NULL DEFAULT 0,
    created_at          DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at          DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (database_id),
    UNIQUE (host_id, remote_name)
);

CREATE INDEX IF NOT EXISTS idx_db_provisioning_host ON instance_database_provisioning(host_id);
CREATE INDEX IF NOT EXISTS idx_db_provisioning_state ON instance_database_provisioning(state);

CREATE TABLE IF NOT EXISTS instance_database_backups (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    database_id INTEGER NOT NULL REFERENCES instance_databases(id) ON DELETE CASCADE,
    engine      VARCHAR(32)  NOT NULL DEFAULT '',
    status      VARCHAR(16)  NOT NULL DEFAULT 'PENDING',
    filename    VARCHAR(255) NOT NULL DEFAULT '',
    size_bytes  BIGINT       NOT NULL DEFAULT 0,
    error       VARCHAR(512) NOT NULL DEFAULT '',
    restore_status VARCHAR(16) NOT NULL DEFAULT '',
    restore_error  VARCHAR(512) NOT NULL DEFAULT '',
    created_by  BIGINT       NOT NULL DEFAULT 0,
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_db_backups_database ON instance_database_backups(database_id);
