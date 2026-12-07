package repository

import (
	"database/sql"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// newAuditTestDB builds the canonical activity_logs table plus the legacy
// instance_audit table and settings KV used by the audit retention tests.
func newAuditTestDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	stmts := []string{
		`CREATE TABLE users (id INTEGER PRIMARY KEY, username TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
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
			source TEXT NOT NULL DEFAULT 'dashboard',
			metadata TEXT,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
	}
	for _, s := range stmts {
		if _, err := conn.Exec(s); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
	return conn
}

func TestInstanceAuditListPageFiltersAndPagination(t *testing.T) {
	db := newAuditTestDB(t)
	seed := []string{
		`INSERT INTO activity_logs (username, category, action, target_id, message, ip_address, user_agent, source, metadata, created_at) VALUES ('alice','instance','ports.update',1,'updated 1 port allocation(s)','203.0.113.7','browser','dashboard','{"schema":1,"ports":1}','2026-12-06 06:37:47')`,
		`INSERT INTO activity_logs (username, category, action, target_id, message, ip_address, user_agent, source, metadata, created_at) VALUES ('alice','instance','start',1,'started instance','203.0.113.7','browser','dashboard','{"schema":1}','2026-12-06 06:30:00')`,
		`INSERT INTO activity_logs (username, category, action, target_id, message, source, metadata, created_at) VALUES ('system','instance','automation.run',1,'scheduled job fired','automation','{"schema":1,"job_id":4}','2026-12-06 06:25:00')`,
		`INSERT INTO activity_logs (username, category, action, target_id, message, source, metadata, created_at) VALUES ('bob','instance','deploy',1,'deployed instance','dashboard','{"schema":1}','2026-12-06 06:22:03')`,
		`INSERT INTO activity_logs (username, category, action, target_id, message, source, metadata, created_at) VALUES ('system','instance','snapshot.create',1,'scheduled snapshot','automation','{"schema":1}','2026-12-06 06:00:00')`,
		`INSERT INTO activity_logs (username, category, action, target_id, message, source, metadata, created_at) VALUES ('alice','instance','deploy',2,'other instance','dashboard','{}','2026-12-06 06:20:00')`,
		`INSERT INTO activity_logs (username, category, action, target_id, message, source, metadata, created_at) VALUES ('alice','template','delete',2,'deleted template','dashboard','{}','2026-12-06 06:46:57')`,
	}
	for _, s := range seed {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	repo := NewInstanceAuditRepository(db)
	page, err := repo.ListPage(InstanceAuditFilter{
		InstanceID: 1, Limit: 2, IncludeMetadata: true, IncludeFacets: true,
	})
	if err != nil {
		t.Fatalf("ListPage: %v", err)
	}
	if page.Total != 5 {
		t.Fatalf("total = %d, want 5", page.Total)
	}
	if len(page.Rows) != 2 || !page.HasMore {
		t.Fatalf("first page = %d rows, has_more=%v; want 2/true", len(page.Rows), page.HasMore)
	}
	if page.Rows[0].Action != "ports.update" || page.Rows[1].Action != "start" {
		t.Fatalf("first page actions = %q, %q", page.Rows[0].Action, page.Rows[1].Action)
	}
	if page.Rows[0].IPAddress != "203.0.113.7" || page.Rows[0].UserAgent != "browser" {
		t.Fatalf("metadata permission did not populate IP/UA: %+v", page.Rows[0])
	}
	if string(page.Rows[0].Metadata) != `{"schema":1,"ports":1}` {
		t.Fatalf("metadata = %s", page.Rows[0].Metadata)
	}
	if page.NextID == 0 || page.NextCreatedAt.IsZero() {
		t.Fatalf("missing next cursor: %+v", page)
	}
	if len(page.Facets.Actions) != 5 || len(page.Facets.Actors) != 3 || len(page.Facets.Sources) != 2 {
		t.Fatalf("facets = %+v", page.Facets)
	}

	next, err := repo.ListPage(InstanceAuditFilter{
		InstanceID: 1, Limit: 2, IncludeMetadata: true,
		HasCursor: true, CursorCreatedAt: page.NextCreatedAt, CursorID: page.NextID,
	})
	if err != nil {
		t.Fatalf("ListPage next: %v", err)
	}
	if len(next.Rows) != 2 || next.Rows[0].Action != "automation.run" || next.Rows[1].Action != "deploy" {
		t.Fatalf("second page = %+v", next.Rows)
	}

	filtered, err := repo.ListPage(InstanceAuditFilter{InstanceID: 1, Action: "ports.update", Limit: 25})
	if err != nil || filtered.Total != 1 || len(filtered.Rows) != 1 {
		t.Fatalf("action filter = %+v, err=%v", filtered, err)
	}
	if filtered.Rows[0].IPAddress != "" || filtered.Rows[0].Metadata != nil {
		t.Fatalf("redaction failed: %+v", filtered.Rows[0])
	}
	actor, _ := repo.ListPage(InstanceAuditFilter{InstanceID: 1, Actor: "bob"})
	if actor.Total != 1 || actor.Rows[0].Action != "deploy" {
		t.Fatalf("actor filter = %+v", actor)
	}
	source, _ := repo.ListPage(InstanceAuditFilter{InstanceID: 1, Source: "automation"})
	if source.Total != 2 {
		t.Fatalf("source filter total = %d, want 2", source.Total)
	}
	window, _ := repo.ListPage(InstanceAuditFilter{
		InstanceID: 1,
		From:       time.Date(2026, 12, 6, 6, 0, 0, 0, time.UTC),
		To:         time.Date(2026, 12, 6, 6, 30, 0, 0, time.UTC),
	})
	if window.Total != 3 {
		t.Fatalf("date window total = %d, want 3", window.Total)
	}
	ip, _ := repo.ListPage(InstanceAuditFilter{InstanceID: 1, IP: "203.0.113.7"})
	if ip.Total != 2 {
		t.Fatalf("ip filter total = %d, want 2", ip.Total)
	}
}

func TestActivityCreateRetentionAndPrune(t *testing.T) {
	db := newAuditTestDB(t)
	repo := NewActivityRepository(db)

	if _, err := repo.Create(ActivityInput{
		Category: "system", Action: "sweep", Username: "system",
	}); err != nil {
		t.Fatalf("Create system: %v", err)
	}
	uid := int64(7)
	if _, err := repo.Create(ActivityInput{
		UserID: &uid, Username: "alice", Category: "instance", Action: "start",
		Metadata: `{"schema":1}`,
	}); err != nil {
		t.Fatalf("Create user: %v", err)
	}
	var source, metadata string
	if err := db.QueryRow(`SELECT source, metadata FROM activity_logs WHERE username='system'`).Scan(&source, &metadata); err != nil {
		t.Fatalf("read system row: %v", err)
	}
	if source != "system" || metadata != "{}" {
		t.Fatalf("system defaults = %q/%q", source, metadata)
	}
	if err := db.QueryRow(`SELECT source FROM activity_logs WHERE username='alice'`).Scan(&source); err != nil {
		t.Fatalf("read user row: %v", err)
	}
	if source != "dashboard" {
		t.Fatalf("user source = %q, want dashboard", source)
	}

	days, err := repo.RetentionDays()
	if err != nil || days != 0 {
		t.Fatalf("default retention = %d, err=%v", days, err)
	}
	if err := repo.SetRetentionDays(90); err != nil {
		t.Fatalf("SetRetentionDays: %v", err)
	}
	if days, _ = repo.RetentionDays(); days != 90 {
		t.Fatalf("retention = %d, want 90", days)
	}
	if err := repo.SetRetentionDays(99999); err != nil {
		t.Fatalf("SetRetentionDays clamp: %v", err)
	}
	if days, _ = repo.RetentionDays(); days != MaxAuditRetentionDays {
		t.Fatalf("clamped retention = %d", days)
	}

	old := "2020-01-01 00:00:00"
	for i := 0; i < 3; i++ {
		if _, err := db.Exec(`INSERT INTO activity_logs (category, action, created_at) VALUES ('instance','old',?)`, old); err != nil {
			t.Fatalf("seed old: %v", err)
		}
	}
	n, err := repo.PruneAudit(time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC), 2)
	if err != nil {
		t.Fatalf("PruneAudit: %v", err)
	}
	if n != 3 {
		t.Fatalf("pruned = %d, want 3", n)
	}
	var left int
	if err := db.QueryRow(`SELECT COUNT(*) FROM activity_logs`).Scan(&left); err != nil {
		t.Fatalf("count: %v", err)
	}
	if left != 2 {
		t.Fatalf("left = %d, want 2", left)
	}
}

func TestInstanceAuditLegacyLimitAndMetadataNormalization(t *testing.T) {
	db := newAuditTestDB(t)
	for i := 0; i < 120; i++ {
		if _, err := db.Exec(`INSERT INTO activity_logs (username, category, action, target_id, message, source, metadata)
			VALUES ('alice','instance','start',1,'started','dashboard','{"schema":1}')`); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	repo := NewInstanceAuditRepository(db)

	legacy, err := repo.ListPage(InstanceAuditFilter{InstanceID: 1, Limit: 500, MaxLimit: 500})
	if err != nil {
		t.Fatalf("legacy ListPage: %v", err)
	}
	if len(legacy.Rows) != 120 || legacy.HasMore {
		t.Fatalf("legacy page = %d rows, has_more=%v; want 120/false", len(legacy.Rows), legacy.HasMore)
	}

	page, err := repo.ListPage(InstanceAuditFilter{InstanceID: 1, Limit: 500, MaxLimit: 100})
	if err != nil {
		t.Fatalf("page ListPage: %v", err)
	}
	if len(page.Rows) != 100 || !page.HasMore {
		t.Fatalf("page = %d rows, has_more=%v; want 100/true", len(page.Rows), page.HasMore)
	}

	activityRepo := NewActivityRepository(db)
	for _, raw := range []string{`[1,2]`, `"scalar"`, `null`, `not-json`} {
		if _, err := activityRepo.Create(ActivityInput{
			Category: "system", Action: "sweep", Metadata: raw,
		}); err != nil {
			t.Fatalf("Create(%q): %v", raw, err)
		}
	}
	var nonObjects int
	if err := db.QueryRow(`SELECT COUNT(*) FROM activity_logs WHERE action='sweep' AND metadata <> '{}'`).Scan(&nonObjects); err != nil {
		t.Fatalf("count metadata: %v", err)
	}
	if nonObjects != 0 {
		t.Fatalf("non-object metadata stored on %d row(s)", nonObjects)
	}
	if _, err := activityRepo.Create(ActivityInput{
		Category: "system", Action: "sweep-ok", Metadata: `{"schema":1}`,
	}); err != nil {
		t.Fatalf("Create object: %v", err)
	}
	var stored string
	if err := db.QueryRow(`SELECT metadata FROM activity_logs WHERE action='sweep-ok'`).Scan(&stored); err != nil {
		t.Fatalf("read object metadata: %v", err)
	}
	if stored != `{"schema":1}` {
		t.Fatalf("object metadata = %q", stored)
	}
}
