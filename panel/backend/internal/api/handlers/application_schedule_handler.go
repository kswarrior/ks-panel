package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/example/kspanel/internal/appspec"
	"github.com/example/kspanel/internal/cron"
	"github.com/example/kspanel/internal/models"
	"github.com/example/kspanel/internal/repository"
	"github.com/go-chi/chi/v5"
)

// Application schedules are durable run definitions evaluated by the
// panel-side appsched loop. CRUD lives here; the loop owns firing.

type appScheduleDTO struct {
	InstallationID int64  `json:"installation_id"`
	Name           string `json:"name"`
	Kind           string `json:"kind"`
	CronExpr       string `json:"cron_expr"`
	RunAt          string `json:"run_at"`
	Timezone       string `json:"timezone"`
	Target         string `json:"target"`
	NodeID         int64  `json:"node_id"`
	ExecMode       string `json:"exec_mode"`
	Workload       string `json:"workload"`
	Enabled        *bool  `json:"enabled"`
	OverlapPolicy  string `json:"overlap_policy"`
	MissedPolicy   string `json:"missed_policy"`
}

type scheduleInput struct {
	Name          string
	Kind          string
	CronExpr      string
	RunAt         *time.Time
	Timezone      string
	Target        string
	NodeID        int64
	ExecMode      string
	Workload      string
	Enabled       bool
	OverlapPolicy string
	MissedPolicy  string
	NextRunAt     *time.Time
}

