package repository

import (
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func newTestRoleDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	stmts := []string{
		`CREATE TABLE users (id INTEGER PRIMARY KEY, username TEXT NOT NULL)`,
		`CREATE TABLE roles (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			display_name TEXT NOT NULL DEFAULT '',
			color TEXT NOT NULL DEFAULT '',
			description TEXT NOT NULL DEFAULT '',
			icon TEXT NOT NULL DEFAULT '',
			owner_id INTEGER)`,
		`CREATE TABLE permissions (id INTEGER PRIMARY KEY AUTOINCREMENT, key TEXT NOT NULL UNIQUE)`,
		`CREATE TABLE role_permissions (
			role_id INTEGER NOT NULL,
			permission_id INTEGER NOT NULL,
			PRIMARY KEY (role_id, permission_id))`,
		`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL DEFAULT '')`,
		`INSERT INTO users (id, username) VALUES (1, 'owner')`,
		`INSERT INTO permissions (key) VALUES ('INSTANCES_VIEW'), ('NODES_VIEW')`,
		`INSERT INTO roles (id, name, display_name, owner_id) VALUES
			(1, 'alpha', 'Alpha', 1), (2, 'beta', 'Beta', 0)`,
		`INSERT INTO role_permissions (role_id, permission_id)
			SELECT 1, id FROM permissions`,
		`INSERT INTO settings (key, value) VALUES ('role_auth_types:1', '["github"]')`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("setup %q: %v", s, err)
		}
	}
	return db
}

func TestListRolesBatchesPermissionsAndAuth(t *testing.T) {
	repo := NewRoleRepository(newTestRoleDB(t))
	roles, err := repo.ListRoles(0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(roles) != 2 {
		t.Fatalf("got %d roles", len(roles))
	}
	byName := map[string]int{}
	for i := range roles {
		byName[roles[i].Name] = i
	}
	alpha := roles[byName["alpha"]]
	if len(alpha.Permissions) != 2 || alpha.Permissions[0] != "INSTANCES_VIEW" || alpha.Permissions[1] != "NODES_VIEW" {
		t.Fatalf("alpha permissions = %v", alpha.Permissions)
	}
	if len(alpha.AllowedAuthTypes) != 1 || alpha.AllowedAuthTypes[0] != "github" {
		t.Fatalf("alpha allowed auth = %v", alpha.AllowedAuthTypes)
	}
	beta := roles[byName["beta"]]
	if beta.Permissions == nil || len(beta.Permissions) != 0 {
		t.Fatalf("beta permissions should be non-nil empty, got %v", beta.Permissions)
	}
	if beta.AllowedAuthTypes != nil {
		t.Fatalf("beta allowed auth should be nil (unrestricted), got %v", beta.AllowedAuthTypes)
	}
}

func TestCreateRoleIsAtomic(t *testing.T) {
	db := newTestRoleDB(t)
	repo := NewRoleRepository(db)

	id, err := repo.CreateRole("custom", "Custom", "", "", "", []string{"NODES_VIEW"}, 0)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	perms, err := repo.getPermissionKeysByRoleID(id)
	if err != nil || len(perms) != 1 || perms[0] != "NODES_VIEW" {
		t.Fatalf("granted = %v, %v", perms, err)
	}

	// Force the permission write to fail: the role row must not survive.
	if _, err := db.Exec(`DROP TABLE permissions`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateRole("broken", "Broken", "", "", "", []string{"NODES_VIEW"}, 0); err == nil {
		t.Fatal("create against missing permissions table should fail")
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM roles WHERE name = 'broken'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("failed CreateRole left %d role row(s)", n)
	}
}

func TestUpdateRoleIsAtomic(t *testing.T) {
	db := newTestRoleDB(t)
	repo := NewRoleRepository(db)
	if _, err := db.Exec(`DROP TABLE permissions`); err != nil {
		t.Fatal(err)
	}
	err := repo.UpdateRole(2, "beta", "Renamed", "#fff", "", "", []string{"NODES_VIEW"})
	if err == nil {
		t.Fatal("update should fail when permissions write fails")
	}
	var name string
	if err := db.QueryRow(`SELECT display_name FROM roles WHERE id = 2`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "Beta" {
		t.Fatalf("failed UpdateRole persisted display_name %q; transaction did not roll back", name)
	}
}
