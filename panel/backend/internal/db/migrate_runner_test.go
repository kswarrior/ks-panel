package db

import (
	"path/filepath"
	"testing"
)

// Regression tests for the statement-level migration runner
// (execMigrationBody). Pure unit tests — no live Postgres/MySQL needed —
// plus a SQLite end-to-end double-run proving the split never regresses
// the default engine.

func TestSplitSQLStatements(t *testing.T) {
	body := []byte("-- header; with semicolon\n" +
		"CREATE TABLE IF NOT EXISTS a (id INTEGER);\n" +
		"-- trailing comment\n" +
		"INSERT INTO a (id) VALUES (1), (2);  -- inline comment\n" +
		"INSERT INTO a (id) VALUES ('it''s; quoted');\n")
	got := splitSQLStatements(body)
	if len(got) != 3 {
		t.Fatalf("want 3 statements, got %d: %q", len(got), got)
	}
	if got[0] != "CREATE TABLE IF NOT EXISTS a (id INTEGER)" {
		t.Fatalf("stmt1 = %q", got[0])
	}
	if got[2] != "INSERT INTO a (id) VALUES ('it''s; quoted')" {
		t.Fatalf("quoted semicolon must not split, got %q", got[2])
	}
	if len(splitSQLStatements([]byte("-- only a comment;\n  \n"))) != 0 {
		t.Fatal("comment-only body must yield zero statements")
	}
}

func TestParseCreateIndex(t *testing.T) {
	for _, tc := range []struct {
		in       string
		idx, tbl string
		ok       bool
	}{
		{"CREATE INDEX foo ON bar(x)", "foo", "bar", true},
		{"CREATE INDEX IF NOT EXISTS foo ON bar(x, y)", "foo", "bar", true},
		{"CREATE UNIQUE INDEX `foo` ON `bar`(x)", "foo", "bar", true},
		{`CREATE INDEX "foo" ON "bar"(x)`, "foo", "bar", true},
		{"create index foo on bar(x)", "foo", "bar", true},
		{"CREATE TABLE foo (id INTEGER)", "", "", false},
		{"CREATE INDEX", "", "", false},
	} {
		idx, tbl, ok := parseCreateIndex(tc.in)
		if idx != tc.idx || tbl != tc.tbl || ok != tc.ok {
			t.Fatalf("parseCreateIndex(%q) = (%q,%q,%v), want (%q,%q,%v)",
				tc.in, idx, tbl, ok, tc.idx, tc.tbl, tc.ok)
		}
	}
}

func TestRewriteInsertOrIgnoreForPostgres(t *testing.T) {
	in := "INSERT OR IGNORE INTO permissions (key, description) VALUES\n('A', 'a'),\n('B', 'b')"
	want := "INSERT INTO permissions (key, description) VALUES\n('A', 'a'),\n('B', 'b') ON CONFLICT DO NOTHING"
	if got := rewriteInsertOrIgnoreForPostgres(in); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	// Already-converted and unrelated statements pass through byte-identical.
	for _, s := range []string{
		"INSERT INTO settings (key, value) VALUES ('x', 'y') ON CONFLICT DO NOTHING",
		"CREATE TABLE IF NOT EXISTS a (id INTEGER)",
		"INSERTOR IGNORE INTO a (id) VALUES (1)",
	} {
		if got := rewriteInsertOrIgnoreForPostgres(s); got != s {
			t.Fatalf("passthrough changed %q -> %q", s, got)
		}
	}
}

