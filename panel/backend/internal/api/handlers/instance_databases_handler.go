// Package handlers: instance_databases_handler.go owns the native instance
// Databases page API. Records are panel-side allocation metadata: the
// password is sealed with the instance vault and only the audited reveal
// endpoint returns it in cleartext.

package handlers

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/example/kspanel/internal/permissions"
	"github.com/example/kspanel/internal/repository"
	"github.com/go-chi/chi/v5"
)

const maxInstanceDatabases = 25

var (
	instanceDBNameRe     = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	instanceDBHostRe     = regexp.MustCompile(`^[A-Za-z0-9_.:\-]{1,255}$`)
	instanceDBUsernameRe = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)
	instanceDBEngines    = map[string]int{
		"mysql":    3306,
		"mariadb":  3306,
		"postgres": 5432,
		"mongodb":  27017,
		"redis":    6379,
	}
)

// ListInstanceDatabasesHandler serves GET /api/instances/{id}/databases.
func ListInstanceDatabasesHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_databases_page", "databases")
	if !ok {
		return
	}
	defer con.Close()
	if !access.allows(permissions.InstancesViewKey) {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}
	rows, err := repository.NewInstanceDatabaseRepository(con).List(inst.ID)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to load databases"})
		return
	}
	engines := make([]string, 0, len(instanceDBEngines))
	for engine := range instanceDBEngines {
		engines = append(engines, engine)
	}
	sort.Strings(engines)
	writeJSON(w, map[string]any{
		"databases":  rows,
		"engines":    engines,
		"can_manage": access.Unrestricted || access.allows(permissions.InstancesEditKey),
	})
}

// CreateInstanceDatabaseHandler serves POST /api/instances/{id}/databases.
func CreateInstanceDatabaseHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_databases_page", "databases")
	if !ok {
		return
	}
	defer con.Close()
	if !access.allows(permissions.InstancesEditKey) {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}

	var req struct {
		Name     string `json:"name"`
		Engine   string `json:"engine"`
		Host     string `json:"host"`
		Port     int    `json:"port"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&req); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "invalid payload"})
		return
	}

	name := strings.ToLower(strings.TrimSpace(req.Name))
	if !instanceDBNameRe.MatchString(name) {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "name must start with a letter and contain only lowercase letters, digits and underscores (max 32)"})
		return
	}
	engine := strings.ToLower(strings.TrimSpace(req.Engine))
	defaultPort, engineOK := instanceDBEngines[engine]
	if !engineOK {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "unsupported database engine"})
		return
	}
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
		port = defaultPort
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
	db, err := dbRepo.Create(inst.ID, repository.InstanceDatabaseInput{
		Name: name, Engine: engine, Host: host, Port: port, Username: username, Password: password,
	})
	if err != nil {
		if err == repository.ErrInstanceDatabaseExists {
			writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "a database with this name already exists"})
			return
		}
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to create database"})
		return
	}
	auditInst(r, inst.ID, "databases.create", fmt.Sprintf("created database %q (%s)", name, engine))
	writeJSONStatus(w, http.StatusCreated, map[string]any{"database": db, "password": password})
}

// RevealInstanceDatabaseHandler serves POST
// /api/instances/{id}/databases/{db_id}/reveal.
func RevealInstanceDatabaseHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_databases_page", "databases")
	if !ok {
		return
	}
	defer con.Close()
	if !access.allows(permissions.InstancesViewKey) {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}
	id, ok := parseInstanceDatabaseID(w, r)
	if !ok {
		return
	}
	password, err := repository.NewInstanceDatabaseRepository(con).RevealPassword(inst.ID, id)
	if err != nil {
		if err == repository.ErrInstanceDatabaseNotFound {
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
func RotateInstanceDatabasePasswordHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_databases_page", "databases")
	if !ok {
		return
	}
	defer con.Close()
	if !access.allows(permissions.InstancesEditKey) {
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
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&req); err != nil && err != io.EOF {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "invalid payload"})
		return
	}
	password, err := instanceDBPassword(req.Password)
	if err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if err := repository.NewInstanceDatabaseRepository(con).RotatePassword(inst.ID, id, password); err != nil {
		if err == repository.ErrInstanceDatabaseNotFound {
			writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "database not found"})
			return
		}
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to rotate password"})
		return
	}
	auditInst(r, inst.ID, "databases.rotate", fmt.Sprintf("rotated password for database #%d", id))
	writeJSON(w, map[string]any{"password": password})
}

// DeleteInstanceDatabaseHandler serves DELETE
// /api/instances/{id}/databases/{db_id}.
func DeleteInstanceDatabaseHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_databases_page", "databases")
	if !ok {
		return
	}
	defer con.Close()
	if !access.allows(permissions.InstancesEditKey) {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}
	id, ok := parseInstanceDatabaseID(w, r)
	if !ok {
		return
	}
	if err := repository.NewInstanceDatabaseRepository(con).Delete(inst.ID, id); err != nil {
		if err == repository.ErrInstanceDatabaseNotFound {
			writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "database not found"})
			return
		}
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to delete database"})
		return
	}
	auditInst(r, inst.ID, "databases.delete", fmt.Sprintf("deleted database #%d", id))
	writeJSON(w, map[string]any{"ok": true})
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
// when empty. Generated passwords are 24 chars from an unambiguous alphabet.
func instanceDBPassword(supplied string) (string, error) {
	if supplied == "" {
		const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
		buf := make([]byte, 24)
		if _, err := rand.Read(buf); err != nil {
			return "", fmt.Errorf("failed to generate password")
		}
		for i := range buf {
			buf[i] = alphabet[int(buf[i])%len(alphabet)]
		}
		return string(buf), nil
	}
	if len(supplied) < 8 || len(supplied) > 128 {
		return "", fmt.Errorf("password must be 8-128 characters")
	}
	for _, r := range supplied {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("password contains control characters")
		}
	}
	return supplied, nil
}

// defaultInstanceDBUsername builds a MySQL-safe username (max 32 chars) from
// the instance id and database name.
func defaultInstanceDBUsername(instanceID int64, name string) string {
	base := fmt.Sprintf("ks%d_%s", instanceID, name)
	if len(base) > 32 {
		base = base[:32]
		base = strings.TrimRight(base, "_")
	}
	return base
}
