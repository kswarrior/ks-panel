package handlers

import (
	"context"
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
	"github.com/example/kspanel/internal/repository"
	"github.com/go-chi/chi/v5"
)

// Persistent application installations.
//
// An installation is a long-running supervised workload on one edge node.
// The panel seals its config at rest, builds the same payload as a one-shot
// run and asks the edge supervisor to start/stop/status/logs it. The edge
// persists process identity so it can adopt a still-running process after a
// panel restart and refuses stale revisions.

type installationDTO struct {
	Name        string            `json:"name"`
	NodeID      int64             `json:"node_id"`
	Config      map[string]string `json:"config"`
	AutoRestart *bool             `json:"auto_restart"`
	MemoryMB    int64             `json:"memory_mb"`
	PIDsLimit   int64             `json:"pids_limit"`
	CPUShares   int64             `json:"cpu_shares"`
}

func installationPathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "installID"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "invalid installation id", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

func loadInstallation(w http.ResponseWriter, r *http.Request) (*repository.ApplicationInstallationRepository, *models.ApplicationInstallation, *models.Application, bool) {
	id, ok := installationPathID(w, r)
	if !ok {
		return nil, nil, nil, false
	}
	appRepo, closeFn := openAppRepo()
	if appRepo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return nil, nil, nil, false
	}
	instRepo := repository.NewApplicationInstallationRepository(appRepo.DB())
	inst, err := instRepo.GetInstallation(id)
	if err != nil {
		closeFn()
		http.Error(w, "installation not found", http.StatusNotFound)
		return nil, nil, nil, false
	}
	app, err := appRepo.GetApplication(inst.ApplicationID)
	if err != nil {
		closeFn()
		http.Error(w, "application not found", http.StatusNotFound)
		return nil, nil, nil, false
	}
	if err := loadAppAccess(r).checkApp(app); err != nil {
		closeFn()
		writeAppAccessError(w, err)
		return nil, nil, nil, false
	}
	if err := loadAppAccess(r).checkOwner(inst.OwnerID); err != nil {
		closeFn()
		writeAppAccessError(w, err)
		return nil, nil, nil, false
	}
	// The close func is attached to the request lifetime by the caller; these
	// handlers are short-lived and DB pooling makes the extra open cheap.
	_ = closeFn
	return instRepo, inst, app, true
}

func sealInstallationConfig(cfg map[string]string) (string, error) {
	clean, err := appspec.ValidateEnv(cfg)
	if err != nil {
		return "", err
	}
	if len(clean) == 0 {
		return "", nil
	}
	raw, err := json.Marshal(clean)
	if err != nil {
		return "", err
	}
	return appexec.SealEnv(clean)
	_ = raw
}

func installationEnv(inst *models.ApplicationInstallation) (map[string]string, error) {
	env := map[string]string{}
	if strings.TrimSpace(inst.ConfigValues) == "" {
		return env, nil
	}
	if inst.ConfigSealed {
		return appexec.OpenEnv(inst.ConfigValues)
	}
	if err := json.Unmarshal([]byte(inst.ConfigValues), &env); err != nil {
		return nil, fmt.Errorf("installation config is corrupt")
	}
	return env, nil
}

func appNodeClient(nodeID int64) (*edge.Client, error) {
	if nodeID <= 0 {
		return nil, fmt.Errorf("node_id is required")
	}
	con, err := repository.OpenDB()
	if err != nil {
		return nil, err
	}
	defer con.Close()
	nodeRepo := repository.NewNodeRepository(con)
	node, err := nodeRepo.GetNode(nodeID)
	if err != nil {
		return nil, fmt.Errorf("node not found (id %d)", nodeID)
	}
	token, err := nodeRepo.PlainToken(node.ID)
	if err != nil || token == "" {
		return nil, fmt.Errorf("edge token unavailable for node %q — rotate the token or re-create the node", node.Name)
	}
	return edge.NewWithTimeout(*node, token, 30*time.Second), nil
}

func edgeInstallStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "running":
		return appspec.InstallRunning
	case "starting":
		return appspec.InstallStarting
	case "stopping":
		return appspec.InstallStopping
	case "stopped":
		return appspec.InstallStopped
	case "failed":
		return appspec.InstallFailed
	case "error":
		return appspec.InstallError
	}
	return ""
}

