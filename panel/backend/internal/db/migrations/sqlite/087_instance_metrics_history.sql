-- 087_instance_metrics_history.sql: bounded per-instance metrics time series.
--
-- The live-state cache keeps only the newest sample, so a browser refresh
-- used to erase every chart's history. This table stores one JSON metrics
-- snapshot per sampling bucket (15s) and the scheduler prunes it in bounded
-- batches according to settings.monitoring_retention_minutes (default 360,
-- 0 = keep forever). The UNIQUE(instance_id, bucket) key makes concurrent
-- sweeps/handlers idempotent instead of doubling rows.
--
-- The runtime runner owns the index guards (MySQL has no CREATE INDEX IF NOT
-- EXISTS) and executes the CREATE TABLE below.

CREATE TABLE IF NOT EXISTS instance_metrics_history (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    instance_id  INTEGER NOT NULL REFERENCES instances(id) ON DELETE CASCADE,
    bucket       INTEGER NOT NULL,
    recorded_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    metrics      TEXT    NOT NULL DEFAULT '{}',
    UNIQUE (instance_id, bucket)
);

CREATE INDEX IF NOT EXISTS instance_metrics_history_inst_idx ON instance_metrics_history(instance_id, recorded_at DESC);
CREATE INDEX IF NOT EXISTS instance_metrics_history_retention_idx ON instance_metrics_history(recorded_at);
