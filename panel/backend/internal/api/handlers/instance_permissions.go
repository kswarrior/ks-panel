// Package handlers: instance_permissions.go is the single source of truth for
// the instance-scoped "page.action" permission catalog. These keys are stored
// per linked instance_users row and enforced on every /api/instances/{id}/...
// route. They are intentionally distinct from the panel-wide AREA_ACTION keys.

package handlers

import (
	"net/http"

	"github.com/example/kspanel/internal/permissions"
	"github.com/example/kspanel/internal/repository"
)

// Instance-scoped permission keys. Grouped by the page they back.
const (
	InstPermControlConsole   = "terminal.access"
	InstPermControlStart     = "details.start"
	InstPermControlStop      = "details.stop"
	InstPermControlRestart   = "details.restart"
	InstPermControlKill      = "details.kill"
	InstPermControlReinstall = "details.reinstall"
	InstPermControlSuspend   = "details.suspend"

	InstPermUserCreate = "users.create"
	InstPermUserRead   = "users.read"
	InstPermUserUpdate = "users.update"
	InstPermUserDelete = "users.delete"

	InstPermFileCreate  = "files.create"
	InstPermFileRead    = "files.read"
	InstPermFileUpdate  = "files.update"
	InstPermFileDelete  = "files.delete"
	InstPermFileArchive = "files.archive"
	InstPermSftpAccess  = "sftp.access"

	InstPermPortRead   = "ports.read"
	InstPermPortUpdate = "ports.update"

	InstPermEnvRead   = "env.read"
	InstPermEnvUpdate = "env.update"

	InstPermDatabaseCreate         = "databases.create"
	InstPermDatabaseRead           = "databases.read"
	InstPermDatabaseUpdate         = "databases.update"
	InstPermDatabaseDelete         = "databases.delete"
	InstPermDatabaseViewPassword   = "databases.view_password"
	InstPermDatabaseRotatePassword = "databases.rotate_password"
	InstPermDatabaseTest           = "databases.test_connection"
	InstPermDatabaseExport         = "databases.export"
	InstPermDatabaseBackup         = "databases.backup"

	InstPermAutomationCreate = "automation.create"
	InstPermAutomationRead   = "automation.read"
	InstPermAutomationUpdate = "automation.update"
	InstPermAutomationDelete = "automation.delete"

	InstPermManageRename = "manage.rename"
	InstPermManageUpdate = "manage.update"

	InstPermActivityRead = "activity.read"
)

// instancePermissionDef is one catalog row rendered by the Users page modal.
type instancePermissionDef struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Group string `json:"group"`
}

