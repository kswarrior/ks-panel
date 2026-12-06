-- 085_automation_reliability.sql: production-grade automation runner.
--
-- See mysql/085 for the full rationale. SQLite has no ADD COLUMN IF NOT
-- EXISTS, so the Go runner applies each column through its hasColumn guard.

ALTER TABLE instance_automation ADD COLUMN timezone VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE instance_automation ADD COLUMN paused INTEGER NOT NULL DEFAULT 0;
ALTER TABLE instance_automation ADD COLUMN max_retries INTEGER NOT NULL DEFAULT 0;
ALTER TABLE instance_automation ADD COLUMN retry_delay_sec INTEGER NOT NULL DEFAULT 0;
ALTER TABLE instance_automation ADD COLUMN overlap_policy VARCHAR(16) NOT NULL DEFAULT 'skip';
ALTER TABLE instance_automation ADD COLUMN lock_token VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE instance_automation ADD COLUMN lock_owner VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE instance_automation ADD COLUMN locked_until DATETIME;

ALTER TABLE automation_runs ADD COLUMN execution_id VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE automation_runs ADD COLUMN status VARCHAR(16) NOT NULL DEFAULT 'success';
ALTER TABLE automation_runs ADD COLUMN attempt INTEGER NOT NULL DEFAULT 1;
ALTER TABLE automation_runs ADD COLUMN max_attempts INTEGER NOT NULL DEFAULT 1;
ALTER TABLE automation_runs ADD COLUMN scheduled_for DATETIME;
ALTER TABLE automation_runs ADD COLUMN steps_json TEXT;
ALTER TABLE automation_runs ADD COLUMN worker_id VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE automation_runs ADD COLUMN lease_until DATETIME;
ALTER TABLE automation_runs ADD COLUMN cancel_requested INTEGER NOT NULL DEFAULT 0;

CREATE INDEX automation_runs_status_idx ON automation_runs(status, started_at);
CREATE INDEX automation_runs_exec_idx ON automation_runs(execution_id);
CREATE INDEX automation_runs_active_idx ON automation_runs(job_id, status, lease_until);
