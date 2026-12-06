package repository

import (
	"database/sql"
	"testing"
	"time"

	"github.com/example/kspanel/internal/models"
)

func newAutomationTestDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { conn.Close() })
	stmts := []string{
		`CREATE TABLE instance_automation (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			instance_id INTEGER NOT NULL,
			name TEXT NOT NULL,
			command TEXT NOT NULL DEFAULT '',
			kind TEXT NOT NULL DEFAULT 'shell',
			payload TEXT NOT NULL DEFAULT '',
			schedule TEXT NOT NULL DEFAULT '',
			enabled INTEGER NOT NULL DEFAULT 1,
			secret_refs TEXT NOT NULL DEFAULT '[]',
			timeout_sec INTEGER NOT NULL DEFAULT 300,
			steps TEXT,
			timezone TEXT NOT NULL DEFAULT '',
			paused INTEGER NOT NULL DEFAULT 0,
			max_retries INTEGER NOT NULL DEFAULT 0,
			retry_delay_sec INTEGER NOT NULL DEFAULT 0,
			overlap_policy TEXT NOT NULL DEFAULT 'skip',
			lock_token TEXT NOT NULL DEFAULT '',
			lock_owner TEXT NOT NULL DEFAULT '',
			locked_until DATETIME,
			last_run_at DATETIME,
			next_run_at DATETIME,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE automation_runs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			job_id INTEGER NOT NULL,
			instance_id INTEGER NOT NULL,
			trigger TEXT NOT NULL DEFAULT 'schedule',
			command TEXT NOT NULL DEFAULT '',
			stdout TEXT,
			stderr TEXT,
			exit_code INTEGER NOT NULL DEFAULT 0,
			duration_ms INTEGER NOT NULL DEFAULT 0,
			error TEXT,
			started_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			finished_at DATETIME,
			execution_id TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'success',
			attempt INTEGER NOT NULL DEFAULT 1,
			max_attempts INTEGER NOT NULL DEFAULT 1,
			scheduled_for DATETIME,
			steps_json TEXT,
			worker_id TEXT NOT NULL DEFAULT '',
			lease_until DATETIME,
			cancel_requested INTEGER NOT NULL DEFAULT 0)`,
		`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '')`,
	}
	for _, s := range stmts {
		if _, err := conn.Exec(s); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
	return conn
}

