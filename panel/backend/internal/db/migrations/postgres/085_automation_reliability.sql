-- 085_automation_reliability.sql: production-grade automation runner.
--
-- See mysql/085 for the full rationale. Postgres uses ADD COLUMN IF NOT
-- EXISTS natively; the Go runner still guards each column so reruns converge
-- on every engine.

ALTER TABLE instance_automation ADD COLUMN IF NOT EXISTS timezone VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE instance_automation ADD COLUMN IF NOT EXISTS paused INTEGER NOT NULL DEFAULT 0;
ALTER TABLE instance_automation ADD COLUMN IF NOT EXISTS max_retries INTEGER NOT NULL DEFAULT 0;
ALTER TABLE instance_automation ADD COLUMN IF NOT EXISTS retry_delay_sec INTEGER NOT NULL DEFAULT 0;
ALTER TABLE instance_automation ADD COLUMN IF NOT EXISTS overlap_policy VARCHAR(16) NOT NULL DEFAULT 'skip';
ALTER TABLE instance_automation ADD COLUMN IF NOT EXISTS lock_token VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE instance_automation ADD COLUMN IF NOT EXISTS lock_owner VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE instance_automation ADD COLUMN IF NOT EXISTS locked_until TIMESTAMP;

ALTER TABLE automation_runs ADD COLUMN IF NOT EXISTS execution_id VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE automation_runs ADD COLUMN IF NOT EXISTS status VARCHAR(16) NOT NULL DEFAULT 'success';
ALTER TABLE automation_runs ADD COLUMN IF NOT EXISTS attempt INTEGER NOT NULL DEFAULT 1;
ALTER TABLE automation_runs ADD COLUMN IF NOT EXISTS max_attempts INTEGER NOT NULL DEFAULT 1;
ALTER TABLE automation_runs ADD COLUMN IF NOT EXISTS scheduled_for TIMESTAMP;
ALTER TABLE automation_runs ADD COLUMN IF NOT EXISTS steps_json TEXT;
ALTER TABLE automation_runs ADD COLUMN IF NOT EXISTS worker_id VARCHAR(128) NOT NULL DEFAULT '';
ALTER TABLE automation_runs ADD COLUMN IF NOT EXISTS lease_until TIMESTAMP;
ALTER TABLE automation_runs ADD COLUMN IF NOT EXISTS cancel_requested INTEGER NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS automation_runs_status_idx ON automation_runs(status, started_at);
CREATE INDEX IF NOT EXISTS automation_runs_exec_idx ON automation_runs(execution_id);
CREATE INDEX IF NOT EXISTS automation_runs_active_idx ON automation_runs(job_id, status, lease_until);