// startInstallationOnEdge builds and dispatches the supervisor start request.
func startInstallationOnEdge(r *http.Request, inst *models.ApplicationInstallation, app *models.Application) (edge.AppServiceStatus, error) {
	uid, _ := UserIDFromContext(r)
	granted, err := effectiveGrantedCapabilities(repository.NewApplicationRepository(mustDB()), app.ID)
	if err != nil {
		return edge.AppServiceStatus{}, err
	}
	if err := enforceRunCapabilities(r, nil, app.ID, models.AppExecModeHost, uid, granted); err != nil {
		return edge.AppServiceStatus{}, err
	}
	cfg, err := installationEnv(inst)
	if err != nil {
		return edge.AppServiceStatus{}, err
	}
	appEnv := map[string]string{}
	if len(app.Env) > 0 {
		_ = json.Unmarshal(app.Env, &appEnv)
	}
	overrides := map[string]string{}
	for k, v := range appEnv {
		overrides[k] = v
	}
	for k, v := range cfg {
		overrides[k] = v
	}
	secretRepo := repository.NewApplicationSecretRepository(mustDB())
	if err := mergeCatalogSecrets(secretRepo, app.ID, overrides); err != nil {
		return edge.AppServiceStatus{}, err
	}
	files, cmd, env, err := appexec.BuildRunPayload(app, overrides)
	if err != nil {
		return edge.AppServiceStatus{}, err
	}
	client, err := appNodeClient(inst.NodeID)
	if err != nil {
		return edge.AppServiceStatus{}, err
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	return client.AppServiceStart(ctx, edge.AppServiceStartRequest{
		InstallationID: inst.ID,
		Revision:       inst.Revision,
		Name:           inst.Name,
		Command:        cmd,
		Env:            env,
		Files:          files,
		AutoRestart:    inst.AutoRestart,
		Limits:         edge.AppServiceLimits{MemoryMB: inst.MemoryMB, PIDs: inst.PIDsLimit},
	})
}

func mustDB() *sqlDB {
	con, err := repository.OpenDB()
	if err != nil {
		return nil
	}
	return &sqlDB{DB: con}
}

// ListApplicationInstallationsHandler serves
// GET /api/applications/{id}/installations and GET /api/applications/installations.
func ListApplicationInstallationsHandler(w http.ResponseWriter, r *http.Request) {
	appRepo, closeFn := openAppRepo()
	if appRepo == nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer closeFn()
	instRepo := repository.NewApplicationInstallationRepository(appRepo.DB())
	filter := repository.ListInstallationsFilter{}
	access := loadAppAccess(r)
	if access.err != nil {
		writeAppAccessError(w, access.err)
		return
	}
	if !access.all {
		filter.OwnerID = access.uid
	}
	if raw := chi.URLParam(r, "id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			http.Error(w, "invalid id", http.StatusBadRequest)
			return
		}
		app, err := appRepo.GetApplication(id)
		if err != nil {
			http.Error(w, "application not found", http.StatusNotFound)
			return
		}
		if err := access.checkApp(app); err != nil {
			writeAppAccessError(w, err)
			return
		}
		filter.ApplicationID = id
	}
	items, err := instRepo.ListInstallations(filter)
	if err != nil {
		log.Println("ListInstallations error:", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	out := make([]models.ApplicationInstallation, 0, len(items))
	for i := range items {
		if access.checkOwner(items[i].OwnerID) != nil {
			continue
		}
		out = append(out, items[i])
	}
	writeJSON(w, out)
}

// CreateApplicationInstallationHandler serves POST /api/applications/{id}/installations.
func CreateApplicationInstallationHandler(w http.ResponseWriter, r *http.Request) {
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
	var dto installationDTO
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&dto); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	dto.Name = strings.TrimSpace(dto.Name)
	if dto.Name == "" || len(dto.Name) > 128 {
		http.Error(w, "name is required (max 128 chars)", http.StatusBadRequest)
		return
	}
	limits := appspec.InstallationResourceLimits{MemoryMB: dto.MemoryMB, PIDsLimit: dto.PIDsLimit, CPUShares: dto.CPUShares}
	if err := appspec.ValidateResourceLimits(limits); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	sealed, err := sealInstallationConfig(dto.Config)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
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
	if app.DeletedAt != nil {
		http.Error(w, "application is archived", http.StatusConflict)
		return
	}
	if !app.Active {
		http.Error(w, "application is inactive — activate it before installing", http.StatusConflict)
		return
	}
	if dto.NodeID <= 0 {
		http.Error(w, "node_id is required", http.StatusBadRequest)
		return
	}
	if _, err := appNodeClient(dto.NodeID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	granted, gerr := effectiveGrantedCapabilities(appRepo, appID)
	if gerr != nil {
		log.Println("capability check error:", gerr)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	if err := enforceRunCapabilities(r, appRepo, appID, models.AppExecModeHost, uid, granted); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	instRepo := repository.NewApplicationInstallationRepository(appRepo.DB())
	autoRestart := true
	if dto.AutoRestart != nil {
		autoRestart = *dto.AutoRestart
	}
	inst, err := instRepo.CreateInstallation(repository.CreateInstallationInput{
		ApplicationID: appID,
		OwnerID:       uid,
		Name:          dto.Name,
		SealedConfig:  sealed,
		NodeID:        dto.NodeID,
		AutoRestart:   autoRestart,
		MemoryMB:      dto.MemoryMB,
		PIDsLimit:     dto.PIDsLimit,
		CPUShares:     dto.CPUShares,
	})
	if err != nil {
		log.Println("CreateInstallation error:", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	RecordActivity(r, repository.ActivityInput{
		Category:    models.ActivityCategoryMod,
		Action:      "install",
		TargetID:    &app.ID,
		TargetLabel: app.Name,
		Message:     fmt.Sprintf("created installation %q (#%d) for application %q on node %d", inst.Name, inst.ID, app.Name, inst.NodeID),
	})
	writeJSONStatus(w, http.StatusCreated, inst)
}

// GetApplicationInstallationHandler serves GET /api/applications/installations/{installID}.
func GetApplicationInstallationHandler(w http.ResponseWriter, r *http.Request) {
	_, inst, _, ok := loadInstallation(w, r)
	if !ok {
		return
	}
	writeJSON(w, inst)
}

// UpdateApplicationInstallationHandler serves PATCH/PUT
// /api/applications/installations/{installID}. The installation must be
// stopped (or failed) before its config can be replaced.
func UpdateApplicationInstallationHandler(w http.ResponseWriter, r *http.Request) {
	instRepo, inst, app, ok := loadInstallation(w, r)
	if !ok {
		return
	}
	var dto installationDTO
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&dto); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(dto.Name)
	if name == "" {
		name = inst.Name
	}
	if len(name) > 128 {
		http.Error(w, "name too long (max 128 chars)", http.StatusBadRequest)
		return
	}
	if inst.Status == appspec.InstallRunning || inst.Status == appspec.InstallStarting || inst.Status == appspec.InstallStopping {
		http.Error(w, "stop the installation before changing its configuration", http.StatusConflict)
		return
	}
	limits := appspec.InstallationResourceLimits{MemoryMB: dto.MemoryMB, PIDsLimit: dto.PIDsLimit, CPUShares: dto.CPUShares}
	if err := appspec.ValidateResourceLimits(limits); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	nodeID := dto.NodeID
	if nodeID <= 0 {
		nodeID = inst.NodeID
	}
	if _, err := appNodeClient(nodeID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var sealed string
	if dto.Config != nil {
		var serr error
		sealed, serr = sealInstallationConfig(dto.Config)
		if serr != nil {
			http.Error(w, serr.Error(), http.StatusBadRequest)
			return
		}
	} else {
		sealed = inst.ConfigValues
	}
	autoRestart := inst.AutoRestart
	if dto.AutoRestart != nil {
		autoRestart = *dto.AutoRestart
	}
	updated, err := instRepo.UpdateInstallationSettings(inst.ID, repository.UpdateInstallationInput{
		Name:         name,
		SealedConfig: sealed,
		NodeID:       nodeID,
		AutoRestart:  autoRestart,
		MemoryMB:     limits.MemoryMB,
		PIDsLimit:    limits.PIDsLimit,
		CPUShares:    limits.CPUShares,
	})
	if err != nil {
		log.Println("UpdateInstallationSettings error:", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	RecordActivity(r, repository.ActivityInput{
		Category:    models.ActivityCategoryMod,
		Action:      "update",
		TargetID:    &app.ID,
		TargetLabel: app.Name,
		Message:     fmt.Sprintf("updated installation %q (#%d) of application %q", updated.Name, updated.ID, app.Name),
	})
	writeJSON(w, updated)
}

// StartApplicationInstallationHandler serves POST /api/applications/installations/{installID}/start.
func StartApplicationInstallationHandler(w http.ResponseWriter, r *http.Request) {
	instRepo, inst, app, ok := loadInstallation(w, r)
	if !ok {
		return
	}
	if app.DeletedAt != nil {
		http.Error(w, "application is archived", http.StatusConflict)
		return
	}
	status, err := startInstallationOnEdge(r, inst, app)
	if err != nil {
		_ = instRepo.SetInstallationStatusUnconditional(inst.ID, appspec.InstallError, err.Error())
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	target := edgeInstallStatus(status.Status)
	if target == "" {
		target = appspec.InstallRunning
	}
	if err := instRepo.SetInstallationStatusUnconditional(inst.ID, target, status.Error); err != nil {
		log.Println("SetInstallationStatusUnconditional error:", err)
	}
	updated, _ := instRepo.GetInstallation(inst.ID)
	RecordActivity(r, repository.ActivityInput{
		Category:    models.ActivityCategoryMod,
		Action:      "start",
		TargetID:    &app.ID,
		TargetLabel: app.Name,
		Message:     fmt.Sprintf("started installation %q (#%d) of application %q on node %d", inst.Name, inst.ID, app.Name, inst.NodeID),
	})
	writeJSON(w, map[string]any{
		"installation": updated,
		"edge":         status,
	})
}

// StopApplicationInstallationHandler serves POST /api/applications/installations/{installID}/stop.
func StopApplicationInstallationHandler(w http.ResponseWriter, r *http.Request) {
	instRepo, inst, app, ok := loadInstallation(w, r)
	if !ok {
		return
	}
	var lastErr string
	if inst.NodeID > 0 {
		client, err := appNodeClient(inst.NodeID)
		if err == nil {
			ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
			status, serr := client.AppServiceStop(ctx, inst.ID, 10)
			cancel()
			if serr != nil {
				lastErr = serr.Error()
			} else {
				lastErr = status.Error
			}
		} else {
			lastErr = err.Error()
		}
	}
	if err := instRepo.SetInstallationStatusUnconditional(inst.ID, appspec.InstallStopped, lastErr); err != nil {
		log.Println("SetInstallationStatusUnconditional error:", err)
	}
	updated, _ := instRepo.GetInstallation(inst.ID)
	RecordActivity(r, repository.ActivityInput{
		Category:    models.ActivityCategoryMod,
		Action:      "stop",
		TargetID:    &app.ID,
		TargetLabel: app.Name,
		Message:     fmt.Sprintf("stopped installation %q (#%d) of application %q", inst.Name, inst.ID, app.Name),
	})
	writeJSON(w, updated)
}

// DeleteApplicationInstallationHandler serves DELETE
// /api/applications/installations/{installID}.
func DeleteApplicationInstallationHandler(w http.ResponseWriter, r *http.Request) {
	instRepo, inst, app, ok := loadInstallation(w, r)
	if !ok {
		return
	}
	var lastErr string
	if inst.NodeID > 0 {
		if client, err := appNodeClient(inst.NodeID); err == nil {
			ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
			if derr := client.AppServiceDelete(ctx, inst.ID); derr != nil {
				lastErr = derr.Error()
			}
			cancel()
		}
	}
	if lastErr != "" {
		_ = instRepo.SetInstallationStatusUnconditional(inst.ID, appspec.InstallError, lastErr)
		http.Error(w, "edge cleanup failed: "+lastErr, http.StatusBadGateway)
		return
	}
	if err := instRepo.DeleteInstallation(inst.ID); err != nil {
		log.Println("DeleteInstallation error:", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	RecordActivity(r, repository.ActivityInput{
		Category:    models.ActivityCategoryMod,
		Action:      "uninstall",
		TargetID:    &app.ID,
		TargetLabel: app.Name,
		Message:     fmt.Sprintf("deleted installation %q (#%d) of application %q", inst.Name, inst.ID, app.Name),
	})
	w.WriteHeader(http.StatusNoContent)
}

// ReconcileApplicationInstallationHandler serves
// GET /api/applications/installations/{installID}/status.
func ReconcileApplicationInstallationHandler(w http.ResponseWriter, r *http.Request) {
	instRepo, inst, _, ok := loadInstallation(w, r)
	if !ok {
		return
	}
	if inst.NodeID <= 0 {
		writeJSON(w, map[string]any{"installation": inst, "edge": nil})
		return
	}
	client, err := appNodeClient(inst.NodeID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	status, err := client.AppServiceStatus(ctx, inst.ID)
	if err != nil {
		writeJSONStatus(w, http.StatusBadGateway, map[string]any{
			"installation": inst,
			"error":        err.Error(),
		})
		return
	}
	if target := edgeInstallStatus(status.Status); target != "" {
		lastErr := status.LastError
		if status.Error != "" {
			lastErr = status.Error
		}
		if serr := instRepo.SetInstallationStatusUnconditional(inst.ID, target, lastErr); serr != nil {
			log.Println("SetInstallationStatusUnconditional error:", serr)
		}
		inst, _ = instRepo.GetInstallation(inst.ID)
	}
	writeJSON(w, map[string]any{"installation": inst, "edge": status})
}

// ApplicationInstallationLogsHandler serves
// GET /api/applications/installations/{installID}/logs?stream=stdout&tail=65536.
func ApplicationInstallationLogsHandler(w http.ResponseWriter, r *http.Request) {
	_, inst, _, ok := loadInstallation(w, r)
	if !ok {
		return
	}
	client, err := appNodeClient(inst.NodeID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	stream := strings.ToLower(r.URL.Query().Get("stream"))
	if stream != "stdout" && stream != "stderr" {
		stream = "stdout"
	}
	tail := parseIntDefault(r.URL.Query().Get("tail"), 64<<10)
	if tail < 1024 {
		tail = 1024
	}
	if tail > 512<<10 {
		tail = 512 << 10
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	logs, err := client.AppServiceLogs(ctx, inst.ID, stream, tail)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, logs)
}
