package handlers

import (
	"database/sql"
	"testing"

	"github.com/example/kspanel/internal/permissions"
	_ "modernc.org/sqlite"
)

// guardTestDB builds the minimal schema the permission/role repositories
// touch: permissions, roles, role_permissions and users (for the owner
// sub-select in GetRoleByID).
func guardTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	stmts := []string{
		`CREATE TABLE permissions (id INTEGER PRIMARY KEY AUTOINCREMENT, key TEXT UNIQUE NOT NULL, description TEXT)`,
		`CREATE TABLE roles (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT UNIQUE NOT NULL, display_name TEXT, color TEXT, description TEXT, icon TEXT, owner_id INTEGER)`,
		`CREATE TABLE role_permissions (role_id INTEGER NOT NULL, permission_id INTEGER NOT NULL)`,
		`CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, username TEXT, email TEXT, password_hash TEXT, role_id INTEGER)`,
		`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("schema: %v", err)
		}
	}
	return db
}

func seedGuardData(t *testing.T, db *sql.DB) {
	t.Helper()
	perms := []string{
		permissions.AccessAdminPanelKey,
		permissions.ManageUsersKey,
		permissions.UsersViewKey,
		permissions.UsersCreateKey,
		permissions.UsersEditKey,
		permissions.UsersDeleteKey,
		permissions.UsersOwnKey,
		permissions.UsersAllKey,
	}
	for _, k := range perms {
		if _, err := db.Exec(`INSERT INTO permissions (key, description) VALUES (?, '')`, k); err != nil {
			t.Fatalf("seed permission %s: %v", k, err)
		}
	}
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	// role 1: delegated user editor (no admin access).
	mustExec(`INSERT INTO roles (id, name, display_name) VALUES (1, 'editor', 'Editor')`)
	mustExec(`INSERT INTO roles (id, name, display_name) VALUES (2, 'admin', 'Admin')`)
	mustExec(`INSERT INTO role_permissions (role_id, permission_id) SELECT 1, id FROM permissions WHERE key IN (?, ?, ?)`,
		permissions.UsersViewKey, permissions.UsersEditKey, permissions.UsersOwnKey)
	mustExec(`INSERT INTO role_permissions (role_id, permission_id) SELECT 2, id FROM permissions WHERE key IN (?, ?)`,
		permissions.AccessAdminPanelKey, permissions.ManageUsersKey)
	mustExec(`INSERT INTO users (id, username, email, password_hash, role_id) VALUES (10, 'editor', 'e@example.com', 'x', 1)`)
	mustExec(`INSERT INTO users (id, username, email, password_hash, role_id) VALUES (11, 'admin', 'a@example.com', 'x', 2)`)
}

func TestExpandEffectivePermissions(t *testing.T) {
	set := expandEffectivePermissions([]string{permissions.ManageUsersKey})
	for _, want := range []string{
		permissions.ManageUsersKey,
		permissions.UsersViewKey,
		permissions.UsersCreateKey,
		permissions.UsersEditKey,
		permissions.UsersDeleteKey,
		permissions.UsersOwnKey,
		permissions.UsersAllKey,
	} {
		if !set[want] {
			t.Fatalf("MANAGE_USERS must imply %s", want)
		}
	}
	if set[permissions.AccessAdminPanelKey] {
		t.Fatal("MANAGE_USERS must not imply ACCESS_ADMIN_PANEL")
	}

	set = expandEffectivePermissions([]string{permissions.InstancesControlKey})
	for _, want := range []string{
		permissions.InstancesControlKey,
		permissions.InstancesStartKey,
		permissions.InstancesStopKey,
		permissions.InstancesRestartKey,
		permissions.InstancesKillKey,
		permissions.InstancesReinstallKey,
		permissions.InstancesSuspendKey,
	} {
		if !set[want] {
			t.Fatalf("INSTANCES_CONTROL must imply %s", want)
		}
	}
}

func TestGuardRejectsPrivilegeAmplification(t *testing.T) {
	db := guardTestDB(t)
	seedGuardData(t, db)

	// Held directly or through the umbrella → allowed.
	if err := ensureCanGrantPermissions(db, 10, []string{permissions.UsersViewKey}); err != nil {
		t.Fatalf("held permission rejected: %v", err)
	}
	// Not held → rejected.
	if err := ensureCanGrantPermissions(db, 10, []string{permissions.AccessAdminPanelKey}); err == nil {
		t.Fatal("editor must not be able to grant ACCESS_ADMIN_PANEL")
	}
	// Umbrella holder may grant any key the umbrella implies.
	if err := ensureCanGrantPermissions(db, 11, []string{permissions.UsersCreateKey}); err != nil {
		t.Fatalf("admin umbrella should imply USERS_CREATE: %v", err)
	}
	// Unknown keys are dropped by the role repo, so they are ignored.
	if err := ensureCanGrantPermissions(db, 10, []string{"NOT_A_REAL_PERMISSION"}); err != nil {
		t.Fatalf("unknown key should be ignored: %v", err)
	}
}

func TestGuardRejectsAssigningStrongerRole(t *testing.T) {
	db := guardTestDB(t)
	seedGuardData(t, db)

	if err := ensureCanAssignRole(db, 10, 1); err != nil {
		t.Fatalf("editor should be allowed to assign their own role: %v", err)
	}
	if err := ensureCanAssignRole(db, 10, 2); err == nil {
		t.Fatal("editor must not be able to assign the admin role")
	}
	if err := ensureCanAssignRole(db, 11, 2); err != nil {
		t.Fatalf("admin should be allowed to assign the admin role: %v", err)
	}
	if err := ensureCanAssignRole(db, 10, 999); err == nil {
		t.Fatal("missing role must be rejected")
	}
}

func TestGuardRejectsManagingStrongerUser(t *testing.T) {
	db := guardTestDB(t)
	seedGuardData(t, db)

	// Target's CURRENT role governs: editor may manage peers/lower but not
	// an admin account (password reset, suspend, delete, unsuspend).
	if err := ensureCanManageUser(db, 10, 10); err != nil {
		t.Fatalf("editor should be allowed to manage themselves: %v", err)
	}
	if err := ensureCanManageUser(db, 10, 11); err == nil {
		t.Fatal("editor must not be able to manage an admin account")
	}
	if err := ensureCanManageUser(db, 11, 10); err != nil {
		t.Fatalf("admin should be allowed to manage an editor: %v", err)
	}
	if err := ensureCanManageUser(db, 10, 999); err == nil {
		t.Fatal("missing target must be rejected")
	}
}