// instancePermissionCatalog is the server-side allow-list for per-instance
// user permissions. The frontend mirrors this order (see
// features/instances/utils/instancePermissions.ts).
var instancePermissionCatalog = []instancePermissionDef{
	{InstPermControlConsole, "Console access", "Terminal"},

	{InstPermControlStart, "Start server", "Details"},
	{InstPermControlStop, "Stop server", "Details"},
	{InstPermControlRestart, "Restart server", "Details"},
	{InstPermControlKill, "Kill server", "Details"},
	{InstPermControlReinstall, "Reinstall server", "Details"},
	{InstPermControlSuspend, "Suspend server", "Details"},

	{InstPermUserCreate, "Create users", "Users"},
	{InstPermUserRead, "View users", "Users"},
	{InstPermUserUpdate, "Update users", "Users"},
	{InstPermUserDelete, "Delete users", "Users"},

	{InstPermFileCreate, "Create files", "Files"},
	{InstPermFileRead, "Read files", "Files"},
	{InstPermFileUpdate, "Update files", "Files"},
	{InstPermFileDelete, "Delete files", "Files"},
	{InstPermFileArchive, "Archive files", "Files"},
	{InstPermSftpAccess, "SFTP access", "SFTP"},

	{InstPermPortRead, "View ports", "Ports"},
	{InstPermPortUpdate, "Update ports", "Ports"},

	{InstPermEnvRead, "View env secrets", "Env"},
	{InstPermEnvUpdate, "Update env secrets", "Env"},

	{InstPermDatabaseCreate, "Create databases", "Databases"},
	{InstPermDatabaseRead, "View databases", "Databases"},
	{InstPermDatabaseUpdate, "Update databases", "Databases"},
	{InstPermDatabaseDelete, "Delete databases", "Databases"},
	{InstPermDatabaseViewPassword, "Reveal database passwords", "Databases"},
	{InstPermDatabaseRotatePassword, "Rotate database passwords", "Databases"},
	{InstPermDatabaseTest, "Test database connections", "Databases"},
	{InstPermDatabaseExport, "Export database configs", "Databases"},
	{InstPermDatabaseBackup, "Manage database backups", "Databases"},

	{InstPermAutomationCreate, "Create automation", "Automation"},
	{InstPermAutomationRead, "View automation", "Automation"},
	{InstPermAutomationUpdate, "Update automation", "Automation"},
	{InstPermAutomationDelete, "Delete automation", "Automation"},

	{InstPermManageRename, "Rename server", "Manage"},
	{InstPermManageUpdate, "Update config", "Manage"},

	{InstPermActivityRead, "View activity", "Activity"},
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
var defaultInstancePermissions = []string{
	InstPermControlConsole,
	InstPermControlStart,
	InstPermControlStop,
	InstPermControlRestart,
}

// isInstancePermissionKey reports whether key is part of the instance catalog.
func isInstancePermissionKey(key string) bool {
	return instancePermissionKeys[key]
}

// instancePermissionForFileOp maps a file-manager op to the permission it needs.
func instancePermissionForFileOp(op string) string {
	switch op {
	case "list", "stat", "read", "search", "download", "usage", "job", "jobcancel":
		return InstPermFileRead
	case "delete":
		return InstPermFileDelete
	case "archive", "extract":
		return InstPermFileArchive
	case "upload", "mkdir":
		return InstPermFileCreate
	default:
		return InstPermFileUpdate
	}
}

// instancePermissionForActionType maps a custom page action type to the
// permission it needs. Shell/container actions are console-equivalent.
func instancePermissionForActionType(typ string) string {
	switch typ {
	case "read_file", "list_files":
		return InstPermFileRead
	case "write_file":
		return InstPermFileUpdate
	default:
		return InstPermControlConsole
	}
}

// instanceAreaKeys returns every panel-wide key in the Instances area. It is
// used to recognise legacy global instance managers who keep full access.
func instanceAreaKeys() []string {
	for _, g := range permissions.AllGroups() {
		if g.Label == "Instances" {
			return g.AllKeys()
		}
	}
	return nil
}

// requireInstance runs the shared instance-route guard. With no keys it admits
// any caller who can see the instance (owner, All scope, linked subuser, or a
// legacy global instance manager). With keys it additionally requires every
// key to be granted by the resolved access.
func requireInstance(keys ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			con, inst, ok := fetchGuardInstance(w, r)
			if !ok {
				return
			}
			defer con.Close()
			uid, _ := UserIDFromContext(r)
			access, err := resolveInstanceAccess(con, inst, uid)
			if err != nil || !access.Allowed {
				writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
				return
			}
			for _, key := range keys {
				if !access.allows(key) {
					writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireInstanceMember admits any caller who can see the instance.
func RequireInstanceMember() func(http.Handler) http.Handler {
	return requireInstance()
}

// RequireInstancePermission admits callers whose instance access grants every
// supplied key. Unrestricted callers always pass.
func RequireInstancePermission(keys ...string) func(http.Handler) http.Handler {
	return requireInstance(keys...)
}

// RequireInstanceAnyPermission admits callers whose instance access grants at
// least one supplied key. It is used where a legacy umbrella key and a new
// granular key both legitimately authorize the same operation.
func RequireInstanceAnyPermission(keys ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			con, inst, ok := fetchGuardInstance(w, r)
			if !ok {
				return
			}
			defer con.Close()
			uid, _ := UserIDFromContext(r)
			access, err := resolveInstanceAccess(con, inst, uid)
			if err != nil || !access.Allowed {
				writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
				return
			}
			if !access.allowsAny(keys...) {
				writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// requireInstanceAccessFor checks a single key against an already-loaded
// instance row. Handlers that multiplex several ops use it for op-level
// enforcement after the route has admitted the caller as a member.
func requireInstanceAccessFor(w http.ResponseWriter, access instanceAccess, key string) bool {
	if access.allows(key) {
		return true
	}
	writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
	return false
}

// instanceFileOpAllowed re-resolves access for a file-manager request and
// enforces the permission for the specific ?op= being proxied. The files
// route admits any instance member because one handler multiplexes every op.
func instanceFileOpAllowed(w http.ResponseWriter, r *http.Request, id int64, op string) bool {
	con, err := repository.OpenDB()
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "server error"})
		return false
	}
	defer con.Close()
	inst, ierr := repository.NewInstanceRepository(con).Get(id)
	if ierr != nil || inst == nil {
		writeJSONStatus(w, http.StatusNotFound, map[string]any{"error": "instance not found"})
		return false
	}
	uid, _ := UserIDFromContext(r)
	access, aerr := resolveInstanceAccess(con, inst, uid)
	if aerr != nil || !access.Allowed {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return false
	}
	return requireInstanceAccessFor(w, access, instancePermissionForFileOp(op))
}

// InstanceAccessHandler serves GET /api/instances/{id}/access so the SPA can
// render the same page/action gating the backend enforces.
func InstanceAccessHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, ok := fetchGuardInstance(w, r)
	if !ok {
		return
	}
	defer con.Close()
	uid, _ := UserIDFromContext(r)
	access, err := resolveInstanceAccess(con, inst, uid)
	if err != nil || !access.Allowed {
		writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "forbidden"})
		return
	}
	writeJSON(w, map[string]any{
		"unrestricted": access.Unrestricted,
		"permissions":  access.Permissions,
	})
}
