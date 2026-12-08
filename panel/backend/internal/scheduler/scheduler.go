// Package scheduler runs the panel's automation cron loop. Every minute it
// polls the AutomationRepository for jobs whose next_run_at has passed,
// dials the owning edge's exec-rpc endpoint, and records the run's
// stdout/stderr/exit-code into automation_runs.
//
// The loop is panel-wide (one goroutine owned by `launch`); the runner
// evaluates each job in its own goroutine so a slow edge doesn't block the
// scheduler's next tick. Sub-minute precision is intentionally not
// supported — that's the scheduler's cadence.
package scheduler

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/example/kspanel/internal/api/handlers"
	"github.com/example/kspanel/internal/backup"
	"github.com/example/kspanel/internal/cron"
	"github.com/example/kspanel/internal/edge"
	"github.com/example/kspanel/internal/models"
	"github.com/example/kspanel/internal/modengine"
	"github.com/example/kspanel/internal/repository"
)

// concurrencyLimit controls the maximum number of automation jobs that may
// run simultaneously. This prevents goroutine leaks when thousands of due
// jobs are discovered in a single sweep pass.
var concurrencyLimit = func() int {
	n := runtime.NumCPU()
	if n > 20 {
		return 20
	}
	if n < 1 {
		n = 1
	}
	return n
}()

// semaphore is a simple counting semaphore used to limit concurrent
// goroutines in the scheduler sweep.
type semaphore struct {
	tokens chan struct{}
}

// newSemaphore creates a semaphore with the given number of permits.
func newSemaphore(limit int) *semaphore {
	return &semaphore{tokens: make(chan struct{}, limit)}
}

// acquire blocks until a permit is available, then consumes one. The
// channel capacity IS the permit count: sending blocks once `limit`
// goroutines hold tokens. (The previous select/default version silently
// proceeded when the channel was full, making the limit a no-op.)
func (s *semaphore) acquire() {
	s.tokens <- struct{}{}
}

// release returns a permit to the semaphore.
func (s *semaphore) release() {
	select {
	case <-s.tokens:
		// returned
	default:
	}
}

// workerID identifies this panel process in job locks and run leases so an
// operator can tell which worker owned a recovered run.
var workerID = func() string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "panel"
	}
	return fmt.Sprintf("%s-%d", host, os.Getpid())
}()

// lastRetentionSweep bounds run-history pruning to once per hour instead of
// issuing a DELETE on every minute tick.
var lastRetentionSweep time.Time

// lastAuditRetentionSweep bounds canonical audit_logs pruning to once/hour.
var lastAuditRetentionSweep time.Time

// lastMetricsRetentionSweep bounds metrics-history pruning to once/hour.
var lastMetricsRetentionSweep time.Time

// Start launches the background scheduler loop and returns immediately. The
// loop runs until ctx is cancelled.
func Start(ctx context.Context) {
	ticker := time.NewTicker(60 * time.Second)
	go func() {
		defer ticker.Stop()
		// Fire once on startup so a panel restart immediately re-evaluates
		// any job that was due while the panel was down.
		sweep(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				sweep(ctx)
			}
		}
	}()
}

