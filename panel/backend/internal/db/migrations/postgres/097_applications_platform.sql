-- 097_applications_platform.sql: production-grade application platform.
--
-- See mysql/097 for the full rationale. Postgres supports ADD COLUMN IF NOT
-- EXISTS natively, but the Go runner still owns the guarded path so every
-- engine converges identically on the every-launch replay.

ALTER TABLE applications ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMP;
ALTER TABLE applications ADD COLUMN IF NOT EXISTS deleted_by INTEGER;

ALTER TABLE application_runs ADD COLUMN IF NOT EXISTS installation_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE application_runs ADD COLUMN IF NOT EXISTS idempotency_key VARCHAR(128);
ALTER TABLE application_runs ADD COLUMN IF NOT EXISTS source VARCHAR(32) NOT NULL DEFAULT 'dashboard';
ALTER TABLE application_runs ADD COLUMN IF NOT EXISTS priority INTEGER NOT NULL DEFAULT 0;
ALTER TABLE application_runs ADD COLUMN IF NOT EXISTS attempt INTEGER NOT NULL DEFAULT 0;
ALTER TABLE application_runs ADD COLUMN IF NOT EXISTS max_attempts INTEGER NOT NULL DEFAULT 1;
ALTER TABLE application_runs ADD COLUMN IF NOT EXISTS available_at TIMESTAMP;
ALTER TABLE application_runs ADD COLUMN IF NOT EXISTS started_at TIMESTAMP;
ALTER TABLE application_runs ADD COLUMN IF NOT EXISTS lease_until TIMESTAMP;
ALTER TABLE application_runs ADD COLUMN IF NOT EXISTS worker_id VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE application_runs ADD COLUMN IF NOT EXISTS cancel_requested INTEGER NOT NULL DEFAULT 0;
ALTER TABLE application_runs ADD COLUMN IF NOT EXISTS sealed_env TEXT NOT NULL DEFAULT '';

ALTER TABLE application_installations ADD COLUMN IF NOT EXISTS revision INTEGER NOT NULL DEFAULT 1;
ALTER TABLE application_installations ADD COLUMN IF NOT EXISTS config_sealed INTEGER NOT NULL DEFAULT 0;
ALTER TABLE application_installations ADD COLUMN IF NOT EXISTS auto_restart INTEGER NOT NULL DEFAULT 1;
ALTER TABLE application_installations ADD COLUMN IF NOT EXISTS memory_mb INTEGER NOT NULL DEFAULT 0;
ALTER TABLE application_installations ADD COLUMN IF NOT EXISTS pids_limit INTEGER NOT NULL DEFAULT 0;
ALTER TABLE application_installations ADD COLUMN IF NOT EXISTS cpu_shares INTEGER NOT NULL DEFAULT 0;
ALTER TABLE application_installations ADD COLUMN IF NOT EXISTS started_at TIMESTAMP;
ALTER TABLE application_installations ADD COLUMN IF NOT EXISTS stopped_at TIMESTAMP;
ALTER TABLE application_installations ADD COLUMN IF NOT EXISTS last_run_id INTEGER NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS application_secrets (
    id               SERIAL PRIMARY KEY,
    application_id   INTEGER NOT NULL,
    secret_key       VARCHAR(128) NOT NULL,
    value_encrypted  TEXT NOT NULL,
    created_at       TIMESTAMP NOT NULL,
    updated_at       TIMESTAMP NOT NULL,
    FOREIGN KEY (application_id) REFERENCES applications(id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX IF NOT EXISTS application_secrets_app_key_idx ON application_secrets(application_id, secret_key);

CREATE TABLE IF NOT EXISTS application_schedules (
    id               SERIAL PRIMARY KEY,
    application_id   INTEGER NOT NULL,
    installation_id  INTEGER NOT NULL DEFAULT 0,
    owner_id         INTEGER NOT NULL,
    name             VARCHAR(200) NOT NULL,
    kind             VARCHAR(16) NOT NULL DEFAULT 'cron',
    cron_expr        VARCHAR(128) NOT NULL DEFAULT '',
    run_at           TIMESTAMP,
    timezone         VARCHAR(64) NOT NULL DEFAULT '',
    target           VARCHAR(16) NOT NULL DEFAULT 'panel',
    node_id          INTEGER NOT NULL DEFAULT 0,
    exec_mode        VARCHAR(32) NOT NULL DEFAULT 'host',
    workload         VARCHAR(200) NOT NULL DEFAULT '',
    enabled          INTEGER NOT NULL DEFAULT 1,
    overlap_policy   VARCHAR(16) NOT NULL DEFAULT 'skip',
    missed_policy    VARCHAR(16) NOT NULL DEFAULT 'skip',
    last_run_at      TIMESTAMP,
    next_run_at      TIMESTAMP,
    last_run_id      INTEGER NOT NULL DEFAULT 0,
    last_status      VARCHAR(32) NOT NULL DEFAULT '',
    last_error       TEXT NOT NULL DEFAULT '',
    created_at       TIMESTAMP NOT NULL,
    updated_at       TIMESTAMP NOT NULL,
    FOREIGN KEY (application_id) REFERENCES applications(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS application_runs_queue_idx ON application_runs(status, available_at, priority);
CREATE INDEX IF NOT EXISTS application_runs_install_idx ON application_runs(installation_id, created_at);
CREATE UNIQUE INDEX IF NOT EXISTS application_runs_idem_idx ON application_runs(application_id, idempotency_key);
CREATE INDEX IF NOT EXISTS application_schedules_due_idx ON application_schedules(enabled, next_run_at);
CREATE INDEX IF NOT EXISTS application_schedules_app_idx ON application_schedules(application_id);

INSERT INTO permissions (key, description) VALUES
    ('APPLICATIONS_ACTIVATE', 'Activate/deactivate an Application (admin approval of its capabilities)'),
    ('APPLICATIONS_RUN', 'Run an Application once'),
    ('APPLICATIONS_CONFIGURE', 'Configure an installation and its secrets'),
    ('APPLICATIONS_MANAGE_INSTALLATIONS', 'Install, start, stop and uninstall Applications'),
    ('APPLICATIONS_MANAGE_SCHEDULES', 'Create and edit Application schedules'),
    ('APPLICATIONS_VIEW_LOGS', 'View Application run and installation logs'),
    ('APPLICATIONS_MANAGE_SECRETS', 'Override catalog-level Application secrets'),
    ('APPLICATIONS_TRUSTED_HOST', 'Allow Applications to run directly on a host (unsandboxed)')
ON CONFLICT DO NOTHING;
