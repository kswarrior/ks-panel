package repository

import (
	"database/sql"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func newMetricsHistoryTestDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	stmts := []string{
		`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`CREATE TABLE instance_metrics_history (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			instance_id INTEGER NOT NULL,
			bucket INTEGER NOT NULL,
			recorded_at DATETIME NOT NULL,
			metrics TEXT NOT NULL DEFAULT '{}',
			UNIQUE (instance_id, bucket))`,
	}
	for _, s := range stmts {
		if _, err := conn.Exec(s); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
	return conn
}

func TestMetricsHistoryRecordDedupesBucketAndListsAscending(t *testing.T) {
	db := newMetricsHistoryTestDB(t)
	repo := NewMetricsHistoryRepository(db)
	base := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	if err := repo.Record(1, base, `{"cpu_pct":10}`); err != nil {
		t.Fatalf("Record first: %v", err)
	}
	if err := repo.Record(1, base.Add(2*time.Second), `{"cpu_pct":20}`); err != nil {
		t.Fatalf("Record same bucket: %v", err)
	}
	if err := repo.Record(1, base.Add(20*time.Second), `{"cpu_pct":30}`); err != nil {
		t.Fatalf("Record next bucket: %v", err)
	}
	if err := repo.Record(2, base.Add(20*time.Second), `{"cpu_pct":99}`); err != nil {
		t.Fatalf("Record other instance: %v", err)
	}

	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM instance_metrics_history WHERE instance_id = 1`).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 2 {
		t.Fatalf("rows = %d, want 2 (bucket dedupe)", count)
	}

	rows, err := repo.List(1, base.Add(-time.Minute), 10)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(rows) != 2 || rows[0].Metrics != `{"cpu_pct":20}` || rows[1].Metrics != `{"cpu_pct":30}` {
		t.Fatalf("List = %+v", rows)
	}

	limited, err := repo.List(1, base.Add(-time.Minute), 1)
	if err != nil || len(limited) != 1 || limited[0].Metrics != `{"cpu_pct":30}` {
		t.Fatalf("limited List = %+v, err=%v", limited, err)
	}
}

func TestMetricsHistoryRetentionAndPrune(t *testing.T) {
	db := newMetricsHistoryTestDB(t)
	repo := NewMetricsHistoryRepository(db)
	base := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	minutes, err := repo.RetentionMinutes()
	if err != nil || minutes != MetricsRetentionDefault {
		t.Fatalf("default retention = %d, err=%v", minutes, err)
	}
	if err := repo.SetRetentionMinutes(45); err != nil {
		t.Fatalf("SetRetentionMinutes: %v", err)
	}
	if minutes, _ = repo.RetentionMinutes(); minutes != 45 {
		t.Fatalf("retention = %d, want 45", minutes)
	}
	if err := repo.SetRetentionMinutes(99999); err != nil {
		t.Fatalf("SetRetentionMinutes clamp: %v", err)
	}
	if minutes, _ = repo.RetentionMinutes(); minutes != MaxMetricsRetentionMinutes {
		t.Fatalf("clamped retention = %d", minutes)
	}

	for i := 0; i < 3; i++ {
		if err := repo.Record(1, base.Add(time.Duration(i)*20*time.Second), `{"cpu_pct":1}`); err != nil {
			t.Fatalf("Record old: %v", err)
		}
	}
	if err := repo.Record(1, base.Add(10*time.Minute), `{"cpu_pct":2}`); err != nil {
		t.Fatalf("Record fresh: %v", err)
	}
	pruned, err := repo.Prune(base.Add(5*time.Minute), 2)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if pruned != 3 {
		t.Fatalf("pruned = %d, want 3", pruned)
	}
	rows, err := repo.List(1, base, 10)
	if err != nil || len(rows) != 1 {
		t.Fatalf("remaining = %+v, err=%v", rows, err)
	}
}
