// Package handlers: database_host_handler.go owns the administrator
// database-host manager. Hosts store encrypted administrative credentials;
// those credentials never appear in any response and are only decrypted by the
// provisioning orchestration path.

package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/example/kspanel/internal/dbprov"
	"github.com/example/kspanel/internal/repository"
	"github.com/go-chi/chi/v5"
)

var (
	databaseHostNameRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.\-]{0,63}$`)
	databaseHostPrefixRe  = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)
	databaseHostUserRe    = regexp.MustCompile(`^[^\s'"{}\[\]]{1,128}$`)
)

type databaseHostRequest struct {
	Name             string `json:"name"`
	Engine           string `json:"engine"`
	Host             string `json:"host"`
	Port             int    `json:"port"`
	PublicHost       string `json:"public_host"`
	PublicPort       int    `json:"public_port"`
	AdminUsername    string `json:"admin_username"`
	AdminPassword    string `json:"admin_password"`
	TLS              bool   `json:"tls"`
	Options          string `json:"options"`
	Enabled          *bool  `json:"enabled"`
	Maintenance      bool   `json:"maintenance"`
	Priority         int    `json:"priority"`
	MaxDatabases     int    `json:"max_databases"`
	AllowedPrefixes  string `json:"allowed_prefixes"`
	AllowedInstances string `json:"allowed_instances"`
}

func (req *databaseHostRequest) toInput(create bool) (repository.DatabaseHostInput, error) {
	name := strings.TrimSpace(req.Name)
	if !databaseHostNameRe.MatchString(name) {
		return repository.DatabaseHostInput{}, errors.New("host name must be 1-64 letters, digits, dots, underscores or hyphens")
	}
	engineName := strings.ToLower(strings.TrimSpace(req.Engine))
	adapter, ok := dbprov.For(engineName)
	if !ok {
		return repository.DatabaseHostInput{}, errors.New("unsupported database engine")
	}
	engineName = adapter.Name()
	address := strings.TrimSpace(req.Host)
	if err := dbprov.ValidateAddress(address); err != nil {
		return repository.DatabaseHostInput{}, err
	}
	port := req.Port
	if port == 0 {
		port = adapter.DefaultPort()
	}
	if port < 1 || port > 65535 {
		return repository.DatabaseHostInput{}, errors.New("port must be 1-65535")
	}
	publicHost := strings.TrimSpace(req.PublicHost)
	if publicHost != "" {
		if err := dbprov.ValidateAddress(publicHost); err != nil {
			return repository.DatabaseHostInput{}, errors.New("invalid public host: " + err.Error())
		}
	}
	publicPort := req.PublicPort
	if publicPort < 0 || publicPort > 65535 {
		return repository.DatabaseHostInput{}, errors.New("public port must be 1-65535 or 0 for the internal port")
	}
	adminUser := strings.TrimSpace(req.AdminUsername)
	if !databaseHostUserRe.MatchString(adminUser) {
		return repository.DatabaseHostInput{}, errors.New("administrative username is required (max 128, no whitespace or quotes)")
	}
	if create && req.AdminPassword == "" {
		return repository.DatabaseHostInput{}, errors.New("administrative password is required")
	}
	if req.AdminPassword != "" {
		if err := dbprov.ValidatePassword(req.AdminPassword); err != nil {
			return repository.DatabaseHostInput{}, err
		}
	}
	options := strings.TrimSpace(req.Options)
	if options != "" {
		if len(options) > 1024 {
			return repository.DatabaseHostInput{}, errors.New("options must be at most 1024 characters")
		}
		var parsed map[string]any
		if err := json.Unmarshal([]byte(options), &parsed); err != nil {
			return repository.DatabaseHostInput{}, errors.New(`options must be a JSON object (e.g. {"sslmode":"require"})`)
		}
	}
	if req.Priority < 0 || req.Priority > 10000 {
		return repository.DatabaseHostInput{}, errors.New("priority must be 0-10000")
	}
	if req.MaxDatabases < 0 {
		return repository.DatabaseHostInput{}, errors.New("max_databases must be 0 (unlimited) or a positive number")
	}
	prefixes := strings.TrimSpace(req.AllowedPrefixes)
	if prefixes != "" {
		for _, part := range strings.Split(prefixes, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if !databaseHostPrefixRe.MatchString(part) {
				return repository.DatabaseHostInput{}, errors.New("allowed prefixes must be comma-separated lowercase letters, digits or underscores")
			}
		}
	}
	instances := strings.TrimSpace(req.AllowedInstances)
	if instances != "" {
		for _, part := range strings.Split(instances, ",") {
			part = strings.TrimSpace(part)
			if part == "" || part == "*" {
				continue
			}
			if n, err := strconv.ParseInt(part, 10, 64); err != nil || n <= 0 {
				return repository.DatabaseHostInput{}, errors.New("allowed instances must be comma-separated instance IDs or *")
			}
		}
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	return repository.DatabaseHostInput{
		Name: name, Engine: engineName, Host: address, Port: port,
		PublicHost: publicHost, PublicPort: publicPort,
		AdminUsername: adminUser, AdminPassword: req.AdminPassword,
		TLS: req.TLS, Options: options, Enabled: enabled, Maintenance: req.Maintenance,
		Priority: req.Priority, MaxDatabases: req.MaxDatabases,
		AllowedPrefixes: prefixes, AllowedInstances: instances,
	}, nil
}

// ListDatabaseHostsHandler serves GET /api/database-hosts.
func ListDatabaseHostsHandler(w http.ResponseWriter, r *http.Request) {
	con, err := repository.OpenDB()
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "server error"})
		return
	}
	defer con.Close()
	hosts, err := repository.NewDatabaseHostRepository(con).List()
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to load database hosts"})
		return
	}
	writeJSON(w, map[string]any{"hosts": hosts})
}

