// Package handlers: instance_databases_handler.go owns the native instance
// Databases page API plus the managed-provisioning lifecycle.
//
// Two allocation modes coexist:
//   - externally managed: the panel stores connection metadata only; it never
//     dials the supplied target and never drops the remote database.
//   - panel-provisioned: an administrator-configured database host created the
//     database/login; the password is sealed in the instance vault and only
//     the audited reveal/export paths return it.
//
// Password material is never part of a list response.

package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/example/kspanel/internal/dbprov"
	"github.com/example/kspanel/internal/models"
	"github.com/example/kspanel/internal/repository"
	"github.com/go-chi/chi/v5"
)

const maxInstanceDatabases = 25

var (
	instanceDBNameRe     = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	instanceDBHostRe     = regexp.MustCompile(`^[A-Za-z0-9_.:\-]{1,255}$`)
	instanceDBUsernameRe = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)
)

// instanceDBPermissions maps the caller's instance access to the capability
// flags the SPA uses for rendering. Backend handlers still enforce each key
// independently; these flags are never the authorization boundary.
func instanceDBPermissions(access instanceAccess) map[string]bool {
	return map[string]bool{
		"create":          access.allows(InstPermDatabaseCreate),
		"read":            access.allows(InstPermDatabaseRead),
		"update":          access.allows(InstPermDatabaseUpdate),
		"delete":          access.allows(InstPermDatabaseDelete),
		"view_password":   access.allowsAny(InstPermDatabaseViewPassword, InstPermDatabaseRead),
		"rotate_password": access.allowsAny(InstPermDatabaseRotatePassword, InstPermDatabaseUpdate),
		"test_connection": access.allowsAny(InstPermDatabaseTest, InstPermDatabaseRead),
		"export":          access.allowsAny(InstPermDatabaseExport, InstPermDatabaseRead),
		"backup":          access.allowsAny(InstPermDatabaseBackup, InstPermDatabaseUpdate),
	}
}

type instanceDBHostChoice struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Engine       string `json:"engine"`
	Health       string `json:"health"`
	Enabled      bool   `json:"enabled"`
	Maintenance  bool   `json:"maintenance"`
	Available    bool   `json:"available"`
	Allocations  int    `json:"allocations"`
	MaxDatabases int    `json:"max_databases"`
}

// ListInstanceDatabasesHandler serves GET /api/instances/{id}/databases.
func ListInstanceDatabasesHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_databases_page", "databases")
	if !ok {
		return
	}
	defer con.Close()
	if !access.allows(InstPermDatabaseRead) {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}
	rows, err := repository.NewInstanceDatabaseRepository(con).List(inst.ID)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to load databases"})
		return
	}
	hostChoices := []instanceDBHostChoice{}
	if access.allows(InstPermDatabaseCreate) {
		hosts, herr := repository.NewDatabaseHostRepository(con).List()
		if herr == nil {
			for i := range hosts {
				h := &hosts[i]
				if !repository.HostAllowsInstance(h, inst.ID) {
					continue
				}
				if _, supported := dbprov.For(h.Engine); !supported {
					continue
				}
				available := h.Enabled && !h.Maintenance &&
					(h.MaxDatabases == 0 || h.Allocations < h.MaxDatabases)
				hostChoices = append(hostChoices, instanceDBHostChoice{
					ID: h.ID, Name: h.Name, Engine: h.Engine, Health: h.Health,
					Enabled: h.Enabled, Maintenance: h.Maintenance, Available: available,
					Allocations: h.Allocations, MaxDatabases: h.MaxDatabases,
				})
			}
		}
	}
	backupEngines := []string{}
	engines := dbprov.Supported()
	for _, engine := range engines {
		if dbprov.BackupSupported(engine) {
			backupEngines = append(backupEngines, engine)
		}
	}
	writeJSON(w, map[string]any{
		"databases":      rows,
		"engines":        engines,
		"backup_engines": backupEngines,
		"can_manage":     access.allows(InstPermDatabaseUpdate),
		"permissions":    instanceDBPermissions(access),
		"managed_hosts":  hostChoices,
		"max_databases":  maxInstanceDatabases,
	})
}

