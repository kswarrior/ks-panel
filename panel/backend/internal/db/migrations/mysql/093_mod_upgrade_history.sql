-- 093_mod_upgrade_history.sql: auditable mod install/upgrade history.
--
-- See sqlite/093 for the rationale. MySQL requires an index on the FK column;
-- the composite key is declared inline so replay is idempotent.

CREATE TABLE IF NOT EXISTS mod_upgrade_history (
    id                  BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    mod_id              BIGINT NOT NULL REFERENCES mods(id) ON DELETE CASCADE,
    slug                VARCHAR(100) NOT NULL,
    from_version        VARCHAR(64) NOT NULL DEFAULT '',
    to_version          VARCHAR(64) NOT NULL DEFAULT '',
    from_engine_version INTEGER NOT NULL DEFAULT 0,
    to_engine_version   INTEGER NOT NULL DEFAULT 0,
    previous_sha256     VARCHAR(64) NOT NULL DEFAULT '',
    package_sha256      VARCHAR(64) NOT NULL DEFAULT '',
    status              VARCHAR(16) NOT NULL DEFAULT 'applied',
    message             VARCHAR(512) NOT NULL DEFAULT '',
    created_by          BIGINT NOT NULL DEFAULT 0,
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    KEY mod_upgrade_history_mod_idx (mod_id, id)
);