// sweep loads due jobs and dispatches them with a bounded concurrency
// limit so that a large number of due jobs does not spawn unbounded
// goroutines and exhaust memory or CPU.
func sweep(ctx context.Context) {
	// Mod-declared cron schedules (M12) live in the mod engine's in-memory
	// registry, not in the DB, so they are advanced here on the same minute
	// cadence. Disabled/noop engines return 0.
	if n := modengine.Default().RunDueSchedules(time.Now()); n > 0 {
		log.Printf("mod scheduler: fired %d schedule(s)", n)
	}

	con, err := repository.OpenDB()
	if err != nil {
		log.Println("automation scheduler: open db:", err)
		return
	}
	defer con.Close()

	automationRepo := repository.NewAutomationRepository(con)
	instRepo := repository.NewInstanceRepository(con)
	nodeRepo := repository.NewNodeRepository(con)
	activityRepo := repository.NewActivityRepository(con)

	now := time.Now()
	// Crash recovery first: a run whose worker died must not keep its job
	// locked forever, and its recurring occurrence must be re-armed into the
	// future (never replayed) so a crashed "stop" is not silently re-run.
	if runs, locks, rerr := automationRepo.RecoverExpired(now, "worker lease expired before the run completed"); rerr != nil {
		log.Println("automation scheduler: recover expired:", rerr)
	} else if runs > 0 || locks > 0 {
		log.Printf("automation scheduler: recovered %d stale run(s), cleared %d expired lock(s)", runs, locks)
	}
	// Arm scheduled jobs that have no next_run_at (e.g. rows created around a
	// crash) so they are not invisible until edited.
	if armed, aerr := automationRepo.ArmMissing(now); aerr != nil {
		log.Println("automation scheduler: arm missing:", aerr)
	} else if armed > 0 {
		log.Printf("automation scheduler: armed %d previously-unscheduled job(s)", armed)
	}
	due, err := automationRepo.Due(now)
	if err != nil {
		log.Println("automation scheduler: query due:", err)
		return
	}

	// Use a counting semaphore to limit concurrent job executions.
	// This replaces the unbounded `go func()` pattern so that at most
	// `concurrencyLimit` jobs run simultaneously, preventing memory/CPU
	// exhaustion in large installations.
	sem := newSemaphore(concurrencyLimit)

	// Per-instance run-together gates
	// (shortcuts.automation.max_concurrent_runs, 0 = no extra cap): one
	// instance's burst must not crowd every other instance's jobs out of
	// the global limit. Gates are built from the instances' own config
	// snapshots (one Get per instance with due jobs, not per job).
	gates := map[int64]*semaphore{}
	for i := range due {
		id := due[i].InstanceID
		if _, ok := gates[id]; ok {
			continue
		}
		gates[id] = nil // seen; nil stays nil when uncapped
		if inst, gerr := instRepo.Get(id); gerr == nil && inst != nil {
			if limit := handlers.AutomationConcurrentLimit(inst.Config); limit > 0 {
				gates[id] = newSemaphore(limit)
			}
		}
	}

	var wg sync.WaitGroup
	for i := range due {
		// respect context cancellation
		select {
		case <-ctx.Done():
			wg.Wait()
			return
		default:
		}

		// Acquire BEFORE spawning so both goroutines AND concurrent job
		// executions stay bounded by the limit — a sweep that discovers
		// thousands of due jobs must not spawn thousands of parked
		// goroutines waiting for a token. Global first, then the
		// instance gate (fixed order, so no lock cycle); both return via
		// defer in reverse order.
		sem.acquire()
		gate := gates[due[i].InstanceID]
		if gate != nil {
			gate.acquire()
		}
		wg.Add(1)
		go func(job models.Automation, gate *semaphore) {
			defer wg.Done()
			defer sem.release()
			if gate != nil {
				defer gate.release()
			}
			// Claim only now that a permit exists: a job waiting behind the
			// global/per-instance cap must not burn its lock lease while
			// queued. A failed claim means another worker won the row.
			lease := time.Duration(effectiveJobTimeout(job)+180) * time.Second
			token, ok, cerr := automationRepo.ClaimJob(job.ID, time.Now(), workerID, lease)
			if cerr != nil {
				log.Printf("automation scheduler: claim job #%d: %v", job.ID, cerr)
				return
			}
			if !ok {
				return
			}
			runJob(ctx, job, token, con, instRepo, nodeRepo, automationRepo, activityRepo)
		}(due[i], gate)
	}

	wg.Wait()

	// Run-history retention (settings KV automation_retention_days, default
	// 30). Bounded to once per hour; active runs are never pruned.
	if lastRetentionSweep.IsZero() || time.Since(lastRetentionSweep) > time.Hour {
		lastRetentionSweep = time.Now()
		days := automationRepo.RetentionDays()
		if n, perr := automationRepo.PruneRuns(time.Now().Add(-time.Duration(days) * 24 * time.Hour)); perr != nil {
			log.Println("automation scheduler: prune runs:", perr)
		} else if n > 0 {
			log.Printf("automation scheduler: pruned %d automation run(s) older than %d days", n, days)
		}
	}

	// Canonical audit retention (settings KV audit_retention_days, default 0
	// = keep forever). Bounded to once per hour and batched so a very old
	// installation never takes a giant write lock.
	if lastAuditRetentionSweep.IsZero() || time.Since(lastAuditRetentionSweep) > time.Hour {
		lastAuditRetentionSweep = time.Now()
		if days, derr := activityRepo.RetentionDays(); derr != nil {
			log.Println("audit retention: read setting:", derr)
		} else if days > 0 {
			cutoff := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)
			var pruned int64
			for i := 0; i < 20; i++ {
				n, perr := activityRepo.PruneAudit(cutoff, 5000)
				if perr != nil {
					log.Println("audit retention: prune:", perr)
					break
				}
				pruned += n
				if n < 5000 {
					break
				}
			}
			if pruned > 0 {
				log.Printf("audit retention: pruned %d activity row(s) older than %d days", pruned, days)
			}
		}
	}

	// Per-instance metrics history retention (settings KV
	// monitoring_retention_minutes, default 360 = 6h; 0 = keep forever).
	// Bounded to once per hour and batched so a large install never takes a
	// giant write lock.
	if lastMetricsRetentionSweep.IsZero() || time.Since(lastMetricsRetentionSweep) > time.Hour {
		lastMetricsRetentionSweep = time.Now()
		metricsRepo := repository.NewMetricsHistoryRepository(con)
		if minutes, merr := metricsRepo.RetentionMinutes(); merr != nil {
			log.Println("metrics retention: read setting:", merr)
		} else if minutes > 0 {
			cutoff := time.Now().UTC().Add(-time.Duration(minutes) * time.Minute)
			var pruned int64
			for i := 0; i < 20; i++ {
				n, perr := metricsRepo.Prune(cutoff, 5000)
				if perr != nil {
					log.Println("metrics retention: prune:", perr)
					break
				}
				pruned += n
				if n < 5000 {
					break
				}
			}
			if pruned > 0 {
				log.Printf("metrics retention: pruned %d metrics row(s) older than %d minutes", pruned, minutes)
			}
		}
	}

	// Backup schedules run in the same minute tick, reusing the TriggerRun
	// pattern (resolve owner, fire, record, re-arm). Errors are logged, never
	// fatal to the automation sweep above.
	sweepBackupSchedules(ctx)

	// Tickets + notifications (065): SLA overdue escalation (breach mark +
	// priority step-up + least-loaded reassignment + owner/assignee
	// notification) and the daily digest-mail sweep for digest-mode users.
	// Same best-effort contract as the backup sweep above.
	sweepTickets(ctx)

	// Database integrity verification (daily cron, configurable via
	// settings KV db_verify_cron): PRAGMA quick_check (SQLite) + connection
	// probe + table-count sanity (all engines). Failures write
	// activity_logs + notify admins. Same best-effort contract.
	sweepDatabaseVerify(ctx)

	// Scheduled update windows (068): cron panel + fleet self-updates
	// with a maintenance-window guard (skip + log outside the window).
	// Same best-effort contract as the sweeps above.
	sweepUpdateWindows(ctx)
}

