-- 086_audit_metadata.sql: structured, queryable instance audit feed.
--
-- See sqlite/086 for the full rationale. The Go runner owns the ALTER/index
-- convergence and executes only the legacy-row copy below on each launch
-- (with the DDL lines stripped). The copy is idempotent through NOT EXISTS.

ALTER TABLE activity_logs ADD COLUMN IF NOT EXISTS source VARCHAR(32) NOT NULL DEFAULT 'dashboard';
ALTER TABLE activity_logs ADD COLUMN IF NOT EXISTS metadata TEXT;

CREATE INDEX IF NOT EXISTS activity_logs_instance_feed_idx ON activity_logs(category, target_id, created_at, id);
CREATE INDEX IF NOT EXISTS activity_logs_instance_action_idx ON activity_logs(category, target_id, action, created_at);
CREATE INDEX IF NOT EXISTS activity_logs_instance_actor_idx ON activity_logs(category, target_id, username, created_at);
CREATE INDEX IF NOT EXISTS activity_logs_instance_source_idx ON activity_logs(category, target_id, source, created_at);

INSERT INTO activity_logs (username, category, action, target_id, message, source, metadata, created_at)
SELECT ia.actor,
       'instance',
       ia.action,
       ia.instance_id,
       ia.detail,
       CASE WHEN ia.actor = '' OR ia.actor = 'system' THEN 'system' ELSE 'dashboard' END,
       '{"schema":1,"legacy_table":"instance_audit"}',
       ia.created_at
FROM instance_audit ia
WHERE NOT EXISTS (
    SELECT 1 FROM activity_logs al
    WHERE al.category = 'instance'
      AND al.target_id = ia.instance_id
      AND al.action = ia.action
      AND al.username = ia.actor
      AND al.message = ia.detail
      AND al.created_at = ia.created_at
)
AND NOT EXISTS (SELECT 1 FROM settings WHERE key = 'audit_legacy_backfill_done');

-- Record that the one-way backfill completed. The copy above is a no-op on
-- later launches, so retention pruning an old row can never resurrect it
-- from instance_audit.
INSERT INTO settings (key, value)
SELECT 'audit_legacy_backfill_done', '1'
WHERE NOT EXISTS (SELECT 1 FROM settings WHERE key = 'audit_legacy_backfill_done');
