package modengine

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/example/kspanel/internal/models"
)

// TestSchedulesRegisteredAndAdvance locks the M12 engine seam: manifest
// schedules compile at activation, appear in the diagnostics snapshot, advance
// exactly one slot when due, and disappear on deactivate.
func TestSchedulesRegisteredAndAdvance(t *testing.T) {
	t.Setenv("KSPANEL_DB", filepath.Join(t.TempDir(), "kspanel.db"))
	eng := New()

	man := []byte(`{
		"name": "Schedule Test",
		"slug": "schedule-test",
		"version": "1.0.0",
		"engineVersion": 2,
		"schedules": [
			{"name": "hourly_sync", "cron": "0 * * * *", "handler": "hourlySync", "timezone": "UTC"}
		]
	}`)
	if err := eng.Activate(context.Background(), &models.Mod{
		ID:       42,
		Slug:     "schedule-test",
		Version:  "1.0.0",
		Manifest: man,
	}); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	defer eng.Deactivate("schedule-test")

	got := eng.ActiveSchedules()
	if len(got) != 1 {
		t.Fatalf("got %d schedules, want 1: %#v", len(got), got)
	}
	s := got[0]
	if s.Mod != "schedule-test" || s.ModID != 42 || s.Name != "hourly_sync" || s.Cron != "0 * * * *" || s.Handler != "hourlySync" || s.Timezone != "UTC" {
		t.Fatalf("schedule identity mismatch: %#v", s)
	}
	if s.NextRun == nil || !s.NextRun.After(time.Now().Add(-time.Minute)) {
		t.Fatalf("next run not armed: %#v", s)
	}

	// Force the sole schedule due. The noop runtime exposes a non-executing
	// thunk for every export, so the engine still counts one dispatch while no
	// JS actually runs.
	eng.mu.Lock()
	eng.entries["schedule-test"].schedules[0].next = time.Now().Add(-time.Second)
	eng.mu.Unlock()
	if n := eng.RunDueSchedules(time.Now()); n != 1 {
		t.Fatalf("due schedules dispatched = %d, want 1", n)
	}
	eng.mu.RLock()
	next := eng.entries["schedule-test"].schedules[0].next
	eng.mu.RUnlock()
	if !next.After(time.Now()) {
		t.Fatalf("schedule was not advanced past now: %v", next)
	}

	eng.Deactivate("schedule-test")
	if left := eng.ActiveSchedules(); len(left) != 0 {
		t.Fatalf("schedules survived deactivate: %#v", left)
	}
}
