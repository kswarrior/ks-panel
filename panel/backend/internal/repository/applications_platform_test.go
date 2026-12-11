package repository

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	kdb "github.com/example/kspanel/internal/db"
	"github.com/example/kspanel/internal/models"
	_ "modernc.org/sqlite"
)

func newApplicationsPlatformTestDB(t *testing.T) *sql.DB {
	t.Helper()
	p := filepath.Join(t.TempDir(), "applications.db")
	t.Setenv("KSPANEL_DB", p)
	t.Setenv("KSPANEL_DB_DSN", p)
	d, err := kdb.NewDialect("sqlite")
	if err != nil {
		t.Fatalf("dialect: %v", err)
	}
	con, err := d.Open(p)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { con.Close() })
	if err := kdb.RunMigrations(d, con); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	return con
}

func TestApplicationRunQueueLifecycle(t *testing.T) {
	con := newApplicationsPlatformTestDB(t)
	repo := NewApplicationRepository(con)
	app, err := repo.CreateApplication(CreateApplicationInput{
		Name: "Queue Test", Slug: "queue-test", Runtime: "bash", Entrypoint: "run.sh",
		Files: []byte(`[{"path":"run.sh","content":"echo hi"}]`),
	})
	if err != nil {
		t.Fatalf("create application: %v", err)
	}

	run := &models.ApplicationRun{
		ApplicationID: app.ID, Target: models.AppRunTargetPanel,
		ExecMode: models.AppExecModeHost, TimeoutSec: 60,
	}
	id, existed, err := repo.EnqueueApplicationRun(EnqueueRunInput{
		Run: run, SealedEnv: "sealed", MaxAttempts: 2, IdempotencyKey: "idem-1",
	})
	if err != nil || existed {
		t.Fatalf("enqueue: id=%d existed=%v err=%v", id, existed, err)
	}
	id2, existed, err := repo.EnqueueApplicationRun(EnqueueRunInput{
		Run: run, MaxAttempts: 2, IdempotencyKey: "idem-1",
	})
	if err != nil || !existed || id2 != id {
		t.Fatalf("idempotent enqueue: id=%d existed=%v err=%v want id=%d", id2, existed, err, id)
	}

	claimed, err := repo.ClaimQueuedRuns("worker-test", 4, 2*time.Minute, time.Now())
	if err != nil || len(claimed) != 1 {
		t.Fatalf("claim: n=%d err=%v", len(claimed), err)
	}
	if claimed[0].Status != models.AppRunStatusRunning || claimed[0].Attempt != 1 {
		t.Fatalf("claim state: status=%s attempt=%d", claimed[0].Status, claimed[0].Attempt)
	}
	if err := repo.RenewRunLease(id, "worker-test", 2*time.Minute); err != nil {
		t.Fatalf("renew lease: %v", err)
	}
	if _, err := repo.CancelApplicationRun(id); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if !repo.IsRunCancelRequested(id) {
		t.Fatal("cancel flag not set")
	}
	if err := repo.CompleteApplicationRun(id, models.AppRunStatusCancelled, 0, "", "", "cancelled by user", 0, ""); err != nil {
		t.Fatalf("complete: %v", err)
	}
	got, err := repo.GetApplicationRun(id)
	if err != nil || got.Status != models.AppRunStatusCancelled {
		t.Fatalf("terminal run: %+v err=%v", got, err)
	}

	// A second claim must not pick a terminal row.
	claimed, err = repo.ClaimQueuedRuns("worker-test", 4, time.Minute, time.Now())
	if err != nil || len(claimed) != 0 {
		t.Fatalf("reclaim terminal: n=%d err=%v", len(claimed), err)
	}
}

