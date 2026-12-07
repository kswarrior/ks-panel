-- 087_instance_metrics_history.sql: bounded per-instance metrics time series.
--
-- See sqlite/087 for the full rationale. MySQL has no CREATE INDEX IF NOT
-- EXISTS, so the Go runner owns every index and executes only the CREATE
-- TABLE below on each launch (with the index lines stripped).

CREATE TABLE IF NOT EXISTS instance_metrics_history (
    id           BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    instance_id  INTEGER NOT NULL REFERENCES instances(id) ON DELETE CASCADE,
    bucket       BIGINT NOT NULL,
    recorded_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    metrics      LONGTEXT NOT NULL,
    UNIQUE KEY instance_metrics_history_bucket_uniq (instance_id, bucket)
);

CREATE INDEX instance_metrics_history_inst_idx ON instance_metrics_history(instance_id, recorded_at DESC);
CREATE INDEX instance_metrics_history_retention_idx ON instance_metrics_history(recorded_at);
