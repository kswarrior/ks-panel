-- 093_mod_upgrade_history.sql: auditable mod install/upgrade history.
--
-- One row per install/upgrade/rollback. from_* is empty/0 for the first
-- install. package_sha256 is the SHA-256 of the .kspm bytes that became live;
-- previous_sha256 is the hash of the package it replaced. The activation path
-- verifies the on-disk package against the latest hash so a tampered file is
-- refused instead of executed.
--
-- ON DELETE CASCADE keeps history tidy when a mod row is removed. The lookup
-- index is (mod_id, id) so "latest first" is cheap.

CREATE TABLE IF NOT EXISTS mod_upgrade_history (
    id                  INTEGER PRIMARY KEY AUTOINCREMENT,
    mod_id              INTEGER NOT NULL REFERENCES mods(id) ON DELETE CASCADE,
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
    created_at          DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS mod_upgrade_history_mod_idx ON mod_upgrade_history(mod_id, id);
