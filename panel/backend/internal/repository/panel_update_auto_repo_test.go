package repository

import (
	"database/sql"
	"testing"
	"time"

	kdb "github.com/example/kspanel/internal/db"
	_ "modernc.org/sqlite"
)

// testNow returns a fixed timestamp for the check-result assertions.
func testNow() time.Time {
	return time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC)
}

// newPanelUpdateAutoTestDB opens a temp sqlite DB with the migrated schema
// (the settings KV table ships in migration 002).
func newPanelUpdateAutoTestDB(t *testing.T) (*sql.DB, kdb.Dialect) {
	t.Helper()
	d, err := kdb.NewDialect("sqlite")
	if err != nil {
		t.Fatalf("dialect: %v", err)
	}
	con, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { con.Close() })
	if _, err := con.Exec(`CREATE TABLE settings (
		key   TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`); err != nil {
		t.Fatalf("create settings: %v", err)
	}
	return con, d
}

// TestPanelUpdateAutoEnabledToggle proves the AUTO UPDATE flag round-trips
// through the settings KV and that a missing row reads as DISABLED — the
// panel must never self-update unless an operator opted in.
func TestPanelUpdateAutoEnabledToggle(t *testing.T) {
	con, d := newPanelUpdateAutoTestDB(t)

	if GetPanelUpdateAutoEnabled(con, d) {
		t.Fatal("auto-update must default to disabled")
	}
	if err := SetPanelUpdateAutoEnabled(con, d, true); err != nil {
		t.Fatalf("enable: %v", err)
	}
	if !GetPanelUpdateAutoEnabled(con, d) {
		t.Fatal("auto-update must read back as enabled")
	}
	if err := SetPanelUpdateAutoEnabled(con, d, false); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if GetPanelUpdateAutoEnabled(con, d) {
		t.Fatal("auto-update must read back as disabled")
	}
}

// TestPanelUpdateAutoAppliedVersion proves the "already applied" guard
// round-trips, so a manifest that still advertises the installed version can
// never hot-loop the same download every 25 seconds.
func TestPanelUpdateAutoAppliedVersion(t *testing.T) {
	con, d := newPanelUpdateAutoTestDB(t)

	if got := GetPanelUpdateAutoAppliedVersion(con, d); got != "" {
		t.Fatalf("applied version must start empty, got %q", got)
	}
	if err := SetPanelUpdateAutoAppliedVersion(con, d, "1.2.3"); err != nil {
		t.Fatalf("set applied version: %v", err)
	}
	if got := GetPanelUpdateAutoAppliedVersion(con, d); got != "1.2.3" {
		t.Fatalf("applied version not persisted, got %q", got)
	}
	st := GetPanelUpdateAutoState(con, d)
	if st.AppliedVersion != "1.2.3" {
		t.Fatalf("state applied version not persisted: %+v", st)
	}
}

// TestPanelUpdateAutoResultRoundTrip proves the persisted check result keeps
// the last known remote version when a later check fails (available=nil), so
// the Panel tab never blanks the "last known remote" line.
func TestPanelUpdateAutoResultRoundTrip(t *testing.T) {
	con, d := newPanelUpdateAutoTestDB(t)

	avail := true
	if err := SetPanelUpdateAutoResult(con, d, testNow(), "1.0.0", "1.1.0", &avail, ""); err != nil {
		t.Fatalf("set result: %v", err)
	}
	st := GetPanelUpdateAutoState(con, d)
	if st.LastRemote != "1.1.0" || st.LastLocal != "1.0.0" {
		t.Fatalf("unexpected state after result: %+v", st)
	}
	if st.LastAvailable == nil || !*st.LastAvailable {
		t.Fatalf("available flag not persisted: %+v", st)
	}

	if err := SetPanelUpdateAutoResult(con, d, testNow(), "1.0.0", "", nil, "network down"); err != nil {
		t.Fatalf("set failed result: %v", err)
	}
	st = GetPanelUpdateAutoState(con, d)
	if st.LastRemote != "1.1.0" {
		t.Fatalf("failed check must keep the last known remote, got %q", st.LastRemote)
	}
	if st.LastError != "network down" {
		t.Fatalf("last error not persisted: %q", st.LastError)
	}
	if st.LastAvailable != nil {
		t.Fatalf("failed check must clear the available flag, got %+v", st.LastAvailable)
	}
}