type instanceDBCreateRequest struct {
	Name     string `json:"name"`
	Engine   string `json:"engine"`
	Mode     string `json:"mode"`
	HostID   int64  `json:"host_id"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// CreateInstanceDatabaseHandler serves POST /api/instances/{id}/databases.
//
// Mode defaults to "external" for backward compatibility with clients that
// only recorded connection metadata. The current SPA sends mode explicitly.
func CreateInstanceDatabaseHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_databases_page", "databases")
	if !ok {
		return
	}
	defer con.Close()
	if !access.allows(InstPermDatabaseCreate) {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}
	var req instanceDBCreateRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&req); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "invalid payload"})
		return
	}
	name := strings.ToLower(strings.TrimSpace(req.Name))
	if !instanceDBNameRe.MatchString(name) {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "name must start with a letter and contain only lowercase letters, digits and underscores (max 32)"})
		return
	}
	engineName := strings.ToLower(strings.TrimSpace(req.Engine))
	adapter, engineOK := dbprov.For(engineName)
	if !engineOK {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "unsupported database engine"})
		return
	}
	engineName = adapter.Name()
	dbRepo := repository.NewInstanceDatabaseRepository(con)
	count, err := dbRepo.Count(inst.ID)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to create database"})
		return
	}
	if count >= maxInstanceDatabases {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": fmt.Sprintf("database limit reached (%d)", maxInstanceDatabases)})
		return
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "external"
	}
	switch mode {
	case "external":
		createExternalInstanceDatabase(w, r, con, inst, name, engineName, adapter, req)
	case "managed":
		createManagedInstanceDatabase(w, r, con, inst, name, engineName, adapter, req)
	default:
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "mode must be external or managed"})
	}
}

func createExternalInstanceDatabase(
	w http.ResponseWriter,
	r *http.Request,
	con *sql.DB,
	inst *models.Instance,
	name, engineName string,
	adapter dbprov.Engine,
	req instanceDBCreateRequest,
) {
	host := strings.TrimSpace(req.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	if !instanceDBHostRe.MatchString(host) {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "invalid database host"})
		return
	}
	port := req.Port
	if port == 0 {
		port = adapter.DefaultPort()
	}
	if port < 1 || port > 65535 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "port must be 1-65535"})
		return
	}
	username := strings.TrimSpace(req.Username)
	if username == "" {
		username = defaultInstanceDBUsername(inst.ID, name)
	}
	if !instanceDBUsernameRe.MatchString(username) {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "username may contain only letters, digits and underscores (max 64)"})
		return
	}
	password, err := instanceDBPassword(req.Password)
	if err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	rec, err := repository.NewInstanceDatabaseRepository(con).Create(inst.ID, repository.InstanceDatabaseInput{
		Name: name, Engine: engineName, Host: host, Port: port, Username: username, Password: password,
	})
	if err != nil {
		if errors.Is(err, repository.ErrInstanceDatabaseExists) {
			writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "a database with this name already exists"})
			return
		}
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to create database"})
		return
	}
	auditInst(r, inst.ID, "databases.create", fmt.Sprintf("created external database allocation %q (%s)", name, engineName))
	writeJSONStatus(w, http.StatusCreated, map[string]any{
		"database": rec, "password": password, "managed": false,
	})
}

func createManagedInstanceDatabase(
	w http.ResponseWriter,
	r *http.Request,
	con *sql.DB,
	inst *models.Instance,
	name, engineName string,
	adapter dbprov.Engine,
	req instanceDBCreateRequest,
) {
	password, err := instanceDBPassword(req.Password)
	if err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	remoteName := dbprov.RemoteName(inst.ID, name, adapter.MaxDatabaseNameLen())
	remoteUsername := dbprov.RemoteUsername(inst.ID, name, adapter.MaxUsernameLen())
	if err := adapter.ValidateDatabaseName(remoteName); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if err := adapter.ValidateUsername(remoteUsername); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}

	hostRepo := repository.NewDatabaseHostRepository(con)
	provRepo := repository.NewInstanceDatabaseProvisioningRepository(con)
	hosts, err := managedHostCandidates(hostRepo, engineName, name, inst.ID, req.HostID)
	if err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if len(hosts) == 0 {
		writeJSONStatus(w, http.StatusServiceUnavailable, map[string]any{
			"error": "no eligible database host is available for this engine",
		})
		return
	}

	var rec *repository.InstanceDatabase
	var chosen *repository.DatabaseHost
	var hostPassword string
	var createErr error
	for i := range hosts {
		h := &hosts[i]
		hp, perr := hostRepo.RevealAdminPassword(h.ID)
		if perr != nil {
			createErr = perr
			continue
		}
		pubHost, pubPort := h.PublicHost, h.PublicPort
		if strings.TrimSpace(pubHost) == "" {
			pubHost = h.Host
		}
		if pubPort <= 0 {
			pubPort = h.Port
		}
		created, cerr := provRepo.CreateManaged(inst.ID, repository.InstanceDatabaseInput{
			Name: name, Engine: engineName, Host: pubHost, Port: pubPort,
			Username: remoteUsername, Password: password,
		}, h.ID, remoteName, remoteUsername)
		if cerr != nil {
			createErr = cerr
			if errors.Is(cerr, repository.ErrHostAtCapacity) ||
				errors.Is(cerr, repository.ErrRemoteNameTaken) ||
				errors.Is(cerr, repository.ErrHostUnavailable) {
				continue
			}
			if errors.Is(cerr, repository.ErrInstanceDatabaseExists) {
				writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "a database with this name already exists"})
				return
			}
			break
		}
		rec = created
		chosen = h
		hostPassword = hp
		break
	}
	if rec == nil || chosen == nil {
		switch {
		case errors.Is(createErr, repository.ErrInstanceDatabaseExists):
			writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "a database with this name already exists"})
		case errors.Is(createErr, repository.ErrHostAtCapacity), errors.Is(createErr, repository.ErrHostUnavailable):
			writeJSONStatus(w, http.StatusServiceUnavailable, map[string]any{"error": "database hosts are at capacity or unavailable"})
		default:
			writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to reserve a database host"})
		}
		return
	}

	provErr := runManagedProvision(r.Context(), con, rec.ID, chosen, hostPassword, password, adapter)
	refreshed, _ := repository.NewInstanceDatabaseRepository(con).Get(inst.ID, rec.ID)
	if refreshed == nil {
		refreshed = rec
	}
	if provErr != nil {
		auditInst(r, inst.ID, "databases.provision_failed",
			fmt.Sprintf("provisioning failed for %q on host %q: %v", name, chosen.Name, provErr))
		writeJSONStatus(w, http.StatusCreated, map[string]any{
			"database": refreshed, "password": password, "managed": true,
			"warning": "provisioning failed; the allocation was recorded and can be retried",
		})
		return
	}
	auditInst(r, inst.ID, "databases.create",
		fmt.Sprintf("provisioned database %q (%s) on host %q", name, engineName, chosen.Name))
	writeJSONStatus(w, http.StatusCreated, map[string]any{
		"database": refreshed, "password": password, "managed": true,
	})
}

// managedHostCandidates resolves the ordered host list for a managed create.
// Explicit host selection is authorized by database.create plus the same
// engine/allow-list constraints auto-selection uses.
func managedHostCandidates(repo *repository.DatabaseHostRepository, engine, logicalName string, instanceID, requestedID int64) ([]repository.DatabaseHost, error) {
	if requestedID > 0 {
		h, err := repo.Get(requestedID)
		if err != nil {
			if errors.Is(err, repository.ErrDatabaseHostNotFound) {
				return nil, errors.New("selected database host does not exist")
			}
			return nil, err
		}
		if h.Engine != engine {
			return nil, errors.New("selected database host does not support this engine")
		}
		if !h.Enabled || h.Maintenance {
			return nil, errors.New("selected database host is disabled or in maintenance")
		}
		if !repository.HostAllowsInstance(h, instanceID) {
			return nil, errors.New("this instance is not allowed to use the selected database host")
		}
		if !repository.HostAllowsPrefix(h, logicalName) {
			return nil, errors.New("database name prefix is not allowed on the selected host")
		}
		if h.MaxDatabases > 0 && h.Allocations >= h.MaxDatabases {
			return nil, errors.New("selected database host is at capacity")
		}
		return []repository.DatabaseHost{*h}, nil
	}
	all, err := repo.Candidates(engine)
	if err != nil {
		return nil, err
	}
	out := make([]repository.DatabaseHost, 0, len(all))
	for _, h := range all {
		if !repository.HostAllowsInstance(&h, instanceID) {
			continue
		}
		if !repository.HostAllowsPrefix(&h, logicalName) {
			continue
		}
		out = append(out, h)
	}
	return out, nil
}

// runManagedProvision drives one PENDING/FAILED row to ACTIVE. The sidecar
// state transition is the concurrency guard: only one caller can own it.
func runManagedProvision(ctx context.Context, con *sql.DB, databaseID int64, host *repository.DatabaseHost, hostPassword, password string, adapter dbprov.Engine) error {
	provRepo := repository.NewInstanceDatabaseProvisioningRepository(con)
	owned, err := provRepo.StartOperation(databaseID, []string{
		repository.DBStatePending, repository.DBStateFailed, repository.DBStateRecoveryRequired,
	}, repository.DBStateProvisioning)
	if err != nil {
		return err
	}
	if !owned {
		return repository.ErrOperationInProgress
	}
	if err := provRepo.IncrementRetry(databaseID); err != nil {
		return err
	}
	remoteName, remoteUsername, rerr := provRepo.RemoteIdentifiers(databaseID)
	if rerr != nil {
		_ = provRepo.MarkFailed(databaseID, "provisioning metadata missing")
		return rerr
	}
	conn := dbprov.Host{
		ID: host.ID, Name: host.Name, Engine: host.Engine,
		Address: host.Host, Port: host.Port,
		PublicAddress: host.PublicHost, PublicPort: host.PublicPort,
		AdminUsername: host.AdminUsername, AdminPassword: hostPassword,
		TLS: host.TLS, Options: host.Options,
	}
	opCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	res := dbprov.Resource{Name: remoteName, Username: remoteUsername, Password: password}
	if err := adapter.Provision(opCtx, conn, res); err != nil {
		_ = provRepo.MarkFailed(databaseID, "provision: "+err.Error())
		return err
	}
	version := ""
	if v, terr := adapter.Test(opCtx, conn); terr == nil {
		version = v
		_ = repository.NewDatabaseHostRepository(con).TouchHealth(host.ID, v)
	}
	if err := provRepo.MarkActive(databaseID, version, false); err != nil {
		_ = provRepo.MarkRecoveryRequired(databaseID, "database provisioned but local state update failed: "+err.Error())
		return err
	}
	return nil
}

// RetryInstanceDatabaseProvisioningHandler serves POST
// /api/instances/{id}/databases/{db_id}/retry.
func RetryInstanceDatabaseProvisioningHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_databases_page", "databases")
	if !ok {
		return
	}
	defer con.Close()
	if !access.allowsAny(InstPermDatabaseUpdate, InstPermDatabaseRotatePassword) {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}
	id, ok := parseInstanceDatabaseID(w, r)
	if !ok {
		return
	}
	_, _ = repository.NewInstanceDatabaseProvisioningRepository(con).RecoverStaleOperations(id, 10*time.Minute)
	op, err := loadDatabaseOperand(con, inst.ID, id)
	if err != nil {
		writeOperandError(w, err)
		return
	}
	if !op.alloc.Managed || op.prov == nil {
		writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "externally managed allocations have no remote provisioning to retry"})
		return
	}
	if op.prov.State != repository.DBStateFailed && op.prov.State != repository.DBStatePending && op.prov.State != repository.DBStateRecoveryRequired {
		writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "only failed or pending allocations can be retried"})
		return
	}
	password, err := repository.NewInstanceDatabaseRepository(con).RevealPassword(inst.ID, id)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to load credentials"})
		return
	}
	if err := runManagedProvision(context.WithoutCancel(r.Context()), con, id, op.host, op.hostPassword, password, op.engine); err != nil {
		auditInst(r, inst.ID, "databases.retry_failed", fmt.Sprintf("retry failed for database #%d: %v", id, err))
		writeJSONStatus(w, http.StatusBadGateway, map[string]any{"error": "provisioning failed: " + err.Error()})
		return
	}
	auditInst(r, inst.ID, "databases.retry", fmt.Sprintf("retried provisioning for database #%d", id))
	refreshed, _ := repository.NewInstanceDatabaseRepository(con).Get(inst.ID, id)
	writeJSON(w, map[string]any{"ok": true, "database": refreshed})
}

// RevealInstanceDatabaseHandler serves POST
// /api/instances/{id}/databases/{db_id}/reveal.
func RevealInstanceDatabaseHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_databases_page", "databases")
	if !ok {
		return
	}
	defer con.Close()
	if !access.allowsAny(InstPermDatabaseViewPassword, InstPermDatabaseRead) {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}
	id, ok := parseInstanceDatabaseID(w, r)
	if !ok {
		return
	}
	password, err := repository.NewInstanceDatabaseRepository(con).RevealPassword(inst.ID, id)
	if err != nil {
		if errors.Is(err, repository.ErrInstanceDatabaseNotFound) {
			writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "database not found"})
			return
		}
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to reveal password"})
		return
	}
	auditInst(r, inst.ID, "databases.reveal", fmt.Sprintf("revealed password for database #%d", id))
	writeJSON(w, map[string]any{"password": password})
}

// RotateInstanceDatabasePasswordHandler serves POST
// /api/instances/{id}/databases/{db_id}/rotate.
//
// For panel-provisioned allocations the remote login password is changed
// first, then the vault entry. If local persistence fails the panel attempts
// to roll the remote password back; if that also fails the row is flagged
// RECOVERY_REQUIRED instead of claiming success.
func RotateInstanceDatabasePasswordHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_databases_page", "databases")
	if !ok {
		return
	}
	defer con.Close()
	if !access.allowsAny(InstPermDatabaseRotatePassword, InstPermDatabaseUpdate) {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}
	id, ok := parseInstanceDatabaseID(w, r)
	if !ok {
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "invalid payload"})
		return
	}
	_, _ = repository.NewInstanceDatabaseProvisioningRepository(con).RecoverStaleOperations(id, 10*time.Minute)
	op, err := loadDatabaseOperand(con, inst.ID, id)
	if err != nil {
		writeOperandError(w, err)
		return
	}
	if !op.alloc.Managed || op.prov == nil {
		writeJSONStatus(w, http.StatusConflict, map[string]any{
			"error": "externally managed database passwords cannot be rotated by the panel; update the credential on your server and save it with the credentials editor",
		})
		return
	}
	newPassword, err := instanceDBPassword(req.Password)
	if err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	dbRepo := repository.NewInstanceDatabaseRepository(con)
	oldPassword, err := dbRepo.RevealPassword(inst.ID, id)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to load credentials"})
		return
	}
	provRepo := repository.NewInstanceDatabaseProvisioningRepository(con)
	owned, err := provRepo.StartOperation(id,
		[]string{repository.DBStateActive, repository.DBStateRecoveryRequired}, repository.DBStateRotating)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to start rotation"})
		return
	}
	if !owned {
		writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "another operation is in progress for this database"})
		return
	}
	conn := op.hostConnection()
	newRes := op.resource(newPassword)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 60*time.Second)
	defer cancel()
	if err := op.engine.RotatePassword(ctx, conn, newRes); err != nil {
		// A network error can arrive after the engine applied the change.
		// Verify which credential is live before deciding the final state.
		verifyCtx, vcancel := context.WithTimeout(context.WithoutCancel(r.Context()), 20*time.Second)
		defer vcancel()
		if oldErr := op.engine.TestCredentials(verifyCtx, conn, op.resource(oldPassword)); oldErr == nil {
			_ = provRepo.RestoreActive(id, "rotation failed: "+err.Error())
			auditInst(r, inst.ID, "databases.rotate_failed", fmt.Sprintf("rotation failed for database #%d: %v", id, err))
			writeJSONStatus(w, http.StatusBadGateway, map[string]any{"error": "remote password rotation failed: " + err.Error()})
			return
		}
		if newErr := op.engine.TestCredentials(verifyCtx, conn, newRes); newErr == nil {
			if saveErr := dbRepo.RotatePassword(inst.ID, id, newPassword); saveErr == nil {
				_ = provRepo.MarkActive(id, "", true)
				auditInst(r, inst.ID, "databases.rotate",
					fmt.Sprintf("rotation for database #%d succeeded despite a client-side error", id))
				writeJSON(w, map[string]any{"password": newPassword})
				return
			}
		}
		_ = provRepo.MarkRecoveryRequired(id, "remote password rotation outcome is ambiguous: "+err.Error())
		auditInst(r, inst.ID, "databases.rotate_recovery",
			fmt.Sprintf("rotation for database #%d requires manual recovery", id))
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{
			"error": "the password rotation outcome is ambiguous; the panel marked this database for manual recovery",
		})
		return
	}
	if err := dbRepo.RotatePassword(inst.ID, id, newPassword); err != nil {
		oldRes := op.resource(oldPassword)
		if rbErr := op.engine.RotatePassword(ctx, conn, oldRes); rbErr != nil {
			_ = provRepo.MarkRecoveryRequired(id, "remote password changed but vault update and rollback both failed: "+err.Error())
			auditInst(r, inst.ID, "databases.rotate_recovery",
				fmt.Sprintf("rotation for database #%d requires manual recovery", id))
			writeJSONStatus(w, http.StatusInternalServerError, map[string]any{
				"error": "the database password changed remotely but the panel could not save it; manual recovery is required",
			})
			return
		}
		_ = provRepo.RestoreActive(id, "rotation rolled back after local persistence failure")
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{
			"error": "rotation was rolled back because the panel could not persist the new credential",
		})
		return
	}
	if err := provRepo.MarkActive(id, "", true); err != nil {
		_ = provRepo.MarkRecoveryRequired(id, "remote and vault updated but state update failed")
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "rotation completed but state update failed; retry rotate"})
		return
	}
	auditInst(r, inst.ID, "databases.rotate", fmt.Sprintf("rotated password for database #%d", id))
	writeJSON(w, map[string]any{"password": newPassword})
}

// UpdateInstanceDatabaseCredentialsHandler serves PUT
// /api/instances/{id}/databases/{db_id} for externally managed allocations.
func UpdateInstanceDatabaseCredentialsHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_databases_page", "databases")
	if !ok {
		return
	}
	defer con.Close()
	if !access.allows(InstPermDatabaseUpdate) {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}
	id, ok := parseInstanceDatabaseID(w, r)
	if !ok {
		return
	}
	var req struct {
		Host     string `json:"host"`
		Port     int    `json:"port"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&req); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "invalid payload"})
		return
	}
	host := strings.TrimSpace(req.Host)
	if !instanceDBHostRe.MatchString(host) {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "invalid database host"})
		return
	}
	if req.Port < 1 || req.Port > 65535 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "port must be 1-65535"})
		return
	}
	username := strings.TrimSpace(req.Username)
	if !instanceDBUsernameRe.MatchString(username) {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "invalid username"})
		return
	}
	if err := dbprov.ValidatePassword(req.Password); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	err := repository.NewInstanceDatabaseRepository(con).UpdateConnection(inst.ID, id, host, req.Port, username, req.Password)
	if err != nil {
		if errors.Is(err, repository.ErrManagedDatabaseImmutable) {
			writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "panel-provisioned connection details are managed by the panel"})
			return
		}
		writeOperandError(w, err)
		return
	}
	auditInst(r, inst.ID, "databases.credentials_update", fmt.Sprintf("updated external credentials for database #%d", id))
	refreshed, _ := repository.NewInstanceDatabaseRepository(con).Get(inst.ID, id)
	writeJSON(w, map[string]any{"ok": true, "database": refreshed})
}