// sweepBackupSchedules fires due backup_schedules rows: kind='db' runs a
// VACUUM INTO (or native dump) + retention prune + optional S3 push;
// kind='snapshot' dials the owning edge's snapshot-create + records the
// row + prunes old snapshots per the schedule's retention.
func sweepBackupSchedules(ctx context.Context) {
	con, err := repository.OpenDB()
	if err != nil {
		log.Println("backup scheduler: open db:", err)
		return
	}
	defer con.Close()
	schedRepo := repository.NewBackupScheduleRepository(con)
	due, err := schedRepo.Due(time.Now())
	if err != nil {
		log.Println("backup scheduler: query due:", err)
		return
	}
	for _, s := range due {
		select {
		case <-ctx.Done():
			return
		default:
		}
		switch s.Kind {
		case "db":
			runDBBackupSchedule(schedRepo, s)
		case "snapshot":
			runSnapshotSchedule(ctx, schedRepo, s)
		default:
			_ = schedRepo.MarkRan(s.ID, time.Time{})
		}
	}
}

func sanitizeScheduleName(name string) string {
	out := make([]rune, 0, len(name))
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z',
			r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9',
			r == '-', r == '_':
			out = append(out, r)
		default:
			out = append(out, '_')
		}
	}
	s := string(out)
	if s == "" {
		return "scheduled"
	}
	if len(s) > 32 {
		s = s[:32]
	}
	return s
}

func nextBackupRun(schedule string) time.Time {
	if schedule == "" {
		return time.Time{}
	}
	now := time.Now()
	sched, err := cron.Parse(schedule)
	if err != nil {
		// Corrupt row that slipped past API validation: park far in the
		// future instead of zero — MarkRan persists zero as year-1, which
		// Due matches on every tick (per-minute refire loop). Mirrors nextRun.
		return now.AddDate(100, 0, 0)
	}
	if n := sched.Next(now); !n.IsZero() {
		return n
	}
	// Parses but never occurs (e.g. Feb 30): same fail-closed parking.
	return now.AddDate(100, 0, 0)
}

