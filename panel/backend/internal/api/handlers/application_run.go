package handlers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/example/kspanel/internal/appexec"
	"github.com/example/kspanel/internal/appspec"
	"github.com/example/kspanel/internal/edge"
	"github.com/example/kspanel/internal/models"
	"github.com/example/kspanel/internal/permissions"
	"github.com/example/kspanel/internal/repository"
	"github.com/example/kspanel/internal/secretbox"
	"github.com/go-chi/chi/v5"
)

// Application run API.
//
// POST /api/applications/{id}/run writes a durable queued row and returns the
// run. The queue worker (internal/appexec) claims it, seals/opens the env,
// dispatches to the edge or panel shell, renews the lease and records the
// terminal status. Synchronous callers wait for the terminal row; clients
// that send ?async=1 (or X-KS-Async: 1) receive 202 immediately.

const (
	appRunMaxOutputBytes = 200 << 10
	appRunDefaultTimeout = 300
	appRunMinTimeout     = 5
	appRunMaxTimeout     = 1800
	appRunMaxEnvKeys     = 64
)

type appRunRequestDTO struct {
	InstallationID int64             `json:"installation_id"`
	Target         string            `json:"target"`
	NodeID         int64             `json:"node_id"`
	ExecMode       string            `json:"exec_mode"`
	Workload       string            `json:"workload"`
	TimeoutSec     int               `json:"timeout_sec"`
	Env            map[string]string `json:"env"`
	IdempotencyKey string            `json:"idempotency_key"`
	Priority       int               `json:"priority"`
}

func isAppEnvName(s string) bool { return appspec.IsEnvName(s) }

// shellQuotePath is the shared single-quote POSIX quoting helper used by the
// stack composer when it materialises file paths into commands.
func shellQuotePath(p string) string {
	return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
}

func appRunTerminal(status string) bool {
	switch status {
	case models.AppRunStatusSucceeded, models.AppRunStatusFailed,
		models.AppRunStatusError, models.AppRunStatusCancelled:
		return true
	}
	return false
}

// effectiveGrantedCapabilities returns the admin-approved capability rows.
func effectiveGrantedCapabilities(repo *repository.ApplicationRepository, appID int64) ([]appspec.PermissionReq, error) {
	rows, err := repo.ListApplicationPermissions(appID)
	if err != nil {
		return nil, err
	}
	grants := make([]appspec.CapabilityGrant, 0, len(rows))
	for _, p := range rows {
		grants = append(grants, appspec.CapabilityGrant{
			Capability: p.Capability, AccessLevel: p.AccessLevel, Granted: p.Granted,
		})
	}
	return appspec.GrantedReqs(grants)
}

// enforceRunCapabilities applies the documented policy: host mode is
// unsandboxed, so a host run of an application with granted capabilities
// requires APPLICATIONS_TRUSTED_HOST (or MANAGE_APPLICATIONS). Sandboxed
// modes rely on the workload boundary.
func enforceRunCapabilities(r *http.Request, repo *repository.ApplicationRepository, appID int64, mode string, uid int64, granted []appspec.PermissionReq) error {
	if mode != models.AppExecModeHost {
		// Sandboxed modes rely on the workload boundary; the registry still
		// validates the granted rows at enqueue time.
		return appspec.CapabilityEnforcementError(mode, granted)
	}
	if len(granted) == 0 {
		return nil
	}
	con, err := repository.OpenDB()
	if err != nil {
		return fmt.Errorf("permission check failed")
	}
	defer con.Close()
	chk := permissions.NewChecker(con)
	ok, err := chk.HasPermission(uid, permissions.ApplicationsTrustedHostKey)
	if err != nil {
		return fmt.Errorf("permission check failed")
	}
	if !ok {
		ok, _ = chk.HasPermission(uid, permissions.ManageApplicationsKey)
	}
	if !ok {
		return fmt.Errorf("host execution of applications with granted capabilities requires the trusted-host permission")
	}
	return nil
}