func TestRewriteBlobForPostgres(t *testing.T) {
	in := "CREATE TABLE t (value_blob BLOB NOT NULL, note TEXT DEFAULT 'a blob here')"
	got := rewriteBlobForPostgres(in)
	want := "CREATE TABLE t (value_blob BYTEA NOT NULL, note TEXT DEFAULT 'a blob here')"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

// TestNoSeededApplications proves the panel ships an empty Applications
// catalog: EnsureSchemaAndSeed inserts no catalog rows, migration 082
// deletes a row a legacy build seeded, and a user-created app that reuses a
// seeded slug (uploader/owner set) survives the migration replay.
func TestNoSeededApplications(t *testing.T) {
	dir := t.TempDir()
	d, err := NewDialect("sqlite")
	if err != nil {
		t.Fatal(err)
	}
	con, err := d.Open(filepath.Join(dir, "apps.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer con.Close()
	if err := EnsureSchemaAndSeed(d, con); err != nil {
		t.Fatalf("seed: %v", err)
	}

	count := func(slug string) int {
		t.Helper()
		var n int
		if err := con.QueryRow(`SELECT COUNT(*) FROM applications WHERE slug = ?`, slug).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", slug, err)
		}
		return n
	}

	if n := count("discord-bot"); n != 0 {
		t.Fatalf("fresh install must ship no applications, found %d seeded discord-bot row(s)", n)
	}

	// A legacy build's seeded row (no uploader/owner) is removed by 082.
	if _, err := con.Exec(`INSERT INTO applications
		(name, slug, category, version, description, icon, runtime, entrypoint,
		 config_schema, files, permissions, created_at, updated_at)
		VALUES ('Discord Bot', 'discord-bot', 'discord', '1.0.0', '', '', 'nodejs',
		 'src/bot.js', '[]', '[]', '[]', '2024-01-01 00:00:00', '2024-01-01 00:00:00')`); err != nil {
		t.Fatalf("insert legacy seeded row: %v", err)
	}

	// A user-created app reusing a seeded slug must never be touched.
	var roleID int64
	if err := con.QueryRow(`SELECT id FROM roles ORDER BY id LIMIT 1`).Scan(&roleID); err != nil {
		t.Fatalf("pick role: %v", err)
	}
	res, err := con.Exec(`INSERT INTO users (username, email, password_hash, role_id)
		VALUES ('seedtest', 'seedtest@example.com', 'x', ?)`, roleID)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	uid, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := con.Exec(`INSERT INTO applications
		(name, slug, category, version, description, icon, runtime, entrypoint,
		 config_schema, files, permissions, uploaded_by, owner_id, created_at, updated_at)
		VALUES ('Custom Bot', 'custom-bot', 'custom', '1.0.0', '', '', 'nodejs',
		 'src/bot.js', '[]', '[]', '[]', ?, ?, '2024-01-01 00:00:00', '2024-01-01 00:00:00')`, uid, uid); err != nil {
		t.Fatalf("insert user app: %v", err)
	}

	// Migrations replay on every launch — the second run applies 082 again.
	if err := RunMigrations(d, con); err != nil {
		t.Fatalf("replay migrations: %v", err)
	}
	if n := count("discord-bot"); n != 0 {
		t.Fatalf("legacy seeded discord-bot row must be removed by 082, got %d", n)
	}
	if n := count("custom-bot"); n != 1 {
		t.Fatalf("user-created custom-bot row must survive 082, got %d", n)
	}
}

// TestSQLiteMigrationsTwice runs the full shipped set against a scratch
// SQLite file two times in a row: migrations re-run on every launch, so a
// second run must converge with no error.
func TestSQLiteMigrationsTwice(t *testing.T) {
	dir := t.TempDir()
	dsn := filepath.Join(dir, "twice.db")
	d, err := NewDialect("sqlite")
	if err != nil {
		t.Fatal(err)
	}
	con, err := d.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer con.Close()
	if err := RunMigrations(d, con); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if err := RunMigrations(d, con); err != nil {
		t.Fatalf("second run: %v", err)
	}
	for _, col := range []string{"require_offline", "max_online_users"} {
		var n int
		if err := con.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('update_windows') WHERE name = ?`, col).Scan(&n); err != nil {
			t.Fatalf("inspect update_windows.%s: %v", col, err)
		}
		if n != 1 {
			t.Fatalf("migration 084 must add update_windows.%s", col)
		}
	}
	if err := EnsureSchemaAndSeed(d, con); err != nil {
		t.Fatalf("seed: %v", err)
	}
}

// TestAuditLegacyBackfillCopiesOnce proves 086 moves legacy instance_audit
// rows into canonical activity_logs exactly once. The second migration replay
// must not duplicate them, and retention pruning must not resurrect a pruned
// row from the legacy table on the next launch.
func TestAuditLegacyBackfillCopiesOnce(t *testing.T) {
	dir := t.TempDir()
	d, err := NewDialect("sqlite")
	if err != nil {
		t.Fatal(err)
	}
	con, err := d.Open(filepath.Join(dir, "audit.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer con.Close()
	con.SetMaxOpenConns(1)
	if err := EnsureSchemaAndSeed(d, con); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := con.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		t.Fatal(err)
	}
	if _, err := con.Exec(`INSERT INTO instance_audit (instance_id, actor, action, detail, created_at)
		VALUES (999, 'system', 'snapshot.create', 'scheduled snapshot "legacy"', '2026-01-02 03:04:05')`); err != nil {
		t.Fatalf("insert legacy audit: %v", err)
	}
	if _, err := con.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	// EnsureSchemaAndSeed already ran 086 on this fresh DB; clear the marker
	// to recreate a pre-086 upgrade where legacy rows exist before backfill.
	if _, err := con.Exec(`DELETE FROM settings WHERE key='audit_legacy_backfill_done'`); err != nil {
		t.Fatal(err)
	}

	count := func() int {
		t.Helper()
		var n int
		if err := con.QueryRow(`SELECT COUNT(*) FROM activity_logs
			WHERE category='instance' AND target_id=999 AND action='snapshot.create'`).Scan(&n); err != nil {
			t.Fatalf("count copied: %v", err)
		}
		return n
	}

	if err := RunMigrations(d, con); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if n := count(); n != 1 {
		t.Fatalf("legacy row copies = %d, want 1", n)
	}
	var marker int
	if err := con.QueryRow(`SELECT COUNT(*) FROM settings WHERE key='audit_legacy_backfill_done'`).Scan(&marker); err != nil {
		t.Fatalf("marker: %v", err)
	}
	if marker != 1 {
		t.Fatalf("backfill marker = %d, want 1", marker)
	}
	var source, metadata string
	if err := con.QueryRow(`SELECT source, metadata FROM activity_logs
		WHERE category='instance' AND target_id=999 LIMIT 1`).Scan(&source, &metadata); err != nil {
		t.Fatalf("read copied row: %v", err)
	}
	if source != "system" {
		t.Fatalf("copied source = %q, want system", source)
	}
	if metadata != `{"schema":1,"legacy_table":"instance_audit"}` {
		t.Fatalf("copied metadata = %q", metadata)
	}
	if err := RunMigrations(d, con); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if n := count(); n != 1 {
		t.Fatalf("legacy row duplicated on replay: %d", n)
	}

	// Simulate retention pruning the canonical row; the marker must keep the
	// backfill from re-inserting it on the next launch.
	if _, err := con.Exec(`DELETE FROM activity_logs WHERE category='instance' AND target_id=999`); err != nil {
		t.Fatal(err)
	}
	if err := RunMigrations(d, con); err != nil {
		t.Fatalf("third run: %v", err)
	}
	if n := count(); n != 0 {
		t.Fatalf("pruned legacy row was resurrected: %d", n)
	}
}
