package repository

import (
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

// newAuditTestDB builds the two tables InstanceAuditRepository.List reads.
func newAuditTestDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	stmts := []string{
		`CREATE TABLE instance_audit (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			instance_id INTEGER NOT NULL,
			actor TEXT NOT NULL DEFAULT '',
			action TEXT NOT NULL,
			detail TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE activity_logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER,
			username TEXT NOT NULL DEFAULT '',
			role TEXT NOT NULL DEFAULT '',
			category TEXT NOT NULL,
			action TEXT NOT NULL,
			target_id INTEGER,
			target_label TEXT NOT NULL DEFAULT '',
			message TEXT NOT NULL DEFAULT '',
			ip_address TEXT NOT NULL DEFAULT '',
			user_agent TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
	}
	for _, s := range stmts {
		if _, err := conn.Exec(s); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
	return conn
}

// TestInstanceAuditListMergesLifecycle proves the Activity feed unions the
// page-action table with the global instance lifecycle log, dedupes the rows
// auditInst writes to both, and stays scoped to the requested instance.
func TestInstanceAuditListMergesLifecycle(t *testing.T) {
	db := newAuditTestDB(t)
	seed := []string{
		// Page action written to BOTH tables by auditInst (same second).
		`INSERT INTO instance_audit (instance_id, actor, action, detail, created_at) VALUES (1,'kshosting','ports.update','updated 1 port allocation(s)','2026-12-06 06:37:47')`,
		`INSERT INTO activity_logs (username, category, action, target_id, message, created_at) VALUES ('kshosting','instance','ports.update',1,'updated 1 port allocation(s)','2026-12-06 06:37:47')`,
		// Lifecycle events exist ONLY in the global log.
		`INSERT INTO activity_logs (username, category, action, target_id, target_label, message, created_at) VALUES ('kshosting','instance','deploy',1,'audit-docker-1','deployed instance "audit-docker-1"','2026-12-06 06:22:03')`,
		`INSERT INTO activity_logs (username, category, action, target_id, target_label, message, created_at) VALUES ('kshosting','instance','start',1,'audit-docker-1','started instance "audit-docker-1"','2026-12-06 06:30:00')`,
		// Page action only in instance_audit (scheduler-written snapshot).
		`INSERT INTO instance_audit (instance_id, actor, action, detail, created_at) VALUES (1,'system','snapshot.create','scheduled snapshot "n1"','2026-12-06 06:00:00')`,
		// Other instance's rows must not leak in.
		`INSERT INTO activity_logs (username, category, action, target_id, message, created_at) VALUES ('kshosting','instance','deploy',2,'deployed instance "rftgh"','2026-12-06 06:20:00')`,
		`INSERT INTO instance_audit (instance_id, actor, action, detail, created_at) VALUES (2,'kshosting','ports.update','updated 2 port allocation(s)','2026-12-06 06:21:00')`,
		// Non-instance global rows must not leak in either.
		`INSERT INTO activity_logs (username, category, action, target_id, message, created_at) VALUES ('kshosting','template','delete',2,'deleted template "audit-docker"','2026-12-06 06:46:57')`,
	}
	for _, s := range seed {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	rows, err := NewInstanceAuditRepository(db).List(1, 100)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("len(rows) = %d, want 4 (ports.update deduped); got %+v", len(rows), rows)
	}
	// Newest first: ports.update (06:37:47) before start (06:30) before deploy (06:22) before snapshot (06:00).
	wantActions := []string{"ports.update", "start", "deploy", "snapshot.create"}
	for i, want := range wantActions {
		if rows[i].Action != want {
			t.Fatalf("rows[%d].Action = %q, want %q (all: %+v)", i, rows[i].Action, want, rows)
		}
		if rows[i].InstanceID != 1 {
			t.Fatalf("rows[%d].InstanceID = %d, want 1", i, rows[i].InstanceID)
		}
	}
	// The deduped ports.update row must keep a unique id (not collide with
	// the activity_logs-sourced id space used by lifecycle rows).
	seen := map[int64]bool{}
	for _, r := range rows {
		if seen[r.ID] {
			t.Fatalf("duplicate row id %d in merged feed: %+v", r.ID, rows)
		}
		seen[r.ID] = true
	}
}