// mergeInstallationEnv opens the installation's sealed config and overlays it
// on the run env. Installation config is already validated on write.
func mergeInstallationEnv(in *models.ApplicationInstallation, out map[string]string) error {
	if in == nil || strings.TrimSpace(in.ConfigValues) == "" {
		return nil
	}
	if in.ConfigSealed {
		env, err := appexec.OpenEnv(in.ConfigValues)
		if err != nil {
			return err
		}
		for k, v := range env {
			out[k] = v
		}
		return nil
	}
	var env map[string]string
	if err := json.Unmarshal([]byte(in.ConfigValues), &env); err != nil {
		return fmt.Errorf("installation config is corrupt")
	}
	for k, v := range env {
		out[k] = v
	}
	return nil
}

// mergeCatalogSecrets decrypts catalog-level secrets into the run env.
func mergeCatalogSecrets(repo *repository.ApplicationSecretRepository, appID int64, out map[string]string) error {
	secrets, err := repo.GetApplicationSecrets(appID)
	if err != nil {
		return err
	}
	for k, sealed := range secrets {
		raw, derr := base64.StdEncoding.DecodeString(sealed)
		if derr != nil {
			return fmt.Errorf("secret %q is corrupt", k)
		}
		clear, derr := secretbox.Open(raw)
		if derr != nil {
			return fmt.Errorf("secret %q could not be decrypted", k)
		}
		out[k] = string(clear)
	}
	return nil
}

