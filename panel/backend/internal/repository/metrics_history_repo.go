package repository

import (
	"database/sql"
	"strconv"
	"strings"
	"time"

	dbpkg "github.com/example/kspanel/internal/db"
)

const (
	// MetricsSampleSeconds is the fixed history bucket width. The panel's
	// live poll is faster (4s) but persisting every poll would multiply the
	// write rate without improving the chart; 15s keeps a 6h default window
	// under ~1440 points per instance.
	MetricsSampleSeconds = 15

	metricsRetentionKey          = "monitoring_retention_minutes"
	MetricsRetentionDefault      = 360
	MaxMetricsRetentionMinutes   = 10080
	metricsHistoryDefaultLimit   = 300
	metricsHistoryMaxLimit       = 1000
	metricsHistoryPruneBatchSize = 5000
	metricsHistoryMaxBytes       = 64 << 10
)

func clampMetricsRetentionMinutes(minutes int) int {
	if minutes < 0 {
		return 0
	}
	if minutes > MaxMetricsRetentionMinutes {
		return MaxMetricsRetentionMinutes
	}
	return minutes
}

// MetricsHistorySample is one stored snapshot. Metrics is the raw JSON blob
// the edge/panel wrote (including derived net_rx_rate/net_tx_rate fields).
type MetricsHistorySample struct {
	At      time.Time
	Metrics string
}

type MetricsHistoryRepository struct {
	db *sql.DB
}

func NewMetricsHistoryRepository(db *sql.DB) *MetricsHistoryRepository {
	return &MetricsHistoryRepository{db: db}
}

func (r *MetricsHistoryRepository) rebind(q string) string {
	return dbpkg.Rebind(detectEngine(r.db), q)
}

func (r *MetricsHistoryRepository) timeArg(t time.Time) any {
	if detectEngine(r.db) == "postgres" {
		return t.UTC()
	}
	return dbTimeArg(t)
}

// Record upserts one sample into its fixed bucket. Concurrent sweep + handler
// writes for the same bucket converge on the newest value instead of doubling
// rows; a duplicate-key race retries as an UPDATE.
func (r *MetricsHistoryRepository) Record(instanceID int64, at time.Time, metricsJSON string) error {
	if instanceID <= 0 {
		return nil
	}
	metricsJSON = strings.TrimSpace(metricsJSON)
	if metricsJSON == "" || metricsJSON == "{}" || metricsJSON == "[]" {
		return nil
	}
	// A driver should never produce a blob this large (the interface list is
	// tiny); skip it rather than letting a malformed edge response bloat the
	// history table or the read path.
	if len(metricsJSON) > metricsHistoryMaxBytes {
		return nil
	}
	at = at.UTC()
	bucket := at.Unix() / MetricsSampleSeconds
	atArg := r.timeArg(at)

	res, err := r.db.Exec(r.rebind(`UPDATE instance_metrics_history
		SET recorded_at = ?, metrics = ?
		WHERE instance_id = ? AND bucket = ?`), atArg, metricsJSON, instanceID, bucket)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}

	_, err = r.db.Exec(r.rebind(`INSERT INTO instance_metrics_history
		(instance_id, bucket, recorded_at, metrics) VALUES (?, ?, ?, ?)`),
		instanceID, bucket, atArg, metricsJSON)
	if err == nil {
		return nil
	}
	if isDupKeyErr(err) {
		_, updateErr := r.db.Exec(r.rebind(`UPDATE instance_metrics_history
			SET recorded_at = ?, metrics = ?
			WHERE instance_id = ? AND bucket = ?`), atArg, metricsJSON, instanceID, bucket)
		return updateErr
	}
	return err
}

// List returns samples at/after since in chronological order. The inner
// descending LIMIT keeps the newest N samples, then the outer sort restores
// chart order; this works on MySQL, Postgres and SQLite.
func (r *MetricsHistoryRepository) List(instanceID int64, since time.Time, limit int) ([]MetricsHistorySample, error) {
	if limit <= 0 {
		limit = metricsHistoryDefaultLimit
	}
	if limit > metricsHistoryMaxLimit {
		limit = metricsHistoryMaxLimit
	}
	sinceArg := r.timeArg(since)
	rows, err := r.db.Query(r.rebind(`SELECT recorded_at, metrics FROM (
			SELECT recorded_at, metrics FROM instance_metrics_history
			WHERE instance_id = ? AND recorded_at >= ?
			ORDER BY recorded_at DESC LIMIT ?
		) recent ORDER BY recorded_at ASC`), instanceID, sinceArg, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]MetricsHistorySample, 0, limit)
	for rows.Next() {
		var atRaw any
		var metrics string
		if err := rows.Scan(&atRaw, &metrics); err != nil {
			return nil, err
		}
		out = append(out, MetricsHistorySample{At: parseDBTimeValue(atRaw), Metrics: metrics})
	}
	return out, rows.Err()
}

// RetentionMinutes reads settings.monitoring_retention_minutes. Missing or
// invalid values fall back to 360 (6h); 0 means keep forever.
func (r *MetricsHistoryRepository) RetentionMinutes() (int, error) {
	var raw string
	err := r.db.QueryRow(r.rebind(`SELECT value FROM settings WHERE key = ?`), metricsRetentionKey).Scan(&raw)
	if err == sql.ErrNoRows {
		return MetricsRetentionDefault, nil
	}
	if err != nil {
		return MetricsRetentionDefault, err
	}
	minutes, convErr := strconv.Atoi(strings.TrimSpace(raw))
	if convErr != nil {
		return MetricsRetentionDefault, nil
	}
	return clampMetricsRetentionMinutes(minutes), nil
}

func (r *MetricsHistoryRepository) SetRetentionMinutes(minutes int) error {
	minutes = clampMetricsRetentionMinutes(minutes)
	raw := strconv.Itoa(minutes)
	res, err := r.db.Exec(r.rebind(`UPDATE settings SET value = ? WHERE key = ?`), raw, metricsRetentionKey)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	if _, err := r.db.Exec(r.rebind(`INSERT INTO settings (key, value) VALUES (?, ?)`), metricsRetentionKey, raw); err != nil {
		_, updateErr := r.db.Exec(r.rebind(`UPDATE settings SET value = ? WHERE key = ?`), raw, metricsRetentionKey)
		if updateErr != nil {
			return err
		}
	}
	return nil
}

// Prune deletes samples older than cutoff in bounded batches. batch <= 0
// uses 5000; values above 20000 are capped so a caller bug cannot request an
// unbounded delete.
func (r *MetricsHistoryRepository) Prune(cutoff time.Time, batch int) (int64, error) {
	if cutoff.IsZero() {
		return 0, nil
	}
	if batch <= 0 || batch > 20000 {
		batch = metricsHistoryPruneBatchSize
	}
	cutoffArg := r.timeArg(cutoff)

	var total int64
	for {
		ids := make([]any, 0, batch)
		rows, err := r.db.Query(r.rebind(`SELECT id FROM instance_metrics_history
			WHERE recorded_at < ? ORDER BY recorded_at ASC, id ASC LIMIT ?`), cutoffArg, batch)
		if err != nil {
			return total, err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return total, err
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return total, err
		}
		rows.Close()
		if len(ids) == 0 {
			return total, nil
		}

		placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(ids)), ", ")
		res, err := r.db.Exec(r.rebind(`DELETE FROM instance_metrics_history WHERE id IN (`+placeholders+`)`), ids...)
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
		if n == 0 || len(ids) < batch {
			return total, nil
		}
	}
}
