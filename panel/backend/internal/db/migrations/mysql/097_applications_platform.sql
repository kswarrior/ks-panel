-- 097_applications_platform.sql: production-grade application platform.
--
-- This migration turns the Applications surface into a durable platform:
--
--   applications
--     deleted_at/deleted_by back the soft-delete + archive/restore flow so a
--     removed catalog entry (and its run history) survives for auditing and
--     can be purged explicitly after the retention window.
--
--   application_runs
--     becomes a durable execution QUEUE: status='queued' rows are claimed by
--     the worker with a lease (worker_id/lease_until), retried with
--     attempt/max_attempts/available_at backoff, deduplicated per app by
--     idempotency_key, cancellable (cancel_requested + the edge cancel RPC),
--     linked to an optional installation_id, and carry the sealed env needed
--     to execute later (never plaintext at rest).
--
--   application_installations
--     gains a revision counter (optimistic concurrency with the edge
--     supervisor), sealed config marker (legacy rows stay readable), restart/
--     resource policy and lifecycle timestamps.
--
--   application_secrets
--     admin-managed catalog-level secrets, AES-256-GCM encrypted with the
--     panel master key. Installation-level values stay in config_values with
--     config_sealed=1.
--
--   application_schedules
--     real recurring/one-time schedules evaluated by the panel scheduler with
--     overlap + missed-run policy and a durable next_run_at.
--
-- Columns are applied through the runtime hasColumn guard because every
-- migration replays on launch; index creation is guarded the same way.

ALTER TABLE applications ADD COLUMN deleted_at DATETIME;
ALTER TABLE applications ADD COLUMN deleted_by INTEGER;

ALTER TABLE application_runs ADD COLUMN installation_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE application_runs ADD COLUMN idempotency_key VARCHAR(128);
ALTER TABLE application_runs ADD COLUMN source VARCHAR(32) NOT NULL DEFAULT 'dashboard';
ALTER TABLE application_runs ADD COLUMN priority INTEGER NOT NULL DEFAULT 0;
ALTER TABLE application_runs ADD COLUMN attempt INTEGER NOT NULL DEFAULT 0;
ALTER TABLE application_runs ADD COLUMN max_attempts INTEGER NOT NULL DEFAULT 1;
ALTER TABLE application_runs ADD COLUMN available_at DATETIME;
ALTER TABLE application_runs ADD COLUMN started_at DATETIME;
ALTER TABLE application_runs ADD COLUMN lease_until DATETIME;
ALTER TABLE application_runs ADD COLUMN worker_id VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE application_runs ADD COLUMN cancel_requested INTEGER NOT NULL DEFAULT 0;
ALTER TABLE application_runs ADD COLUMN sealed_env TEXT NOT NULL DEFAULT '';

ALTER TABLE application_installations ADD COLUMN revision INTEGER NOT NULL DEFAULT 1;
ALTER TABLE application_installations ADD COLUMN config_sealed INTEGER NOT NULL DEFAULT 0;
ALTER TABLE application_installations ADD COLUMN auto_restart INTEGER NOT NULL DEFAULT 1;
ALTER TABLE application_installations ADD COLUMN memory_mb INTEGER NOT NULL DEFAULT 0;
ALTER TABLE application_installations ADD COLUMN pids_limit INTEGER NOT NULL DEFAULT 0;
ALTER TABLE application_installations ADD COLUMN cpu_shares INTEGER NOT NULL DEFAULT 0;
ALTER TABLE application_installations ADD COLUMN started_at DATETIME;
ALTER TABLE application_installations ADD COLUMN stopped_at DATETIME;
ALTER TABLE application_installations ADD COLUMN last_run_id INTEGER NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS application_secrets (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    application_id   INTEGER NOT NULL,
    secret_key       VARCHAR(128) NOT NULL,
    value_encrypted  TEXT NOT NULL,
    created_at       DATETIME NOT NULL,
    updated_at       DATETIME NOT NULL,
    FOREIGN KEY (application_id) REFERENCES applications(id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX IF NOT EXISTS application_secrets_app_key_idx ON application_secrets(application_id, secret_key);

CREATE TABLE IF NOT EXISTS application_schedules (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    application_id   INTEGER NOT NULL,
    installation_id  INTEGER NOT NULL DEFAULT 0,
    owner_id         INTEGER NOT NULL,
    name             VARCHAR(200) NOT NULL,
    kind             VARCHAR(16) NOT NULL DEFAULT 'cron',
    cron_expr        VARCHAR(128) NOT NULL DEFAULT '',
    run_at           DATETIME,
    timezone         VARCHAR(64) NOT NULL DEFAULT '',
    target           VARCHAR(16) NOT NULL DEFAULT 'panel',
    node_id          INTEGER NOT NULL DEFAULT 0,
    exec_mode        VARCHAR(32) NOT NULL DEFAULT 'host',
    workload         VARCHAR(200) NOT NULL DEFAULT '',
    enabled          INTEGER NOT NULL DEFAULT 1,
    overlap_policy   VARCHAR(16) NOT NULL DEFAULT 'skip',
    missed_policy    VARCHAR(16) NOT NULL DEFAULT 'skip',
    last_run_at      DATETIME,
    next_run_at      DATETIME,
    last_run_id      INTEGER NOT NULL DEFAULT 0,
    last_status      VARCHAR(32) NOT NULL DEFAULT '',
    last_error       TEXT NOT NULL DEFAULT '',
    created_at       DATETIME NOT NULL,
    updated_at       DATETIME NOT NULL,
    FOREIGN KEY (application_id) REFERENCES applications(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS application_runs_queue_idx ON application_runs(status, available_at, priority);
CREATE INDEX IF NOT EXISTS application_runs_install_idx ON application_runs(installation_id, created_at);
CREATE UNIQUE INDEX IF NOT EXISTS application_runs_idem_idx ON application_runs(application_id, idempotency_key);
CREATE INDEX IF NOT EXISTS application_schedules_due_idx ON application_schedules(enabled, next_run_at);
CREATE INDEX IF NOT EXISTS application_schedules_app_idx ON application_schedules(application_id);

INSERT IGNORE INTO permissions (key, description) VALUES
    ('APPLICATIONS_ACTIVATE', 'Activate/deactivate an Application (admin approval of its capabilities)'),
    ('APPLICATIONS_RUN', 'Run an Application once'),
    ('APPLICATIONS_CONFIGURE', 'Configure an installation and its secrets'),
    ('APPLICATIONS_MANAGE_INSTALLATIONS', 'Install, start, stop and uninstall Applications'),
    ('APPLICATIONS_MANAGE_SCHEDULES', 'Create and edit Application schedules'),
    ('APPLICATIONS_VIEW_LOGS', 'View Application run and installation logs'),
    ('APPLICATIONS_MANAGE_SECRETS', 'Override catalog-level Application secrets'),
    ('APPLICATIONS_TRUSTED_HOST', 'Allow Applications to run directly on a host (unsandboxed)');