// RunApplicationHandler executes POST /api/applications/{id}/run.
func RunApplicationHandler(w http.ResponseWriter, r *http.Request) {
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
	var dto appRunRequestDTO
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&dto); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	target := strings.TrimSpace(dto.Target)
	if target != models.AppRunTargetNode && target != models.AppRunTargetPanel {
		http.Error(w, "target must be \"node\" or \"panel\"", http.StatusBadRequest)
		return
	}
	mode, merr := appspec.NormalizeExecMode(dto.ExecMode)
	if merr != nil {
		http.Error(w, merr.Error(), http.StatusBadRequest)
		return
	}
	if target == models.AppRunTargetNode && dto.NodeID <= 0 {
		http.Error(w, "node_id is required when target is node", http.StatusBadRequest)
		return
	}
	workload := strings.TrimSpace(dto.Workload)
	if mode != models.AppExecModeHost && workload == "" {
		http.Error(w, "workload is required for container/VM exec modes", http.StatusBadRequest)
		return
	}
	timeout := dto.TimeoutSec
	if timeout == 0 {
		timeout = appRunDefaultTimeout
	}
	if timeout < appRunMinTimeout || timeout > appRunMaxTimeout {
		http.Error(w, fmt.Sprintf("timeout_sec must be %d..%d", appRunMinTimeout, appRunMaxTimeout), http.StatusBadRequest)
		return
	}
	overrides, verr := appspec.ValidateEnv(dto.Env)
	if verr != nil {
		http.Error(w, verr.Error(), http.StatusBadRequest)
		return
	}

	repo, closeFn := openAppRepo()
	if repo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()
	app, err := repo.GetApplication(appID)
	if err != nil {
		http.Error(w, "application not found", http.StatusNotFound)
		return
	}
	if app.DeletedAt != nil {
		http.Error(w, "application is archived", http.StatusConflict)
		return
	}
	if err := loadAppAccess(r).checkApp(app); err != nil {
		writeAppAccessError(w, err)
		return
	}
	if !app.Active {
		http.Error(w, "application is inactive — activate it before running", http.StatusConflict)
		return
	}

	var installation *models.ApplicationInstallation
	installID := dto.InstallationID
	if installID > 0 {
		inRepo := repository.NewApplicationInstallationRepository(repo.DB())
		installation, err = inRepo.GetInstallation(installID)
		if err != nil || installation.ApplicationID != appID {
			http.Error(w, "installation not found for this application", http.StatusNotFound)
			return
		}
		if err := loadAppAccess(r).checkOwner(installation.OwnerID); err != nil {
			writeAppAccessError(w, err)
			return
		}
		if installation.NodeID > 0 && target == models.AppRunTargetNode && dto.NodeID == 0 {
			dto.NodeID = installation.NodeID
		}
	}

	granted, gerr := effectiveGrantedCapabilities(repo, appID)
	if gerr != nil {
		log.Println("application capability check error:", gerr)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	if err := enforceRunCapabilities(r, repo, appID, mode, uid, granted); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}

	envOverrides := map[string]string{}
	if err := mergeInstallationEnv(installation, envOverrides); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if err := mergeCatalogSecrets(repository.NewApplicationSecretRepository(repo.DB()), appID, envOverrides); err != nil {
		log.Println("application secrets error:", err)
		http.Error(w, "application secrets could not be opened", http.StatusInternalServerError)
		return
	}
	for k, v := range overrides {
		envOverrides[k] = v
	}
	if len(envOverrides) > appRunMaxEnvKeys {
		http.Error(w, "too many env keys (max 64)", http.StatusBadRequest)
		return
	}
	_, _, env, berr := appexec.BuildRunPayload(app, envOverrides)
	if berr != nil {
		http.Error(w, berr.Error(), http.StatusBadRequest)
		return
	}
	sealed, serr := appexec.SealEnv(env)
	if serr != nil {
		log.Println("SealEnv error:", serr)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}

	idem := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if idem == "" {
		idem = strings.TrimSpace(dto.IdempotencyKey)
	}
	if len(idem) > 200 {
		http.Error(w, "idempotency key too long (max 200)", http.StatusBadRequest)
		return
	}
	source := models.AppRunSourceDashboard
	if strings.EqualFold(r.Header.Get("X-KS-Source"), "api") {
		source = models.AppRunSourceAPI
	}
	run := &models.ApplicationRun{
		ApplicationID:  app.ID,
		InstallationID: installID,
		TriggeredBy:    &uid,
		Target:         target,
		NodeID:         dto.NodeID,
		ExecMode:       mode,
		Workload:       workload,
		Status:         models.AppRunStatusQueued,
		TimeoutSec:     timeout,
		Source:         source,
		Priority:       dto.Priority,
	}
	runID, existed, qerr := repo.EnqueueApplicationRun(repository.EnqueueRunInput{
		Run:            run,
		SealedEnv:      sealed,
		MaxAttempts:    2,
		IdempotencyKey: idem,
	})
	if qerr != nil {
		log.Println("EnqueueApplicationRun error:", qerr)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	run.ID = runID

	RecordActivity(r, repository.ActivityInput{
		Category:    models.ActivityCategoryMod,
		Action:      "run",
		TargetID:    &app.ID,
		TargetLabel: app.Name,
		Message: fmt.Sprintf("queued application %q on %s (mode=%s workload=%q source=%s run=%d)",
			app.Name, target, mode, workload, source, runID),
	})

	async := r.URL.Query().Get("async") == "1" || strings.EqualFold(r.Header.Get("X-KS-Async"), "1")
	if async || existed {
		if current, gerr := repo.GetApplicationRun(runID); gerr == nil {
			run = current
		}
		writeJSONStatus(w, http.StatusAccepted, run)
		return
	}

	// Synchronous compatibility: wait for the worker to finish this run.
	waitCtx, cancel := context.WithTimeout(r.Context(), time.Duration(timeout+20)*time.Second)
	defer cancel()
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		current, gerr := repo.GetApplicationRun(runID)
		if gerr == nil && current != nil {
			run = current
			if appRunTerminal(current.Status) {
				break
			}
		}
		select {
		case <-waitCtx.Done():
			writeJSONStatus(w, http.StatusAccepted, run)
			return
		case <-ticker.C:
		}
	}
	writeJSON(w, run)
}

