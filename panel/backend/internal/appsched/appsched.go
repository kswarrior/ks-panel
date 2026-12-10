// Package appsched evaluates application schedules and turns due entries
// into durable queued runs. It is the application equivalent of the
// automation scheduler: panel-side, minute-accurate (5-field cron), and
// idempotent — a missed tick never double-fires because next_run_at is only
// advanced after the enqueue commits.
package appsched

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/example/kspanel/internal/appexec"
	"github.com/example/kspanel/internal/appspec"
	"github.com/example/kspanel/internal/cron"
	"github.com/example/kspanel/internal/models"
	"github.com/example/kspanel/internal/repository"
	"github.com/example/kspanel/internal/secretbox"
)

const tickInterval = 20 * time.Second

// Start launches the application schedule loop. Safe to call once per panel.
func Start(ctx context.Context) {
	go run(ctx)
}

func run(ctx context.Context) {
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	tick := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			tick++
			if err := sweep(ctx); err != nil {
				log.Printf("appsched: sweep: %v", err)
			}
			if tick%5 == 0 {
				reconcile()
			}
		}
	}
}

func sweep(ctx context.Context) error {
	con, err := repository.OpenDB()
	if err != nil {
		return err
	}
	defer con.Close()
	schedRepo := repository.NewApplicationScheduleRepository(con)
	appRepo := repository.NewApplicationRepository(con)
	instRepo := repository.NewApplicationInstallationRepository(con)
	runRepo := repository.NewApplicationRepository(con)

	now := time.Now().UTC()
	due, err := schedRepo.DueSchedules(now, 100)
	if err != nil {
		return err
	}
	for _, s := range due {
		if err := fire(ctx, schedRepo, appRepo, instRepo, runRepo, s, now); err != nil {
			log.Printf("appsched: schedule %d: %v", s.ID, err)
			_ = schedRepo.UpdateScheduleRun(s.ID, s.LastRunID, "error", err.Error(), s.LastRunAt, s.NextRunAt)
		}
	}
	return nil
}

