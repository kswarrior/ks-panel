// Package handlers: instance_users_handler.go owns the native instance Users
// page API. It links existing panel accounts to an instance and stores the
// per-instance permission keys the account is granted. The owner is implicit
// (instances.owner_id) and cannot be added or removed here.

package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/example/kspanel/internal/repository"
	"github.com/go-chi/chi/v5"
)

const maxInstanceUsers = 50

type instancePermissionDef struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Group string `json:"group"`
}

// instancePermissionCatalog is the server-side allow-list for per-instance
// user permissions. Keys mirror the Pterodactyl client permission set so the
// page feels familiar; the frontend renders groups in this order.
var instancePermissionCatalog = []instancePermissionDef{
	{"control.console", "Console access", "Control"},
	{"control.start", "Start server", "Control"},
	{"control.stop", "Stop server", "Control"},
	{"control.restart", "Restart server", "Control"},
	{"user.create", "Create users", "Users"},
	{"user.read", "View users", "Users"},
	{"user.update", "Update users", "Users"},
	{"user.delete", "Delete users", "Users"},
	{"file.create", "Create files", "Files"},
	{"file.read", "Read files", "Files"},
	{"file.update", "Update files", "Files"},
	{"file.delete", "Delete files", "Files"},
	{"file.archive", "Archive files", "Files"},
	{"file.sftp", "SFTP access", "Files"},
	{"allocation.read", "View allocations", "Allocations"},
	{"allocation.create", "Create allocations", "Allocations"},
	{"allocation.update", "Update allocations", "Allocations"},
	{"allocation.delete", "Delete allocations", "Allocations"},
	{"startup.read", "View startup", "Startup"},
	{"startup.update", "Update startup", "Startup"},
	{"startup.docker", "Docker image", "Startup"},
	{"database.create", "Create databases", "Databases"},
	{"database.read", "View databases", "Databases"},
	{"database.update", "Update databases", "Databases"},
	{"database.delete", "Delete databases", "Databases"},
	{"schedule.create", "Create schedules", "Schedules"},
	{"schedule.read", "View schedules", "Schedules"},
	{"schedule.update", "Update schedules", "Schedules"},
	{"schedule.delete", "Delete schedules", "Schedules"},
	{"settings.rename", "Rename server", "Settings"},
	{"settings.reinstall", "Reinstall server", "Settings"},
	{"activity.read", "View activity", "Settings"},
}

var instancePermissionKeys = func() map[string]bool {
	out := make(map[string]bool, len(instancePermissionCatalog))
	for _, p := range instancePermissionCatalog {
		out[p.Key] = true
	}
	return out
}()

// defaultInstancePermissions is applied when a new subuser is added without an
// explicit permissions array.
var defaultInstancePermissions = []string{"control.console", "control.start", "control.stop", "control.restart"}

type instanceUserDTO struct {
	ID          int64    `json:"id"`
	InstanceID  int64    `json:"instance_id"`
	UserID      int64    `json:"user_id"`
	Username    string   `json:"username"`
	Email       string   `json:"email"`
	Permissions []string `json:"permissions"`
	CreatedAt   string   `json:"created_at"`
}

type instanceOwnerDTO struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Email    string `json:"email"`
}

// ListInstanceUsersHandler serves GET /api/instances/{id}/users.
func ListInstanceUsersHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_users_page", "users")
	if !ok {
		return
	}
	defer con.Close()
	if !access.allows("user.read") {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}

	userRepo := repository.NewUserRepository(con)
	var owner *instanceOwnerDTO
	if inst.OwnerID != 0 {
		if u, err := userRepo.GetByID(inst.OwnerID); err == nil && u != nil {
			owner = &instanceOwnerDTO{ID: u.ID, Username: u.Username, Email: u.Email}
		}
	}
	rows, err := repository.NewInstanceUserRepository(con).List(inst.ID)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to load instance users"})
		return
	}
	users := make([]instanceUserDTO, 0, len(rows))
	for _, u := range rows {
		users = append(users, instanceUserDTO{
			ID:          u.ID,
			InstanceID:  u.InstanceID,
			UserID:      u.UserID,
			Username:    u.Username,
			Email:       u.Email,
			Permissions: u.Permissions,
			CreatedAt:   u.CreatedAt,
		})
	}
	writeJSON(w, map[string]any{
		"owner":       owner,
		"users":       users,
		"permissions": instancePermissionCatalog,
		"can_manage":  access.Unrestricted || access.allows("user.update"),
	})
}