// ListApplicationRunsHandler serves GET /api/applications/{id}/runs.
func ListApplicationRunsHandler(w http.ResponseWriter, r *http.Request) {
	appID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	limit := parseIntDefault(r.URL.Query().Get("limit"), 25)
	repo, closeFn := openAppRepo()
	if repo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()
	app, err := repo.GetApplication(appID)
	if err != nil {
		http.Error(w, "application not found", http.StatusNotFound)
		return
	}
	if err := loadAppAccess(r).checkApp(app); err != nil {
		writeAppAccessError(w, err)
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	runs, err := repo.ListApplicationRunsFiltered(repository.ListRunsFilter{
		ApplicationID: appID, Status: status, Limit: limit,
	})
	if err != nil {
		log.Println("ListApplicationRuns error:", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, runs)
}

// GetApplicationRunHandler serves GET /api/applications/runs/{runID}.
func GetApplicationRunHandler(w http.ResponseWriter, r *http.Request) {
	runID, err := strconv.ParseInt(chi.URLParam(r, "runID"), 10, 64)
	if err != nil {
		http.Error(w, "invalid run id", http.StatusBadRequest)
		return
	}
	repo, closeFn := openAppRepo()
	if repo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()
	run, err := repo.GetApplicationRun(runID)
	if err != nil {
		http.Error(w, "run not found", http.StatusNotFound)
		return
	}
	app, err := repo.GetApplication(run.ApplicationID)
	if err != nil {
		http.Error(w, "application not found", http.StatusNotFound)
		return
	}
	if err := loadAppAccess(r).checkApp(app); err != nil {
		writeAppAccessError(w, err)
		return
	}
	writeJSON(w, run)
}

// CancelApplicationRunHandler serves POST /api/applications/runs/{runID}/cancel.
// It flips the durable cancel flag and asks the executing edge to cancel the
// in-flight process; a queued run transitions immediately.
func CancelApplicationRunHandler(w http.ResponseWriter, r *http.Request) {
	runID, err := strconv.ParseInt(chi.URLParam(r, "runID"), 10, 64)
	if err != nil {
		http.Error(w, "invalid run id", http.StatusBadRequest)
		return
	}
	repo, closeFn := openAppRepo()
	if repo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()
	run, err := repo.GetApplicationRun(runID)
	if err != nil {
		http.Error(w, "run not found", http.StatusNotFound)
		return
	}
	app, err := repo.GetApplication(run.ApplicationID)
	if err != nil {
		http.Error(w, "application not found", http.StatusNotFound)
		return
	}
	if err := loadAppAccess(r).checkApp(app); err != nil {
		writeAppAccessError(w, err)
		return
	}
	cancelled, err := repo.CancelApplicationRun(runID)
	if err != nil {
		log.Println("CancelApplicationRun error:", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	if run.Status == models.AppRunStatusRunning && run.NodeID > 0 {
		go cancelEdgeRun(run.NodeID, runID)
	}
	RecordActivity(r, repository.ActivityInput{
		Category:    models.ActivityCategoryMod,
		Action:      "cancel",
		TargetID:    &app.ID,
		TargetLabel: app.Name,
		Message:     fmt.Sprintf("requested cancellation of run #%d for application %q", runID, app.Name),
	})
	writeJSON(w, cancelled)
}

func cancelEdgeRun(nodeID, runID int64) {
	con, err := repository.OpenDB()
	if err != nil {
		return
	}
	defer con.Close()
	nodeRepo := repository.NewNodeRepository(con)
	node, err := nodeRepo.GetNode(nodeID)
	if err != nil {
		return
	}
	token, err := nodeRepo.PlainToken(node.ID)
	if err != nil || token == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := edge.NewWithTimeout(*node, token, 10*time.Second)
	if _, err := client.CancelExec(ctx, fmt.Sprintf("apprun-%d", runID)); err != nil {
		log.Printf("edge cancel apprun-%d failed: %v", runID, err)
	}
}