// TestInstanceDatabaseHandler serves POST
// /api/instances/{id}/databases/{db_id}/test.
func TestInstanceDatabaseHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_databases_page", "databases")
	if !ok {
		return
	}
	defer con.Close()
	if !access.allowsAny(InstPermDatabaseTest, InstPermDatabaseRead) {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}
	id, ok := parseInstanceDatabaseID(w, r)
	if !ok {
		return
	}
	op, err := loadDatabaseOperand(con, inst.ID, id)
	if err != nil {
		writeOperandError(w, err)
		return
	}
	if !op.alloc.Managed || op.prov == nil {
		writeJSONStatus(w, http.StatusConflict, map[string]any{
			"error": "connection tests are only available for panel-provisioned databases; the panel does not dial user-supplied external targets",
		})
		return
	}
	password, err := repository.NewInstanceDatabaseRepository(con).RevealPassword(inst.ID, id)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to load credentials"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	res := op.resource(password)
	if err := op.engine.TestCredentials(ctx, op.hostConnection(), res); err != nil {
		writeJSONStatus(w, http.StatusBadGateway, map[string]any{"ok": false, "error": "connection test failed: " + err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true, "engine_version": op.host.Version})
}

// ExportInstanceDatabaseHandler serves POST
// /api/instances/{id}/databases/{db_id}/export and returns a downloadable
// connection configuration. Passwords are included only when explicitly
// requested by a caller holding password-view rights.
func ExportInstanceDatabaseHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_databases_page", "databases")
	if !ok {
		return
	}
	defer con.Close()
	if !access.allowsAny(InstPermDatabaseExport, InstPermDatabaseRead) {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}
	id, ok := parseInstanceDatabaseID(w, r)
	if !ok {
		return
	}
	var req struct {
		Format          string `json:"format"`
		IncludePassword bool   `json:"include_password"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&req)
	format := strings.ToLower(strings.TrimSpace(req.Format))
	if format == "" {
		format = "json"
	}
	if format != "json" && format != "env" && format != "uri" {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "format must be json, env or uri"})
		return
	}
	op, err := loadDatabaseOperand(con, inst.ID, id)
	if err != nil {
		writeOperandError(w, err)
		return
	}
	password := ""
	if req.IncludePassword {
		if !access.allowsAny(InstPermDatabaseViewPassword, InstPermDatabaseRead) {
			writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "password export requires password-view permission"})
			return
		}
		password, err = repository.NewInstanceDatabaseRepository(con).RevealPassword(inst.ID, id)
		if err != nil {
			writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to load credentials"})
			return
		}
	}
	database := op.alloc.Name
	if op.alloc.Managed && op.prov != nil {
		database = op.prov.RemoteName
	}
	cfg := map[string]any{
		"engine": op.alloc.Engine, "host": op.alloc.Host, "port": op.alloc.Port,
		"database": database, "username": op.alloc.Username,
	}
	var content, contentType, ext string
	switch format {
	case "env":
		contentType = "text/plain; charset=utf-8"
		ext = "env"
		var b strings.Builder
		fmt.Fprintf(&b, "DB_ENGINE=%s\nDB_HOST=%s\nDB_PORT=%d\nDB_DATABASE=%s\nDB_USERNAME=%s\n",
			op.alloc.Engine, op.alloc.Host, op.alloc.Port, database, op.alloc.Username)
		if req.IncludePassword {
			fmt.Fprintf(&b, "DB_PASSWORD=%s\n", password)
			cfg["password"] = password
		}
		content = b.String()
	case "uri":
		contentType = "text/plain; charset=utf-8"
		ext = "txt"
		if req.IncludePassword {
			cfg["password"] = password
			content = op.engine.ConnectionURI(op.connectionInfo(), op.resource(password))
		} else {
			content = fmt.Sprintf("%s://%s:%d/%s", op.alloc.Engine, op.alloc.Host, op.alloc.Port, database)
		}
	default:
		contentType = "application/json"
		ext = "json"
		if req.IncludePassword {
			cfg["password"] = password
			cfg["uri"] = op.engine.ConnectionURI(op.connectionInfo(), op.resource(password))
		}
		cfg["managed"] = op.alloc.Managed
		raw, _ := json.MarshalIndent(cfg, "", "  ")
		content = string(raw)
	}
	auditInst(r, inst.ID, "databases.export",
		fmt.Sprintf("exported %s config for database #%d (include_password=%t)", format, id, req.IncludePassword))
	safeName := strings.ReplaceAll(op.alloc.Name, "/", "_")
	writeJSON(w, map[string]any{
		"filename": fmt.Sprintf("%s-%s.%s", safeName, op.alloc.Engine, ext),
		"content_type": contentType,
		"content":      content,
	})
}

// DeleteInstanceDatabaseHandler serves DELETE
// /api/instances/{id}/databases/{db_id}.
//
// Panel-provisioned allocations support allocation-only removal (default) and
// irreversible remote deletion when delete_database=true and confirm_name
// matches. Externally managed allocations only ever delete the panel record.
func DeleteInstanceDatabaseHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_databases_page", "databases")
	if !ok {
		return
	}
	defer con.Close()
	if !access.allows(InstPermDatabaseDelete) {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}
	id, ok := parseInstanceDatabaseID(w, r)
	if !ok {
		return
	}
	deleteDatabase := r.URL.Query().Get("delete_database") == "true"
	confirmName := strings.TrimSpace(r.URL.Query().Get("confirm_name"))
	if deleteDatabase {
		_, _ = repository.NewInstanceDatabaseProvisioningRepository(con).RecoverStaleOperations(id, 10*time.Minute)
	}
	op, err := loadDatabaseOperand(con, inst.ID, id)
	if err != nil {
		writeOperandError(w, err)
		return
	}
	dbRepo := repository.NewInstanceDatabaseRepository(con)
	if !op.alloc.Managed || op.prov == nil {
		if deleteDatabase {
			writeJSONStatus(w, http.StatusConflict, map[string]any{
				"error": "externally managed databases are never deleted by the panel; only the allocation record is removed",
			})
			return
		}
		if err := dbRepo.Delete(inst.ID, id); err != nil {
			writeOperandError(w, err)
			return
		}
		auditInst(r, inst.ID, "databases.delete", fmt.Sprintf("deleted external allocation #%d (%s)", id, op.alloc.Name))
		writeJSON(w, map[string]any{"ok": true, "deleted_database": false, "externally_managed": true})
		return
	}
	if !deleteDatabase {
		if err := dbRepo.Delete(inst.ID, id); err != nil {
			writeOperandError(w, err)
			return
		}
		auditInst(r, inst.ID, "databases.delete_allocation",
			fmt.Sprintf("removed allocation #%d (%s) and left the managed database in place", id, op.alloc.Name))
		writeJSON(w, map[string]any{"ok": true, "deleted_database": false, "externally_managed": false})
		return
	}
	if confirmName != op.alloc.Name {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{
			"error": "confirm_name must match the allocation name to delete the actual database",
		})
		return
	}
	provRepo := repository.NewInstanceDatabaseProvisioningRepository(con)
	owned, err := provRepo.StartOperation(id,
		[]string{repository.DBStateActive, repository.DBStateFailed,
			repository.DBStateDeleteFailed, repository.DBStateRecoveryRequired},
		repository.DBStateDeleting)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to start deletion"})
		return
	}
	if !owned {
		writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "another operation is in progress for this database"})
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 60*time.Second)
	defer cancel()
	if err := op.engine.Drop(ctx, op.hostConnection(), op.resource("")); err != nil {
		_ = provRepo.MarkDeleteFailed(id, "delete failed: "+err.Error())
		auditInst(r, inst.ID, "databases.delete_failed", fmt.Sprintf("database deletion failed for #%d: %v", id, err))
		writeJSONStatus(w, http.StatusBadGateway, map[string]any{"error": "remote database deletion failed: " + err.Error()})
		return
	}
	if err := dbRepo.Delete(inst.ID, id); err != nil {
		_ = provRepo.MarkRecoveryRequired(id, "remote database dropped but local record deletion failed")
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "remote database dropped but the allocation record could not be removed; retry"})
		return
	}
	auditInst(r, inst.ID, "databases.delete_database",
		fmt.Sprintf("deleted managed database #%d (%s) and its login", id, op.alloc.Name))
	writeJSON(w, map[string]any{"ok": true, "deleted_database": true, "externally_managed": false})
}

// ---------------------------------------------------------------------------
// shared helpers
// ---------------------------------------------------------------------------

type databaseOperand struct {
	alloc        *repository.InstanceDatabase
	prov         *repository.InstanceDatabaseProvisioning
	host         *repository.DatabaseHost
	engine       dbprov.Engine
	hostPassword string
}

func (o *databaseOperand) hostConnection() dbprov.Host {
	return dbprov.Host{
		ID: o.host.ID, Name: o.host.Name, Engine: o.host.Engine,
		Address: o.host.Host, Port: o.host.Port,
		PublicAddress: o.host.PublicHost, PublicPort: o.host.PublicPort,
		AdminUsername: o.host.AdminUsername, AdminPassword: o.hostPassword,
		TLS: o.host.TLS, Options: o.host.Options,
	}
}

func (o *databaseOperand) connectionInfo() dbprov.Host {
	h := o.hostConnection()
	h.AdminUsername = ""
	h.AdminPassword = ""
	return h
}

func (o *databaseOperand) resource(password string) dbprov.Resource {
	res := dbprov.Resource{Name: o.alloc.Name, Username: o.alloc.Username, Password: password}
	if o.prov != nil {
		res.Name = o.prov.RemoteName
		res.Username = o.prov.RemoteUsername
	}
	return res
}

func loadDatabaseOperand(con *sql.DB, instanceID, databaseID int64) (*databaseOperand, error) {
	alloc, err := repository.NewInstanceDatabaseRepository(con).Get(instanceID, databaseID)
	if err != nil {
		return nil, err
	}
	op := &databaseOperand{alloc: alloc}
	adapter, ok := dbprov.For(alloc.Engine)
	if !ok {
		return nil, fmt.Errorf("engine %q is not supported by this panel", alloc.Engine)
	}
	op.engine = adapter
	if !alloc.Managed {
		return op, nil
	}
	prov, err := repository.NewInstanceDatabaseProvisioningRepository(con).Get(instanceID, databaseID)
	if err != nil {
		return nil, err
	}
	op.prov = prov
	hostRepo := repository.NewDatabaseHostRepository(con)
	host, err := hostRepo.Get(prov.HostID)
	if err != nil {
		return nil, err
	}
	op.host = host
	hostPassword, err := hostRepo.RevealAdminPassword(prov.HostID)
	if err != nil {
		return nil, err
	}
	op.hostPassword = hostPassword
	return op, nil
}

func writeOperandError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, repository.ErrInstanceDatabaseNotFound), errors.Is(err, repository.ErrProvisioningNotFound):
		writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "database not found"})
	case errors.Is(err, repository.ErrDatabaseHostNotFound):
		writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "the database host for this allocation no longer exists"})
	case errors.Is(err, repository.ErrOperationInProgress):
		writeJSONStatus(w, http.StatusConflict, map[string]any{"error": err.Error()})
	default:
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
	}
}

func parseInstanceDatabaseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "db_id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "invalid database id"})
		return 0, false
	}
	return id, true
}

// instanceDBPassword validates a supplied password or generates a strong one
// using the shared credential policy.
func instanceDBPassword(supplied string) (string, error) {
	if supplied == "" {
		return dbprov.GeneratePassword()
	}
	if err := dbprov.ValidatePassword(supplied); err != nil {
		return "", err
	}
	return supplied, nil
}

// defaultInstanceDBUsername builds a MySQL-safe username (max 32 chars) from
// the instance id and database name for externally managed records.
func defaultInstanceDBUsername(instanceID int64, name string) string {
	base := fmt.Sprintf("ks%d_%s", instanceID, name)
	if len(base) > 32 {
		base = base[:32]
		base = strings.TrimRight(base, "_")
	}
	return base
}