func loadS3ForScheduler() (backup.S3Config, error) {
	con, err := repository.OpenDB()
	if err != nil {
		return backup.S3Config{}, err
	}
	defer con.Close()
	ep, bucket, region, prefix, access, secret, err := repository.NewS3ConfigRepository(con).GetClear()
	if err != nil {
		return backup.S3Config{}, err
	}
	return backup.S3Config{Endpoint: ep, Bucket: bucket, Region: region, Prefix: prefix, AccessKey: access, SecretKey: secret}, nil
}

func runDBBackupSchedule(schedRepo *repository.BackupScheduleRepository, s repository.BackupSchedule) {
	// Separate OpenDB for the backup itself so the schedule row's conn
	// lifetime doesn't pin the VACUUM lock.
	b, err := backup.CreateWithOptions("scheduled-"+sanitizeScheduleName(s.Name), s.Compression)
	if err != nil {
		log.Printf("backup scheduler: db schedule #%d create failed: %v", s.ID, err)
		_ = schedRepo.MarkRan(s.ID, nextBackupRun(s.Cron))
		return
	}
	if removed, perr := backup.Prune(s.KeepLastN, s.MaxAgeDays); perr != nil {
		log.Printf("backup scheduler: db schedule #%d prune failed: %v", s.ID, perr)
	} else if len(removed) > 0 {
		log.Printf("backup scheduler: db schedule #%d pruned %d backups", s.ID, len(removed))
	}
	if s.S3Push {
		if cfg, serr := loadS3ForScheduler(); serr == nil {
			// Push the backup this tick just created, not List()[0]:
			// a concurrent manual/scheduled create between Create and
			// List could otherwise push a different file under this
			// schedule's retention/marker accounting.
			_ = backup.S3Push(cfg, b.Path)
		} else {
			log.Printf("backup scheduler: db schedule #%d s3 push skipped (remote not configured)", s.ID)
		}
	}
	_ = schedRepo.MarkRan(s.ID, nextBackupRun(s.Cron))
}

func runSnapshotSchedule(ctx context.Context, schedRepo *repository.BackupScheduleRepository, s repository.BackupSchedule) {
	if s.InstanceID == nil || *s.InstanceID <= 0 {
		_ = schedRepo.MarkRan(s.ID, nextBackupRun(s.Cron))
		return
	}
	// Fresh handles (don't reuse the sweep conn across edge dials).
	dbCon, err := repository.OpenDB()
	if err != nil {
		_ = schedRepo.MarkRan(s.ID, nextBackupRun(s.Cron))
		return
	}
	defer dbCon.Close()
	instRepo := repository.NewInstanceRepository(dbCon)
	nodeRepo := repository.NewNodeRepository(dbCon)
	inst, err := instRepo.Get(*s.InstanceID)
	if err != nil {
		_ = schedRepo.MarkRan(s.ID, nextBackupRun(s.Cron))
		return
	}
	node, err := nodeRepo.GetNode(inst.NodeID)
	if err != nil {
		_ = schedRepo.MarkRan(s.ID, nextBackupRun(s.Cron))
		return
	}
	token, err := nodeRepo.PlainToken(inst.NodeID)
	if err != nil || token == "" {
		_ = schedRepo.MarkRan(s.ID, nextBackupRun(s.Cron))
		return
	}
	name := inst.ExternalID
	if name == "" {
		name = inst.Name
	}
	snapName := fmt.Sprintf("%s-%s", sanitizeScheduleName(s.Name), time.Now().UTC().Format("20060102-150405"))
	ec := edge.NewWithTimeout(*node, token, 90*time.Second)
	resp, execErr := ec.Snapshot(edge.SnapshotRequest{
		Kind: inst.Kind, Name: name, Action: "create", SnapName: snapName,
	})
	if execErr != nil {
		log.Printf("backup scheduler: snapshot schedule #%d edge failed: %v", s.ID, execErr)
		_ = schedRepo.MarkRan(s.ID, nextBackupRun(s.Cron))
		return
	}
	_, _ = repository.NewSnapshotRepository(dbCon).Create(models.InstanceSnapshot{
		InstanceID: inst.ID, Name: snapName, ExternalRef: resp.ExternalRef, SizeBytes: resp.SizeBytes,
		Note: "scheduled",
	})
	meta, _ := json.Marshal(map[string]any{
		"schema": 1, "trigger": "schedule", "schedule_id": s.ID,
		"snapshot": snapName, "ref": resp.ExternalRef,
	})
	iid := inst.ID
	_, _ = repository.NewActivityRepository(dbCon).Create(repository.ActivityInput{
		Category: models.ActivityCategoryInstance,
		Action:   "snapshot.create",
		TargetID: &iid,
		Message:  fmt.Sprintf("scheduled snapshot %q (ref=%s)", snapName, resp.ExternalRef),
		Source:   models.ActivitySourceAutomation,
		Metadata: string(meta),
	})
	pruneSnapshots(dbCon, ec, inst, s.KeepLastN, s.MaxAgeDays)
	_ = schedRepo.MarkRan(s.ID, nextBackupRun(s.Cron))
}