func TestAutomationCreateGetRoundTrip(t *testing.T) {
	conn := newAutomationTestDB(t)
	repo := NewAutomationRepository(conn)
	id, err := repo.Create(AutomationUpsertInput{
		InstanceID: 7, Name: "nightly", Command: "echo hi", Schedule: "0 4 * * *",
		Enabled: true, Timezone: "Europe/Berlin", MaxRetries: 2, RetryDelaySec: 30,
		OverlapPolicy: models.AutomationOverlapAllow,
		Steps: []models.AutomationStep{{
			Name: "second", Kind: models.AutomationKindShell, Command: "echo two",
			DelaySec: 5, Retries: 1, RetryDelaySec: 10,
		}},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	job, err := repo.Get(id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if job.Timezone != "Europe/Berlin" || job.MaxRetries != 2 || job.OverlapPolicy != models.AutomationOverlapAllow {
		t.Fatalf("round-trip policy mismatch: %+v", job)
	}
	if len(job.Steps) != 1 || job.Steps[0].DelaySec != 5 || job.Steps[0].Retries != 1 {
		t.Fatalf("round-trip steps mismatch: %+v", job.Steps)
	}
	if job.CreatedAt.IsZero() {
		t.Fatal("created_at not parsed")
	}
}

func TestAutomationClaimAndPause(t *testing.T) {
	conn := newAutomationTestDB(t)
	repo := NewAutomationRepository(conn)
	id, err := repo.Create(AutomationUpsertInput{
		InstanceID: 1, Name: "due", Command: "true", Schedule: "* * * * *", Enabled: true,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	now := time.Now()
	if err := repo.ScheduleNext(id, now.Add(-time.Minute)); err != nil {
		t.Fatalf("ScheduleNext: %v", err)
	}
	token, ok, err := repo.ClaimJob(id, now, "w1", time.Minute)
	if err != nil || !ok || token == "" {
		t.Fatalf("first ClaimJob = %q, %v, %v", token, ok, err)
	}
	if _, ok2, _ := repo.ClaimJob(id, now, "w2", time.Minute); ok2 {
		t.Fatal("second worker must not claim a live lock")
	}
	if err := repo.ReleaseLock(id, token); err != nil {
		t.Fatalf("ReleaseLock: %v", err)
	}
	if _, ok3, _ := repo.ClaimJob(id, now, "w2", time.Minute); !ok3 {
		t.Fatal("claim must succeed after release")
	}
	if err := repo.SetPaused(id, true, nil); err != nil {
		t.Fatalf("SetPaused: %v", err)
	}
	if _, ok4, _ := repo.ClaimJob(id, now.Add(time.Second), "w3", time.Minute); ok4 {
		t.Fatal("paused job must not be claimable")
	}
}

func TestAutomationRunLifecycleAndRecovery(t *testing.T) {
	conn := newAutomationTestDB(t)
	repo := NewAutomationRepository(conn)
	jobID, err := repo.Create(AutomationUpsertInput{
		InstanceID: 3, Name: "recover", Command: "true", Schedule: "*/5 * * * *", Enabled: true,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	lease := time.Now().Add(-time.Minute) // already expired: crash simulation
	runID, err := repo.CreateRun(RunCreateInput{
		JobID: jobID, InstanceID: 3, Trigger: "schedule", Command: "true",
		Status: models.AutomationRunRunning, WorkerID: "dead", LeaseUntil: &lease,
	})
	if err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	if active, err := repo.ActiveRunExists(jobID, time.Now()); err != nil || active {
		t.Fatalf("expired lease must not count as active: %v %v", active, err)
	}
	recovered, _, err := repo.RecoverExpired(time.Now(), "lease expired")
	if err != nil {
		t.Fatalf("RecoverExpired: %v", err)
	}
	if recovered != 1 {
		t.Fatalf("recovered = %d, want 1", recovered)
	}
	run, err := repo.GetRun(3, runID)
	if err != nil {
		t.Fatalf("GetRun: %v", err)
	}
	if run.Status != models.AutomationRunFailed || run.FinishedAt == nil {
		t.Fatalf("recovered run = %+v", run)
	}
	job, _ := repo.Get(jobID)
	if job.NextRunAt == nil || !job.NextRunAt.After(time.Now()) {
		t.Fatalf("recovered job must re-arm in the future, got %v", job.NextRunAt)
	}

	// FinishRun + filters + retention.
	doneID, err := repo.CreateRun(RunCreateInput{JobID: jobID, InstanceID: 3, Trigger: "manual", Command: "echo"})
	if err != nil {
		t.Fatalf("CreateRun2: %v", err)
	}
	if err := repo.FinishRun(doneID, RunFinishInput{
		Status: models.AutomationRunSuccess, Stdout: "ok", Attempt: 1,
		Steps: []models.AutomationTaskResult{{Index: 1, Name: "s", Status: "success"}},
	}); err != nil {
		t.Fatalf("FinishRun: %v", err)
	}
	runs, err := repo.ListRunsFiltered(3, RunFilter{Status: models.AutomationRunSuccess, Trigger: "manual", Query: "ok"})
	if err != nil || len(runs) != 1 || len(runs[0].Steps) != 1 {
		t.Fatalf("filtered runs = %+v, err=%v", runs, err)
	}
	if _, err := repo.RecordRun(AutomationRunInput{
		JobID: jobID, InstanceID: 3, Trigger: "manual", Command: "echo", Stdout: "legacy", ExitCode: 0,
		StartedAt: time.Now(), FinishedAt: time.Now(),
	}); err != nil {
		t.Fatalf("RecordRun: %v", err)
	}
	if runs, _ := repo.ListRunsByInstance(3, 10); len(runs) != 3 {
		t.Fatalf("ListRunsByInstance len = %d, want 3", len(runs))
	}
	// Prune everything finished in the past; active runs are not present.
	if n, err := repo.PruneRuns(time.Now().Add(time.Minute)); err != nil || n != 3 {
		t.Fatalf("PruneRuns = %d, %v; want 3", n, err)
	}
}

func TestAutomationRetentionSetting(t *testing.T) {
	conn := newAutomationTestDB(t)
	repo := NewAutomationRepository(conn)
	if got := repo.RetentionDays(); got != 30 {
		t.Fatalf("default retention = %d, want 30", got)
	}
	if err := repo.SetRetentionDays(7); err != nil {
		t.Fatalf("SetRetentionDays: %v", err)
	}
	if got := repo.RetentionDays(); got != 7 {
		t.Fatalf("retention = %d, want 7", got)
	}
	if err := repo.SetRetentionDays(0); err == nil {
		t.Fatal("SetRetentionDays(0) must fail")
	}
}