// CreateDatabaseHostHandler serves POST /api/database-hosts.
func CreateDatabaseHostHandler(w http.ResponseWriter, r *http.Request) {
	var req databaseHostRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&req); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "invalid payload"})
		return
	}
	in, verr := req.toInput(true)
	if verr != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": verr.Error()})
		return
	}
	con, err := repository.OpenDB()
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "server error"})
		return
	}
	defer con.Close()
	host, err := repository.NewDatabaseHostRepository(con).Create(in)
	if err != nil {
		if errors.Is(err, repository.ErrDatabaseHostNameExists) {
			writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "a database host with this name already exists"})
			return
		}
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to create database host"})
		return
	}
	RecordActivity(r, repository.ActivityInput{
		Category: "system", Action: "database_host.create", Message: "created database host " + host.Name,
	})
	writeJSONStatus(w, http.StatusCreated, map[string]any{"host": host})
}

// UpdateDatabaseHostHandler serves PUT /api/database-hosts/{host_id}.
func UpdateDatabaseHostHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := parseDatabaseHostID(w, r)
	if !ok {
		return
	}
	var req databaseHostRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&req); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "invalid payload"})
		return
	}
	in, verr := req.toInput(false)
	if verr != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": verr.Error()})
		return
	}
	con, err := repository.OpenDB()
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "server error"})
		return
	}
	defer con.Close()
	repo := repository.NewDatabaseHostRepository(con)
	existing, err := repo.Get(id)
	if err != nil {
		writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "database host not found"})
		return
	}
	if existing.Engine != in.Engine && existing.Allocations > 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{
			"error": "cannot change the engine of a host that still has managed allocations",
		})
		return
	}
	host, err := repo.Update(id, in)
	if err != nil {
		if errors.Is(err, repository.ErrDatabaseHostNameExists) {
			writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "a database host with this name already exists"})
			return
		}
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to update database host"})
		return
	}
	RecordActivity(r, repository.ActivityInput{
		Category: "system", Action: "database_host.update", Message: "updated database host " + host.Name,
	})
	writeJSON(w, map[string]any{"host": host})
}