func TestApplicationSoftDeleteAndSchedules(t *testing.T) {
	con := newApplicationsPlatformTestDB(t)
	repo := NewApplicationRepository(con)
	app, err := repo.CreateApplication(CreateApplicationInput{
		Name: "Archive Test", Slug: "archive-test", Runtime: "bash", Entrypoint: "run.sh",
		Files: []byte(`[{"path":"run.sh","content":"echo hi"}]`),
	})
	if err != nil {
		t.Fatalf("create application: %v", err)
	}
	if err := repo.SoftDeleteApplication(app.ID, 7); err != nil {
		t.Fatalf("soft delete: %v", err)
	}
	all, err := repo.ListApplicationsFiltered(false)
	if err != nil {
		t.Fatalf("list live: %v", err)
	}
	if len(all) != 0 {
		t.Fatalf("archived application leaked into live list: %d", len(all))
	}
	withArchived, err := repo.ListApplicationsFiltered(true)
	if err != nil || len(withArchived) != 1 || withArchived[0].DeletedAt == nil {
		t.Fatalf("list archived: %+v err=%v", withArchived, err)
	}
	if err := repo.RestoreApplication(app.ID); err != nil {
		t.Fatalf("restore: %v", err)
	}

	schedRepo := NewApplicationScheduleRepository(con)
	next := time.Now().Add(-time.Minute).UTC()
	sched, err := schedRepo.CreateSchedule(CreateScheduleInput{
		ApplicationID: app.ID, OwnerID: 7, Name: "nightly", Kind: models.AppRunSourceSchedule,
		Target: models.AppRunTargetPanel, ExecMode: models.AppExecModeHost,
		Enabled: true, OverlapPolicy: "skip", MissedPolicy: "skip", NextRunAt: &next,
	})
	if err != nil {
		t.Fatalf("create schedule: %v (kind=%s)", err, models.AppRunSourceSchedule)
	}
	if sched.Kind != models.AppRunSourceSchedule {
		t.Fatalf("kind round-trip: %q", sched.Kind)
	}
	due, err := schedRepo.DueSchedules(time.Now(), 10)
	if err != nil || len(due) != 1 || due[0].ID != sched.ID {
		t.Fatalf("due schedules: %+v err=%v", due, err)
	}
	if err := schedRepo.UpdateScheduleRun(sched.ID, 0, "queued", "", &next, nil); err != nil {
		t.Fatalf("update schedule run: %v", err)
	}
	if err := schedRepo.SetScheduleEnabled(sched.ID, false); err != nil {
		t.Fatalf("disable: %v", err)
	}
	due, err = schedRepo.DueSchedules(time.Now(), 10)
	if err != nil || len(due) != 0 {
		t.Fatalf("disabled schedule still due: %+v err=%v", due, err)
	}
}

func TestApplicationSecretsAndInstallations(t *testing.T) {
	con := newApplicationsPlatformTestDB(t)
	if _, err := con.Exec(`INSERT INTO roles (id, name) VALUES (7, 'Tester')`); err != nil {
		t.Fatalf("seed role: %v", err)
	}
	if _, err := con.Exec(`INSERT INTO users (id, username, email, password_hash, role_id) VALUES (7, 'tester', 'tester@example.test', 'x', 7)`); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	repo := NewApplicationRepository(con)
	app, err := repo.CreateApplication(CreateApplicationInput{
		Name: "Secrets Test", Slug: "secrets-test", Runtime: "bash", Entrypoint: "run.sh",
		Files: []byte(`[{"path":"run.sh","content":"echo hi"}]`),
	})
	if err != nil {
		t.Fatalf("create application: %v", err)
	}
	secretRepo := NewApplicationSecretRepository(con)
	if err := secretRepo.SetApplicationSecret(app.ID, "API_TOKEN", "sealed-value"); err != nil {
		t.Fatalf("set secret: %v", err)
	}
	if err := secretRepo.SetApplicationSecret(app.ID, "API_TOKEN", "sealed-value-2"); err != nil {
		t.Fatalf("upsert secret: %v", err)
	}
	secrets, err := secretRepo.GetApplicationSecrets(app.ID)
	if err != nil || secrets["API_TOKEN"] != "sealed-value-2" {
		t.Fatalf("get secrets: %+v err=%v", secrets, err)
	}
	meta, err := secretRepo.ListApplicationSecrets(app.ID)
	if err != nil || len(meta) != 1 || meta[0].Key != "API_TOKEN" {
		t.Fatalf("list secret metadata: %+v err=%v", meta, err)
	}

	instRepo := NewApplicationInstallationRepository(con)
	inst, err := instRepo.CreateInstallation(CreateInstallationInput{
		ApplicationID: app.ID, OwnerID: 7, Name: "prod", NodeID: 3,
		SealedConfig: "sealed", AutoRestart: true, MemoryMB: 512, PIDsLimit: 64,
	})
	if err != nil {
		t.Fatalf("create installation: %v", err)
	}
	if inst.Revision != 1 || !inst.ConfigSealed || !inst.AutoRestart || inst.MemoryMB != 512 {
		t.Fatalf("installation defaults: %+v", inst)
	}
	updated, err := instRepo.UpdateInstallationSettings(inst.ID, UpdateInstallationInput{
		Name: "prod-2", SealedConfig: "sealed-2", NodeID: 4, AutoRestart: false, MemoryMB: 256,
	})
	if err != nil || updated.Revision != 2 || updated.Name != "prod-2" || updated.AutoRestart {
		t.Fatalf("update installation: %+v err=%v", updated, err)
	}
	if err := instRepo.SetInstallationLastRun(inst.ID, 99, "succeeded", ""); err != nil {
		t.Fatalf("set last run: %v", err)
	}
	if err := instRepo.DeleteInstallation(inst.ID); err != nil {
		t.Fatalf("delete installation: %v", err)
	}
	if _, err := instRepo.GetInstallation(inst.ID); err == nil {
		t.Fatal("deleted installation still readable")
	}
}
