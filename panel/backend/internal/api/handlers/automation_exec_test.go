package handlers

import (
	"strings"
	"testing"
	"time"
)

func TestRedactAutomationSecrets(t *testing.T) {
	out := redactAutomationSecrets("token=abc123 ok=xy", []string{"abc123", "xy", ""})
	if strings.Contains(out, "abc123") {
		t.Fatalf("secret not redacted: %q", out)
	}
	if !strings.Contains(out, "***redacted***") {
		t.Fatalf("mask missing: %q", out)
	}
	if !strings.Contains(out, "ok=xy") {
		t.Fatalf("short secret should stay visible: %q", out)
	}
}

func TestAutomationSnapshotName(t *testing.T) {
	at := time.Date(2026, 12, 6, 15, 4, 5, 0, time.UTC)
	got := automationSnapshotName("My Job / prod", "ignored", at)
	if got != "my-job-prod-20261206-150405" {
		t.Fatalf("snapshot name = %q", got)
	}
	if err := validateSnapshotName(got); err != nil {
		t.Fatalf("snapshot name invalid: %v", err)
	}
}

func TestAutomationKindAllowedBackup(t *testing.T) {
	cfg := "instance_controls:\n  shortcuts:\n    automation:\n      allow_backup: false\n"
	if automationKindAllowed(cfg, "backup") {
		t.Fatal("backup should be denied")
	}
	if !automationKindAllowed("", "backup") {
		t.Fatal("empty config must allow all kinds")
	}
	if !automationKindAllowed("instance_controls:\n  shortcuts:\n    automation:\n      allow_backup: true\n", "backup") {
		t.Fatal("allow_backup true should allow")
	}
}