func normalizeScheduleDTO(dto appScheduleDTO, existing *models.ApplicationSchedule) (scheduleInput, error) {
	out := scheduleInput{}
	if existing != nil {
		out.Name = existing.Name
		out.Kind = existing.Kind
		out.CronExpr = existing.CronExpr
		out.RunAt = existing.RunAt
		out.Timezone = existing.Timezone
		out.Target = existing.Target
		out.NodeID = existing.NodeID
		out.ExecMode = existing.ExecMode
		out.Workload = existing.Workload
		out.Enabled = existing.Enabled
		out.OverlapPolicy = existing.OverlapPolicy
		out.MissedPolicy = existing.MissedPolicy
	}
	if n := strings.TrimSpace(dto.Name); n != "" {
		out.Name = n
	}
	if len(out.Name) > 128 {
		return out, fmt.Errorf("name too long (max 128 chars)")
	}
	if out.Name == "" {
		out.Name = "schedule"
	}
	kind, err := appspec.NormalizeScheduleKind(firstNonEmpty(dto.Kind, out.Kind))
	if err != nil {
		return out, err
	}
	out.Kind = kind
	if kind == appspec.ScheduleKindCron {
		expr := strings.TrimSpace(dto.CronExpr)
		if expr == "" {
			expr = out.CronExpr
		}
		if expr == "" {
			return out, fmt.Errorf("cron_expr is required for cron schedules")
		}
		out.CronExpr = expr
		out.RunAt = nil
	} else {
		raw := strings.TrimSpace(dto.RunAt)
		if raw == "" && out.RunAt != nil {
			raw = out.RunAt.Format(time.RFC3339)
		}
		if raw == "" {
			return out, fmt.Errorf("run_at is required for once schedules")
		}
		when, perr := time.Parse(time.RFC3339, raw)
		if perr != nil {
			return out, fmt.Errorf("run_at must be RFC3339")
		}
		out.RunAt = &when
		out.CronExpr = ""
	}
	tz := strings.TrimSpace(dto.Timezone)
	if tz == "" {
		tz = out.Timezone
	}
	loc, err := appspec.LoadLocation(tz)
	if err != nil {
		return out, err
	}
	out.Timezone = loc.String()
	target := firstNonEmpty(dto.Target, out.Target, models.AppRunTargetPanel)
	if target != models.AppRunTargetNode && target != models.AppRunTargetPanel {
		return out, fmt.Errorf("target must be node or panel")
	}
	out.Target = target
	mode, merr := appspec.NormalizeExecMode(firstNonEmpty(dto.ExecMode, out.ExecMode, models.AppExecModeHost))
	if merr != nil {
		return out, merr
	}
	out.ExecMode = mode
	workload := strings.TrimSpace(dto.Workload)
	if workload == "" {
		workload = out.Workload
	}
	if mode != models.AppExecModeHost && workload == "" {
		return out, fmt.Errorf("workload is required for container/VM exec modes")
	}
	out.Workload = workload
	if dto.NodeID > 0 {
		out.NodeID = dto.NodeID
	}
	if target == models.AppRunTargetNode && out.NodeID <= 0 {
		return out, fmt.Errorf("node_id is required when target is node")
	}
	overlap, err := appspec.NormalizeOverlap(firstNonEmpty(dto.OverlapPolicy, out.OverlapPolicy))
	if err != nil {
		return out, err
	}
	out.OverlapPolicy = overlap
	missed, err := appspec.NormalizeMissed(firstNonEmpty(dto.MissedPolicy, out.MissedPolicy))
	if err != nil {
		return out, err
	}
	out.MissedPolicy = missed
	if dto.Enabled != nil {
		out.Enabled = *dto.Enabled
	} else if existing == nil {
		out.Enabled = true
	}
	now := time.Now().In(loc)
	var next *time.Time
	if kind == appspec.ScheduleKindCron {
		n, cerr := cron.NextIn(out.CronExpr, loc.String(), now)
		if cerr != nil {
			return out, fmt.Errorf("cron_expr: %w", cerr)
		}
		next = &n
	} else if out.RunAt != nil {
		when := out.RunAt.In(loc)
		if !when.After(now) && (existing == nil || existing.RunAt == nil || existing.RunAt.Before(now)) {
			return out, fmt.Errorf("run_at must be in the future")
		}
		next = &when
	}
	out.NextRunAt = next
	return out, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// ListApplicationSchedulesHandler serves GET /api/applications/{id}/schedules.
func ListApplicationSchedulesHandler(w http.ResponseWriter, r *http.Request) {
	appID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	appRepo, closeFn := openAppRepo()
	if appRepo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()
	app, err := appRepo.GetApplication(appID)
	if err != nil {
		http.Error(w, "application not found", http.StatusNotFound)
		return
	}
	access := loadAppAccess(r)
	if err := access.checkApp(app); err != nil {
		writeAppAccessError(w, err)
		return
	}
	var ownerID int64
	if !access.all {
		ownerID = access.uid
	}
	schedRepo := repository.NewApplicationScheduleRepository(appRepo.DB())
	items, err := schedRepo.ListSchedules(appID, ownerID)
	if err != nil {
		log.Println("ListSchedules error:", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, items)
}

// CreateApplicationScheduleHandler serves POST /api/applications/{id}/schedules.
func CreateApplicationScheduleHandler(w http.ResponseWriter, r *http.Request) {
	uid, err := UserIDFromContext(r)
	if err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	appID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	var dto appScheduleDTO
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&dto); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	appRepo, closeFn := openAppRepo()
	if appRepo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()
	app, err := appRepo.GetApplication(appID)
	if err != nil {
		http.Error(w, "application not found", http.StatusNotFound)
		return
	}
	if err := loadAppAccess(r).checkApp(app); err != nil {
		writeAppAccessError(w, err)
		return
	}
	if app.DeletedAt != nil || !app.Active {
		http.Error(w, "application must be active and not archived", http.StatusConflict)
		return
	}
	in, err := normalizeScheduleDTO(dto, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	installID := dto.InstallationID
	if installID > 0 {
		instRepo := repository.NewApplicationInstallationRepository(appRepo.DB())
		inst, ierr := instRepo.GetInstallation(installID)
		if ierr != nil || inst.ApplicationID != appID {
			http.Error(w, "installation not found for this application", http.StatusNotFound)
			return
		}
		if err := loadAppAccess(r).checkOwner(inst.OwnerID); err != nil {
			writeAppAccessError(w, err)
			return
		}
		if in.NodeID == 0 {
			in.NodeID = inst.NodeID
		}
	}
	granted, gerr := effectiveGrantedCapabilities(appRepo, appID)
	if gerr != nil {
		log.Println("capability check error:", gerr)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	if err := enforceRunCapabilities(r, appRepo, appID, in.ExecMode, uid, granted); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	schedRepo := repository.NewApplicationScheduleRepository(appRepo.DB())
	sched, err := schedRepo.CreateSchedule(repository.CreateScheduleInput{
		ApplicationID:  appID,
		InstallationID: installID,
		OwnerID:        uid,
		Name:           in.Name,
		Kind:           in.Kind,
		CronExpr:       in.CronExpr,
		RunAt:          in.RunAt,
		Timezone:       in.Timezone,
		Target:         in.Target,
		NodeID:         in.NodeID,
		ExecMode:       in.ExecMode,
		Workload:       in.Workload,
		Enabled:        in.Enabled,
		OverlapPolicy:  in.OverlapPolicy,
		MissedPolicy:   in.MissedPolicy,
		NextRunAt:      in.NextRunAt,
	})
	if err != nil {
		log.Println("CreateSchedule error:", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	RecordActivity(r, repository.ActivityInput{
		Category:    models.ActivityCategoryMod,
		Action:      "schedule",
		TargetID:    &app.ID,
		TargetLabel: app.Name,
		Message:     fmt.Sprintf("created %s schedule %q (#%d) for application %q", sched.Kind, sched.Name, sched.ID, app.Name),
	})
	writeJSONStatus(w, http.StatusCreated, sched)
}

// loadSchedule resolves a schedule + its application and enforces ownership.
func loadSchedule(w http.ResponseWriter, r *http.Request) (*repository.ApplicationScheduleRepository, *models.ApplicationSchedule, *models.Application, func(), bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "scheduleID"), 10, 64)
	if err != nil {
		http.Error(w, "invalid schedule id", http.StatusBadRequest)
		return nil, nil, nil, func() {}, false
	}
	appRepo, closeFn := openAppRepo()
	if appRepo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return nil, nil, nil, func() {}, false
	}
	schedRepo := repository.NewApplicationScheduleRepository(appRepo.DB())
	sched, err := schedRepo.GetSchedule(id)
	if err != nil {
		closeFn()
		http.Error(w, "schedule not found", http.StatusNotFound)
		return nil, nil, nil, func() {}, false
	}
	app, err := appRepo.GetApplication(sched.ApplicationID)
	if err != nil {
		closeFn()
		http.Error(w, "application not found", http.StatusNotFound)
		return nil, nil, nil, func() {}, false
	}
	access := loadAppAccess(r)
	if err := access.checkApp(app); err != nil {
		closeFn()
		writeAppAccessError(w, err)
		return nil, nil, nil, func() {}, false
	}
	if err := access.checkOwner(sched.OwnerID); err != nil {
		closeFn()
		writeAppAccessError(w, err)
		return nil, nil, nil, func() {}, false
	}
	return schedRepo, sched, app, closeFn, true
}

// UpdateApplicationScheduleHandler serves PUT /api/applications/schedules/{scheduleID}.
func UpdateApplicationScheduleHandler(w http.ResponseWriter, r *http.Request) {
	schedRepo, sched, app, closeFn, ok := loadSchedule(w, r)
	if !ok {
		return
	}
	defer closeFn()
	var dto appScheduleDTO
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&dto); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	in, err := normalizeScheduleDTO(dto, sched)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	uid, _ := UserIDFromContext(r)
	granted, gerr := effectiveGrantedCapabilities(repository.NewApplicationRepository(schedRepo.DB()), app.ID)
	if gerr != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	if err := enforceRunCapabilities(r, nil, app.ID, in.ExecMode, uid, granted); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	updated, err := schedRepo.UpdateSchedule(sched.ID, repository.UpdateScheduleInput{
		Name:          in.Name,
		Kind:          in.Kind,
		CronExpr:      in.CronExpr,
		RunAt:         in.RunAt,
		Timezone:      in.Timezone,
		Target:        in.Target,
		NodeID:        in.NodeID,
		ExecMode:      in.ExecMode,
		Workload:      in.Workload,
		Enabled:       in.Enabled,
		OverlapPolicy: in.OverlapPolicy,
		MissedPolicy:  in.MissedPolicy,
		NextRunAt:     in.NextRunAt,
	})
	if err != nil {
		log.Println("UpdateSchedule error:", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	RecordActivity(r, repository.ActivityInput{
		Category:    models.ActivityCategoryMod,
		Action:      "schedule",
		TargetID:    &app.ID,
		TargetLabel: app.Name,
		Message:     fmt.Sprintf("updated schedule %q (#%d) for application %q", updated.Name, updated.ID, app.Name),
	})
	writeJSON(w, updated)
}

// SetApplicationScheduleEnabledHandler serves
// POST /api/applications/schedules/{scheduleID}/toggle with {"enabled": bool}.
func SetApplicationScheduleEnabledHandler(w http.ResponseWriter, r *http.Request) {
	schedRepo, sched, app, closeFn, ok := loadSchedule(w, r)
	if !ok {
		return
	}
	defer closeFn()
	var dto struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&dto); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	if err := schedRepo.SetScheduleEnabled(sched.ID, dto.Enabled); err != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	updated, _ := schedRepo.GetSchedule(sched.ID)
	RecordActivity(r, repository.ActivityInput{
		Category:    models.ActivityCategoryMod,
		Action:      "schedule",
		TargetID:    &app.ID,
		TargetLabel: app.Name,
		Message:     fmt.Sprintf("set schedule %q (#%d) enabled=%t for application %q", sched.Name, sched.ID, dto.Enabled, app.Name),
	})
	writeJSON(w, updated)
}

// DeleteApplicationScheduleHandler serves
// DELETE /api/applications/schedules/{scheduleID}.
func DeleteApplicationScheduleHandler(w http.ResponseWriter, r *http.Request) {
	schedRepo, sched, app, closeFn, ok := loadSchedule(w, r)
	if !ok {
		return
	}
	defer closeFn()
	if err := schedRepo.DeleteSchedule(sched.ID); err != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	RecordActivity(r, repository.ActivityInput{
		Category:    models.ActivityCategoryMod,
		Action:      "schedule",
		TargetID:    &app.ID,
		TargetLabel: app.Name,
		Message:     fmt.Sprintf("deleted schedule %q (#%d) for application %q", sched.Name, sched.ID, app.Name),
	})
	w.WriteHeader(http.StatusNoContent)
}