// pruneSnapshots keeps the newest keepLastN rows + drops rows older than
// maxAgeDays, deleting edge-side snapshots best-effort.
func pruneSnapshots(dbCon *sql.DB, ec *edge.Client, inst *models.Instance, keepLastN, maxAgeDays int) {
	if keepLastN <= 0 && maxAgeDays <= 0 {
		return
	}
	// Use the snapshot repo list (newest-first) then delete the tail.
	snaps, err := repository.NewSnapshotRepository(dbCon).List(inst.ID)
	if err != nil {
		return
	}
	now := time.Now().UTC()
	for i, sn := range snaps {
		overCount := keepLastN > 0 && i >= keepLastN
		overAge := maxAgeDays > 0 && now.Sub(sn.CreatedAt.UTC()) > time.Duration(maxAgeDays)*24*time.Hour
		if !overCount && !overAge {
			continue
		}
		workload := inst.ExternalID
		if workload == "" {
			workload = inst.Name
		}
		_, _ = ec.Snapshot(edge.SnapshotRequest{Kind: inst.Kind, Name: workload, Action: "delete", SnapName: sn.Name})
		_ = repository.NewSnapshotRepository(dbCon).Delete(inst.ID, sn.Name)
	}
}

// effectiveJobTimeout is the per-run ceiling used for the claim lease and
// the overall attempt watchdog. It mirrors the executor's
// min(job timeout, template max) without importing handlers internals.
func effectiveJobTimeout(job models.Automation) int {
	to := job.TimeoutSec
	if to <= 0 {
		to = 300
	}
	if to < 1 {
		to = 1
	}
	return to
}

