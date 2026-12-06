package cron

import (
	"testing"
	"time"
)

// Out-of-range values must fail at Parse (fail closed) instead of building
// an unsatisfiable bitmap whose Next() scans the horizon and returns zero —
// zero re-arms scheduler rows into firing every tick.
func TestParseRejectsOutOfRange(t *testing.T) {
	for _, expr := range []string{
		"70 * * * *",     // minute > 59
		"0-100 * * * *",  // minute range exceeds hi
		"5-2 * * * *",    // inverted range
		"* 25 * * *",     // hour > 23
		"* * 0 * *",      // dom < 1
		"* * * 13 *",     // month > 12
		"* * * * 7",      // dow > 6 (use 0/6 for Sunday)
		"*/0 * * * *",    // non-positive step
		"1-59/0 * * * *", // non-positive step in range form
	} {
		if _, err := Parse(expr); err == nil {
			t.Fatalf("Parse(%q) must fail, got nil", expr)
		}
	}
}

func TestParseAcceptsValid(t *testing.T) {
	for _, expr := range []string{
		"* * * * *",
		"*/15 * * * *",
		"0 3 * * *",
		"5-10/2 9-17 1,15 1-6 1-5",
	} {
		s, err := Parse(expr)
		if err != nil {
			t.Fatalf("Parse(%q) failed: %v", expr, err)
		}
		if n := s.Next(time.Now().UTC()); n.IsZero() {
			t.Fatalf("Next(%q) must be non-zero", expr)
		}
	}
}

// Timezone evaluation must shift the wall-clock occurrence, and NextIn
// must return the instant in UTC so the DB/arming path is unambiguous.
func TestNextInTimezone(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	// 09:00 in New York (UTC-5 in January) = 14:00 UTC.
	n, err := NextIn("0 9 * * *", "America/New_York", from)
	if err != nil {
		t.Fatalf("NextIn: %v", err)
	}
	if n.Location() != time.UTC {
		t.Fatalf("NextIn must return UTC, got %v", n.Location())
	}
	want := time.Date(2026, 1, 1, 14, 0, 0, 0, time.UTC)
	if !n.Equal(want) {
		t.Fatalf("NextIn = %s, want %s", n, want)
	}
	if _, err := NextIn("0 9 * * *", "Not/AZone", from); err == nil {
		t.Fatal("NextIn must reject an unknown timezone")
	}
}

// DST: a daily 02:30 job in New York skips the nonexistent local time on
// spring-forward day and lands at the next real instant.
func TestNextInDSTSpringForward(t *testing.T) {
	// 2026-03-08 02:30 does not exist in America/New_York; clocks jump
	// 02:00 -> 03:00. The next real occurrence is 2026-03-09 02:30 EDT.
	from := time.Date(2026, 3, 8, 0, 0, 0, 0, time.UTC)
	n, err := NextIn("30 2 * * *", "America/New_York", from)
	if err != nil {
		t.Fatalf("NextIn: %v", err)
	}
	want := time.Date(2026, 3, 9, 6, 30, 0, 0, time.UTC) // 02:30 EDT
	if !n.Equal(want) {
		t.Fatalf("DST NextIn = %s, want %s", n, want)
	}
}

func TestNextNInAndDescribe(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	next, err := NextNIn("*/15 * * * *", "UTC", from, 3)
	if err != nil {
		t.Fatalf("NextNIn: %v", err)
	}
	if len(next) != 3 {
		t.Fatalf("len(next) = %d, want 3", len(next))
	}
	for i := 1; i < len(next); i++ {
		if !next[i].After(next[i-1]) {
			t.Fatalf("next not strictly increasing: %v", next)
		}
	}
	if got, err := Describe("0 4 * * *"); err != nil || got == "" || got == "Custom schedule (0 4 * * *)" {
		t.Fatalf("Describe daily = %q, err=%v", got, err)
	}
	if _, err := Describe("not a cron"); err == nil {
		t.Fatal("Describe must reject an invalid expression")
	}
	if got, _ := Describe(""); got != "On demand only" {
		t.Fatalf("Describe(empty) = %q", got)
	}
}