// AddInstanceUserHandler serves POST /api/instances/{id}/users.
func AddInstanceUserHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_users_page", "users")
	if !ok {
		return
	}
	defer con.Close()
	if !access.allows("user.create") {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}

	var req struct {
		Identifier  string    `json:"identifier"`
		Permissions *[]string `json:"permissions"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&req); err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "invalid payload"})
		return
	}
	identifier := strings.TrimSpace(req.Identifier)
	if identifier == "" || len(identifier) > 255 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "username or email is required"})
		return
	}
	perms := defaultInstancePermissions
	if req.Permissions != nil {
		clean, perr := sanitizeInstancePermissions(*req.Permissions)
		if perr != nil {
			writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": perr.Error()})
			return
		}
		perms = clean
	}

	userRepo := repository.NewUserRepository(con)
	user, err := userRepo.GetByUsernameOrEmail(identifier)
	if err != nil || user == nil {
		writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "user not found"})
		return
	}
	if user.Suspended != 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "suspended users cannot be added"})
		return
	}
	if user.ID == inst.OwnerID {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "the owner is already the primary instance user"})
		return
	}
	userRepoLink := repository.NewInstanceUserRepository(con)
	count, err := userRepoLink.Count(inst.ID)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to add instance user"})
		return
	}
	if count >= maxInstanceUsers {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": fmt.Sprintf("instance user limit reached (%d)", maxInstanceUsers)})
		return
	}
	id, err := userRepoLink.Add(inst.ID, user.ID, perms)
	if err != nil {
		if err == repository.ErrInstanceUserExists {
			writeJSONStatus(w, http.StatusConflict, map[string]any{"error": "user is already linked to this instance"})
			return
		}
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to add instance user"})
		return
	}
	auditInst(r, inst.ID, "users.add", fmt.Sprintf("linked user %q", user.Username))
	writeJSONStatus(w, http.StatusCreated, map[string]any{
		"user": instanceUserDTO{
			ID:          id,
			InstanceID:  inst.ID,
			UserID:      user.ID,
			Username:    user.Username,
			Email:       user.Email,
			Permissions: perms,
		},
	})
}

// UpdateInstanceUserHandler serves PUT /api/instances/{id}/users/{user_id}.
func UpdateInstanceUserHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_users_page", "users")
	if !ok {
		return
	}
	defer con.Close()
	if !access.allows("user.update") {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}
	targetID, ok := parseInstanceUserID(w, r)
	if !ok {
		return
	}
	var req struct {
		Permissions *[]string `json:"permissions"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&req); err != nil || req.Permissions == nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "permissions are required"})
		return
	}
	perms, err := sanitizeInstancePermissions(*req.Permissions)
	if err != nil {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if err := repository.NewInstanceUserRepository(con).UpdatePermissions(inst.ID, targetID, perms); err != nil {
		if err == repository.ErrInstanceUserNotFound {
			writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "instance user not found"})
			return
		}
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to update instance user"})
		return
	}
	auditInst(r, inst.ID, "users.update", fmt.Sprintf("updated permissions for user #%d", targetID))
	writeJSON(w, map[string]any{"ok": true, "user_id": targetID, "permissions": perms})
}

// DeleteInstanceUserHandler serves DELETE /api/instances/{id}/users/{user_id}.
func DeleteInstanceUserHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, access, ok := loadInstancePageAccess(w, r, "show_users_page", "users")
	if !ok {
		return
	}
	defer con.Close()
	if !access.allows("user.delete") {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}
	targetID, ok := parseInstanceUserID(w, r)
	if !ok {
		return
	}
	if err := repository.NewInstanceUserRepository(con).Remove(inst.ID, targetID); err != nil {
		if err == repository.ErrInstanceUserNotFound {
			writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "instance user not found"})
			return
		}
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "failed to remove instance user"})
		return
	}
	auditInst(r, inst.ID, "users.remove", fmt.Sprintf("unlinked user #%d", targetID))
	writeJSON(w, map[string]any{"ok": true})
}

func parseInstanceUserID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "user_id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "invalid user id"})
		return 0, false
	}
	return id, true
}

// sanitizeInstancePermissions trims, de-duplicates and sorts permission keys,
// rejecting anything outside the catalog.
func sanitizeInstancePermissions(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, raw := range in {
		key := strings.TrimSpace(raw)
		if key == "" {
			continue
		}
		if !instancePermissionKeys[key] {
			return nil, fmt.Errorf("unknown permission %q", key)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
	}
	sort.Strings(out)
	return out, nil
}