// runJob executes a single claimed automation job. The run row is created
// before the first task so a panel crash leaves an honest "running" row that
// RecoverExpired can close out. Whole-job retries advance the same row.
func runJob(ctx context.Context, job models.Automation, lockToken string, dbCon *sql.DB,
	instRepo *repository.InstanceRepository, nodeRepo *repository.NodeRepository,
	automationRepo *repository.AutomationRepository, activityRepo *repository.ActivityRepository,
) {
	// The claim is always released: success, failure, denial or cancellation.
	defer func() { _ = automationRepo.ReleaseLock(job.ID, lockToken) }()

	rearm := func() {
		// Re-read before re-arming: the operator may have edited, paused or
		// disabled the job while this run was in flight, and the stale
		// snapshot's cron must not overwrite the new next_run_at.
		fresh, err := automationRepo.Get(job.ID)
		if err != nil || fresh == nil {
			return
		}
		_ = automationRepo.MarkRan(job.ID, repository.NextDue(fresh.Schedule, fresh.Timezone, time.Now()))
	}
	failRun := func(command, msg string) {
		id, cerr := automationRepo.CreateRun(repository.RunCreateInput{
			JobID: job.ID, InstanceID: job.InstanceID, Trigger: string(models.AutomationTriggerSchedule),
			Command: command, Status: models.AutomationRunFailed, Attempt: 1, MaxAttempts: 1,
			ScheduledFor: job.NextRunAt, WorkerID: workerID,
		})
		if cerr != nil {
			log.Printf("automation scheduler: create failed run for job #%d: %v", job.ID, cerr)
			return
		}
		_ = automationRepo.FinishRun(id, repository.RunFinishInput{
			Status: models.AutomationRunFailed, ExitCode: -1, Error: msg,
		})
	}

	// Respect shutdown before touching DB or dialing edge.
	select {
	case <-ctx.Done():
		return
	default:
	}

	inst, err := instRepo.Get(job.InstanceID)
	if err != nil {
		failRun(job.Command, "instance not found")
		rearm()
		return
	}
	if suspended, _, serr := instRepo.IsInstanceSuspended(job.InstanceID); serr != nil || suspended {
		log.Printf("automation scheduler: skipping job #%d for suspended instance #%d", job.ID, job.InstanceID)
		rearm()
		return
	}
	node, err := nodeRepo.GetNode(inst.NodeID)
	if err != nil {
		failRun(job.Command, "node not found")
		rearm()
		return
	}
	token, err := nodeRepo.PlainToken(inst.NodeID)
	if err != nil || token == "" {
		failRun(job.Command, "node has no edge token")
		rearm()
		return
	}

	// Overlap policy: skip is the default; allow permits a second execution
	// while the previous one is still leased.
	if models.NormalizeAutomationOverlap(job.OverlapPolicy) != models.AutomationOverlapAllow {
		active, aerr := automationRepo.ActiveRunExists(job.ID, time.Now())
		if aerr == nil && active {
			id, cerr := automationRepo.CreateRun(repository.RunCreateInput{
				JobID: job.ID, InstanceID: job.InstanceID, Trigger: string(models.AutomationTriggerSchedule),
				Command: job.Command, Status: models.AutomationRunSkipped, Attempt: 1, MaxAttempts: 1,
				ScheduledFor: job.NextRunAt, WorkerID: workerID,
			})
			if cerr == nil {
				_ = automationRepo.FinishRun(id, repository.RunFinishInput{
					Status: models.AutomationRunSkipped, ExitCode: 0,
					Error: "skipped: previous run of this job is still active (overlap_policy=skip)",
				})
			}
			rearm()
			return
		}
	}

	runID, err := automationRepo.CreateRun(repository.RunCreateInput{
		JobID: job.ID, InstanceID: job.InstanceID, Trigger: string(models.AutomationTriggerSchedule),
		Command: job.Command, Status: models.AutomationRunRunning, Attempt: 1,
		MaxAttempts:  1 + maxInt(job.MaxRetries, 0),
		ScheduledFor: job.NextRunAt, WorkerID: workerID,
		LeaseUntil: timePtr(time.Now().Add(3 * time.Minute)),
	})
	if err != nil {
		log.Printf("automation scheduler: create run for job #%d: %v", job.ID, err)
		rearm()
		return
	}

	// A user cancel aborts the in-flight edge call at the next context
	// checkpoint and stops the plan between tasks.
	jobCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-jobCtx.Done():
				return
			case <-ticker.C:
				if automationRepo.CancelRequested(runID) {
					cancel()
					return
				}
			}
		}
	}()
	defer func() {
		cancel()
		<-watchDone
	}()

	// Lease renewal keeps the run and job from being recovered mid-execution.
	renewDone := make(chan struct{})
	go func() {
		defer close(renewDone)
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-jobCtx.Done():
				return
			case <-ticker.C:
				_ = automationRepo.RenewLock(job.ID, lockToken, time.Now().Add(time.Duration(effectiveJobTimeout(job)+180)*time.Second))
				_ = automationRepo.TouchRunLease(runID, 90*time.Second)
			}
		}
	}()
	defer func() {
		cancel()
		<-renewDone
	}()

	maxAttempts := 1 + maxInt(job.MaxRetries, 0)
	var (
		taskMu      sync.Mutex
		tasks       []models.AutomationTaskResult
		lastRes     handlers.AutomationFireResult
		combined    []string
		runStart    = time.Now()
		attemptNo   = 1
		attemptsRun = 1
	)
	onTask := func(task models.AutomationTaskResult) {
		taskMu.Lock()
		tasks = append(tasks, task)
		snapshot := append([]models.AutomationTaskResult(nil), tasks...)
		taskMu.Unlock()
		_ = automationRepo.UpdateRunProgress(runID, snapshot)
	}

	var fireErr error
	for attemptNo = 1; attemptNo <= maxAttempts; attemptNo++ {
		taskMu.Lock()
		tasks = nil
		taskMu.Unlock()
		if attemptNo > 1 {
			_ = automationRepo.UpdateRunAttempt(runID, attemptNo, 90*time.Second)
			wait := time.Duration(job.RetryDelaySec) * time.Second
			if !sleepUntilCancelled(jobCtx, wait, func() bool { return automationRepo.CancelRequested(runID) }) {
				break
			}
		}
		started := time.Now()
		res, derr := handlers.FireAutomationJob(handlers.AutomationFireCtx{
			Ctx: jobCtx, Con: dbCon, Inst: inst, Node: node, Token: token, Job: job, Actor: "system",
			RunID: runID, Cancelled: func() bool { return automationRepo.CancelRequested(runID) },
			OnTask: onTask,
		})
		finished := time.Now()
		attemptsRun = attemptNo
		lastRes = res
		fireErr = derr
		line := fmt.Sprintf("-- attempt %d/%d: exit=%d, %dms", attemptNo, maxAttempts, res.ExitCode, finished.Sub(started).Milliseconds())
		if res.Error != "" {
			line += " (" + res.Error + ")"
		}
		combined = append(combined, line)
		if res.Stdout != "" {
			combined = append(combined, res.Stdout)
		}
		if derr != nil {
			break
		}
		if res.ExitCode == 0 && res.Error == "" {
			break
		}
		// The next iteration performs the retry delay before firing; a wait
		// here as well would double the configured RetryDelaySec budget.
	}

	finished := time.Now()
	status := models.AutomationRunSuccess
	if fireErr != nil {
		status = models.AutomationRunSkipped
	} else if automationRepo.CancelRequested(runID) || jobCtx.Err() != nil {
		status = models.AutomationRunCancelled
	} else if lastRes.ExitCode != 0 || lastRes.Error != "" {
		status = models.AutomationRunFailed
	}
	errMsg := lastRes.Error
	if fireErr != nil {
		errMsg = fireErr.Error()
	}
	if status == models.AutomationRunCancelled {
		errMsg = "run cancelled"
	}
	taskMu.Lock()
	finalTasks := append([]models.AutomationTaskResult(nil), tasks...)
	taskMu.Unlock()
	_ = automationRepo.FinishRun(runID, repository.RunFinishInput{
		Status: status, Stdout: truncate(strings.Join(combined, "\n"), 64*1024),
		Stderr: truncate(lastRes.Stderr, 64*1024), ExitCode: lastRes.ExitCode,
		DurationMS: finished.Sub(runStart).Milliseconds(), Error: errMsg,
		Steps: finalTasks, Attempt: attemptsRun,
	})

	if fireErr != nil {
		// Template controls refuse the job: keep the row as skipped, log the
		// reason, and re-arm so it cannot hot-loop every minute.
		log.Printf("automation scheduler: skipping job #%d for instance #%d (%v)", job.ID, job.InstanceID, fireErr)
		rearm()
		return
	}

	meta, _ := json.Marshal(map[string]any{
		"schema": 1, "trigger": "schedule", "job_id": job.ID, "run_id": runID,
		"status": status, "exit_code": lastRes.ExitCode,
		"attempt": attemptsRun, "max_attempts": maxAttempts,
		"duration_ms": finished.Sub(runStart).Milliseconds(),
	})
	id := job.InstanceID
	_, _ = activityRepo.Create(repository.ActivityInput{
		Category: models.ActivityCategoryInstance,
		Action:   "automation.run",
		TargetID: &id,
		Message: fmt.Sprintf("scheduled job %q fired (status=%s, exit=%d, attempt=%d/%d, %dms)",
			job.Name, status, lastRes.ExitCode, attemptsRun, maxAttempts, finished.Sub(runStart).Milliseconds()),
		Source:   models.ActivitySourceAutomation,
		Metadata: string(meta),
	})

	// Re-arm next_run_at from the current row (not the claim snapshot) so an
	// edit made during the run chooses the schedule that wins.
	if fresh, ferr := automationRepo.Get(job.ID); ferr == nil && fresh != nil {
		_ = automationRepo.MarkRan(job.ID, repository.NextDue(fresh.Schedule, fresh.Timezone, finished))
	}
}

func timePtr(t time.Time) *time.Time { return &t }

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// sleepUntilCancelled waits for d, returning false when ctx/cancelled ends.
func sleepUntilCancelled(ctx context.Context, d time.Duration, cancelled func() bool) bool {
	if d <= 0 {
		return ctx.Err() == nil && !cancelled()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-timer.C:
			return !cancelled()
		case <-tick.C:
			if cancelled() {
				return false
			}
		}
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "\n…(truncated)"
}
