package appexec

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/example/kspanel/internal/models"
	"github.com/example/kspanel/internal/repository"
)

// Worker claim/lease tuning. The lease is renewed while a run executes; a
// crashed panel loses the lease and another worker requeues the row.
const (
	claimLease     = 2 * time.Minute
	claimInterval  = 2 * time.Second
	recoveryPeriod = 30 * time.Second
)

// Worker executes the durable application run queue.
type Worker struct {
	DB          *sql.DB
	ID          string
	Concurrency int
	Batch       int
}

// Start launches the queue worker and its lease-recovery loop on ctx. It is
// idempotent per process (launch calls it once).
func Start(ctx context.Context) {
	con, err := repository.OpenDB()
	if err != nil {
		log.Printf("appexec: queue worker disabled: %v", err)
		return
	}
	w := &Worker{DB: con, ID: workerID()}
	go w.Run(ctx)
}

func workerID() string {
	host, _ := os.Hostname()
	if host == "" {
		host = "panel"
	}
	return fmt.Sprintf("%s-%d-%d", host, os.Getpid(), time.Now().UnixNano())
}

// Run is the main worker loop. It claims due runs, executes each in its own
// goroutine under a concurrency cap, and periodically recovers expired
// leases. It exits when ctx is cancelled.
func (w *Worker) Run(ctx context.Context) {
	if w.DB == nil {
		return
	}
	if w.ID == "" {
		w.ID = workerID()
	}
	if w.Concurrency <= 0 {
		w.Concurrency = 4
	}
	if w.Batch <= 0 {
		w.Batch = w.Concurrency * 2
	}
	sem := make(chan struct{}, w.Concurrency)
	repo := repository.NewApplicationRepository(w.DB)

	recoverOnce := func() {
		if n, err := repo.RecoverExpiredRuns(time.Now()); err != nil {
			log.Printf("appexec: recover expired runs: %v", err)
		} else if n > 0 {
			log.Printf("appexec: recovered %d expired run(s)", n)
		}
	}
	recoverOnce()
	recovery := time.NewTicker(recoveryPeriod)
	defer recovery.Stop()

	ticker := time.NewTicker(claimInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-recovery.C:
			recoverOnce()
		case <-ticker.C:
			runs, err := repo.ClaimQueuedRuns(w.ID, w.Batch, claimLease, time.Now())
			if err != nil {
				log.Printf("appexec: claim runs: %v", err)
				continue
			}
			for i := range runs {
				run := runs[i]
				select {
				case <-ctx.Done():
					return
				case sem <- struct{}{}:
				}
				go func() {
					defer func() { <-sem }()
					w.process(ctx, run)
				}()
			}
		}
	}
}

func (w *Worker) process(ctx context.Context, run models.ApplicationRun) {
	repo := repository.NewApplicationRepository(w.DB)
	app, err := repo.GetApplication(run.ApplicationID)
	if err != nil || app == nil {
		w.finish(repo, run, Result{Err: fmt.Errorf("application not found")}, nil)
		return
	}
	if app.DeletedAt != nil {
		w.finish(repo, run, Result{Err: fmt.Errorf("application was archived before execution")}, nil)
		return
	}
	env, err := OpenEnv(run.SealedEnv)
	if err != nil {
		w.finish(repo, run, Result{Err: err}, nil)
		return
	}
	files, cmd, finalEnv, err := BuildRunPayload(app, env)
	if err != nil {
		w.finish(repo, run, Result{Err: err}, nil)
		return
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	leaseDone := make(chan struct{})
	go func() {
		tick := time.NewTicker(claimLease / 3)
		defer tick.Stop()
		for {
			select {
			case <-leaseDone:
				return
			case <-runCtx.Done():
				return
			case <-tick.C:
				if err := repo.RenewRunLease(run.ID, w.ID, claimLease); err != nil {
					log.Printf("appexec: renew lease for run %d: %v", run.ID, err)
				}
			}
		}
	}()

	exec := &Executor{DB: w.DB}
	res := exec.Execute(runCtx, &run, app, finalEnv, files, cmd)
	close(leaseDone)
	w.finish(repo, run, res, app)
}

// finish persists the terminal outcome or requeues retryable infrastructure
// failures. Cancellation always wins over the raw error.
func (w *Worker) finish(repo *repository.ApplicationRepository, run models.ApplicationRun, res Result, app *models.Application) {
	status := models.AppRunStatusSucceeded
	runErr := ""
	if res.Cancelled {
		status = models.AppRunStatusCancelled
		runErr = "cancelled by user"
	} else if res.Err != nil {
		status = models.AppRunStatusError
		runErr = res.Err.Error()
	} else if res.ExitCode != 0 {
		status = models.AppRunStatusFailed
	}

	if status == models.AppRunStatusError && !res.Cancelled {
		retried, err := repo.RequeueRun(run.ID, w.ID, status, runErr, RetryDelay(run.Attempt))
		if err != nil {
			log.Printf("appexec: requeue run %d: %v", run.ID, err)
		} else if retried {
			log.Printf("appexec: run %d failed (attempt %d/%d), retrying: %s", run.ID, run.Attempt, run.MaxAttempts, runErr)
			return
		}
	}
	if err := repo.CompleteApplicationRun(run.ID, status, res.ExitCode,
		TruncateOutput(res.Stdout), TruncateOutput(res.Stderr), runErr, res.NodeID, res.NodeName); err != nil {
		log.Printf("appexec: complete run %d: %v", run.ID, err)
	}
	if run.InstallationID > 0 {
		instRepo := repository.NewApplicationInstallationRepository(repo.DB())
		lastErr := runErr
		if status == models.AppRunStatusSucceeded {
			lastErr = ""
		}
		_ = instRepo.SetInstallationLastRun(run.InstallationID, run.ID, status, lastErr)
	}
	// Schedule metadata (last_run_id/status) is written by the scheduler
	// loop when it observes the completed run; interactive activity is
	// recorded by the HTTP handler.
}

func finishRunDB(repo *repository.ApplicationRepository) *sql.DB { return repo.DB() }