// DeleteDatabaseHostHandler serves DELETE /api/database-hosts/{host_id}.
func DeleteDatabaseHostHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := parseDatabaseHostID(w, r)
	if !ok {
		return
	}
	con, err := repository.OpenDB()
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "server error"})
		return
	}
	defer con.Close()
	repo := repository.NewDatabaseHostRepository(con)
	host, err := repo.Get(id)
	if err != nil {
		writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "database host not found"})
		return
	}
	if err := repo.Delete(id); err != nil {
		if strings.Contains(err.Error(), "still has managed allocations") {
			writeJSONStatus(w, http.StatusConflict, map[string]any{
				"error": "this host still has panel-managed databases; remove or migrate those allocations first",
			})
			return
		}
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to delete database host"})
		return
	}
	RecordActivity(r, repository.ActivityInput{
		Category: "system", Action: "database_host.delete", Message: "deleted database host " + host.Name,
	})
	writeJSON(w, map[string]any{"ok": true})
}

// TestDatabaseHostHandler serves POST /api/database-hosts/{host_id}/test.
func TestDatabaseHostHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := parseDatabaseHostID(w, r)
	if !ok {
		return
	}
	con, err := repository.OpenDB()
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "server error"})
		return
	}
	defer con.Close()
	repo := repository.NewDatabaseHostRepository(con)
	host, err := repo.Get(id)
	if err != nil {
		writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "database host not found"})
		return
	}
	adapter, supported := dbprov.For(host.Engine)
	if !supported {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "unsupported database engine"})
		return
	}
	password, err := repo.RevealAdminPassword(id)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "failed to load administrative credentials"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	version, terr := adapter.Test(ctx, dbprov.Host{
		ID: host.ID, Name: host.Name, Engine: host.Engine,
		Address: host.Host, Port: host.Port,
		PublicAddress: host.PublicHost, PublicPort: host.PublicPort,
		AdminUsername: host.AdminUsername, AdminPassword: password,
		TLS: host.TLS, Options: host.Options,
	})
	if terr != nil {
		_ = repo.SetHealth(id, "unhealthy", "", terr.Error())
		writeJSONStatus(w, http.StatusBadGateway, map[string]any{"ok": false, "error": terr.Error()})
		return
	}
	_ = repo.SetHealth(id, "healthy", version, "")
	writeJSON(w, map[string]any{"ok": true, "version": version})
}

// ListDatabaseHostAllocationsHandler serves
// GET /api/database-hosts/{host_id}/allocations.
func ListDatabaseHostAllocationsHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := parseDatabaseHostID(w, r)
	if !ok {
		return
	}
	con, err := repository.OpenDB()
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "server error"})
		return
	}
	defer con.Close()
	if _, err := repository.NewDatabaseHostRepository(con).Get(id); err != nil {
		writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "database host not found"})
		return
	}
	rows, err := repository.NewInstanceDatabaseProvisioningRepository(con).ListByHost(id)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to load allocations"})
		return
	}
	writeJSON(w, map[string]any{"allocations": rows})
}

// DatabaseHostCapabilitiesHandler serves GET /api/database-hosts/engines and
// advertises which engines have real adapters and which support backups.
func DatabaseHostCapabilitiesHandler(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	for _, name := range dbprov.Supported() {
		adapter, ok := dbprov.For(name)
		if !ok {
			continue
		}
		out = append(out, map[string]any{
			"engine":           adapter.Name(),
			"default_port":     adapter.DefaultPort(),
			"max_database_len": adapter.MaxDatabaseNameLen(),
			"max_username_len": adapter.MaxUsernameLen(),
			"backup_supported": dbprov.BackupSupported(name),
		})
	}
	writeJSON(w, map[string]any{"engines": out})
}

func parseDatabaseHostID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "host_id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "invalid database host id"})
		return 0, false
	}
	return id, true
}
