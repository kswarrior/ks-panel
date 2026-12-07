-- 087_instance_metrics_history.sql: bounded per-instance metrics time series.
--
-- See sqlite/087 for the full rationale. The runtime runner owns the index
-- guards and executes the CREATE TABLE below on each launch.

CREATE TABLE IF NOT EXISTS instance_metrics_history (
    id           BIGSERIAL PRIMARY KEY,
    instance_id  INTEGER NOT NULL REFERENCES instances(id) ON DELETE CASCADE,
    bucket       BIGINT NOT NULL,
    recorded_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    metrics      TEXT NOT NULL DEFAULT '{}',
    UNIQUE (instance_id, bucket)
);

CREATE INDEX IF NOT EXISTS instance_metrics_history_inst_idx ON instance_metrics_history(instance_id, recorded_at DESC);
CREATE INDEX IF NOT EXISTS instance_metrics_history_retention_idx ON instance_metrics_history(recorded_at);