func fire(ctx context.Context, schedRepo *repository.ApplicationScheduleRepository,
	appRepo *repository.ApplicationRepository, instRepo *repository.ApplicationInstallationRepository,
	runRepo *repository.ApplicationRepository, s models.ApplicationSchedule, now time.Time) error {

	loc, err := appspec.LoadLocation(s.Timezone)
	if err != nil {
		return err
	}
	next, err := nextRun(s, now, loc)
	if err != nil {
		return err
	}
	// Missed-run policy: if the panel was down well past the scheduled
	// instant, skip (advance) instead of firing a stampede on startup.
	if s.MissedPolicy == appspec.MissedSkip && s.NextRunAt != nil && now.Sub(*s.NextRunAt) > 15*time.Minute {
		return schedRepo.UpdateScheduleRun(s.ID, s.LastRunID, "skipped", "missed while panel was offline", s.LastRunAt, next)
	}
	if s.OverlapPolicy == appspec.OverlapSkip {
		active, aerr := schedRepo.HasActiveRun(s.ApplicationID, s.InstallationID)
		if aerr != nil {
			return aerr
		}
		if active {
			return schedRepo.UpdateScheduleRun(s.ID, s.LastRunID, "skipped", "overlap policy skip", s.LastRunAt, next)
		}
	}
	app, err := appRepo.GetApplication(s.ApplicationID)
	if err != nil {
		return err
	}
	if app.DeletedAt != nil {
		_ = schedRepo.SetScheduleEnabled(s.ID, false)
		return errArchived
	}
	overrides := map[string]string{}
	var inst *models.ApplicationInstallation
	if s.InstallationID > 0 {
		inst, err = instRepo.GetInstallation(s.InstallationID)
		if err != nil {
			return err
		}
		if inst.ConfigSealed {
			cfg, oerr := appexec.OpenEnv(inst.ConfigValues)
			if oerr != nil {
				return oerr
			}
			for k, v := range cfg {
				overrides[k] = v
			}
		} else if inst.ConfigValues != "" {
			legacy := map[string]string{}
			if uerr := json.Unmarshal([]byte(inst.ConfigValues), &legacy); uerr != nil {
				return fmt.Errorf("installation config is corrupt")
			}
			for k, v := range legacy {
				overrides[k] = v
			}
		}
	}
	// Catalog-level secrets are part of every scheduled environment.
	secrets, serr := repository.NewApplicationSecretRepository(appRepo.DB()).GetApplicationSecrets(s.ApplicationID)
	if serr != nil {
		return serr
	}
	for k, sealedSecret := range secrets {
		raw, derr := base64.StdEncoding.DecodeString(sealedSecret)
		if derr != nil {
			return fmt.Errorf("secret %q is corrupt", k)
		}
		clear, derr := secretbox.Open(raw)
		if derr != nil {
			return fmt.Errorf("secret %q could not be decrypted", k)
		}
		overrides[k] = string(clear)
	}
	_, cmd, env, err := appexec.BuildRunPayload(app, overrides)
	if err != nil {
		return err
	}
	if len(cmd) > appspec.MaxCommandBytes {
		return fmt.Errorf("command exceeds 64 KiB")
	}
	sealed, err := appexec.SealEnv(env)
	if err != nil {
		return err
	}
	nodeID := s.NodeID
	target := s.Target
	if target == "" {
		target = models.AppRunTargetPanel
	}
	mode := s.ExecMode
	if mode == "" {
		mode = models.AppExecModeHost
	}
	if inst != nil && nodeID == 0 {
		nodeID = inst.NodeID
	}
	owner := s.OwnerID
	run := &models.ApplicationRun{
		ApplicationID:  s.ApplicationID,
		InstallationID: s.InstallationID,
		TriggeredBy:    &owner,
		Target:         target,
		NodeID:         nodeID,
		ExecMode:       mode,
		Workload:       s.Workload,
		TimeoutSec:     appexec.DefaultTimeout,
		Source:         models.AppRunSourceSchedule,
	}
	runID, existed, err := runRepo.EnqueueApplicationRun(repository.EnqueueRunInput{
		Run:            run,
		SealedEnv:      sealed,
		MaxAttempts:    1,
		IdempotencyKey: "schedule:" + strconv.FormatInt(s.ID, 10) + ":" + now.UTC().Format("20060102150405"),
	})
	if err != nil {
		return err
	}
	_ = existed
	enabled := s.Kind != appspec.ScheduleKindOnce
	if !enabled {
		_ = schedRepo.SetScheduleEnabled(s.ID, false)
	}
	lastRun := now
	return schedRepo.UpdateScheduleRun(s.ID, runID, models.AppRunStatusQueued, "", &lastRun, next)
}

var errArchived = &scheduleError{"application is archived"}

type scheduleError struct{ msg string }

func (e *scheduleError) Error() string { return e.msg }

func nextRun(s models.ApplicationSchedule, now time.Time, loc *time.Location) (*time.Time, error) {
	if s.Kind == appspec.ScheduleKindOnce {
		return nil, nil
	}
	if s.CronExpr == "" {
		return nil, &scheduleError{"cron schedule has no expression"}
	}
	n, err := cron.NextIn(s.CronExpr, loc.String(), now)
	if err != nil {
		return nil, err
	}
	if n.IsZero() {
		return nil, nil
	}
	return &n, nil
}

// reconcile copies terminal run statuses back onto schedules so the UI's
// last-status column is real, not just "queued".
func reconcile() {
	con, err := repository.OpenDB()
	if err != nil {
		return
	}
	defer con.Close()
	schedRepo := repository.NewApplicationScheduleRepository(con)
	runRepo := repository.NewApplicationRepository(con)
	schedules, err := schedRepo.ListSchedules(0, 0)
	if err != nil {
		return
	}
	for _, s := range schedules {
		if s.LastRunID <= 0 {
			continue
		}
		run, rerr := runRepo.GetApplicationRun(s.LastRunID)
		if rerr != nil || run == nil {
			continue
		}
		if run.Status == models.AppRunStatusQueued || run.Status == models.AppRunStatusRunning {
			continue
		}
		if run.Status == s.LastStatus && run.Error == s.LastError {
			continue
		}
		_ = schedRepo.UpdateScheduleRun(s.ID, run.ID, run.Status, run.Error, s.LastRunAt, s.NextRunAt)
	}
}
