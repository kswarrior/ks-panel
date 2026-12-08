package repository

import (
	"database/sql"
	"errors"
	"testing"

	_ "modernc.org/sqlite"
)

func newInstanceNativeTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	stmts := []string{
		`CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, username TEXT NOT NULL, email TEXT NOT NULL)`,
		`CREATE TABLE instances (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, owner_id INTEGER NOT NULL DEFAULT 0)`,
		`CREATE TABLE database_hosts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name VARCHAR(64) NOT NULL,
			engine VARCHAR(32) NOT NULL,
			health VARCHAR(16) NOT NULL DEFAULT 'unknown')`,
		`CREATE TABLE instance_database_provisioning (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			database_id INTEGER NOT NULL UNIQUE,
			host_id INTEGER NOT NULL,
			remote_name VARCHAR(128) NOT NULL,
			remote_username VARCHAR(128) NOT NULL,
			state VARCHAR(24) NOT NULL DEFAULT 'PENDING',
			provisioned INTEGER NOT NULL DEFAULT 0,
			last_error VARCHAR(512) NOT NULL DEFAULT '',
			engine_version VARCHAR(128) NOT NULL DEFAULT '',
			last_rotated_at DATETIME NULL,
			operation_started_at DATETIME NULL,
			retry_count INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE (host_id, remote_name))`,
		`CREATE TABLE instance_users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			instance_id INTEGER NOT NULL,
			user_id INTEGER NOT NULL,
			permissions TEXT NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE (instance_id, user_id))`,
		`CREATE TABLE instance_databases (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			instance_id INTEGER NOT NULL,
			name VARCHAR(64) NOT NULL,
			engine VARCHAR(32) NOT NULL DEFAULT 'mysql',
			host VARCHAR(255) NOT NULL DEFAULT '',
			port INTEGER NOT NULL DEFAULT 3306,
			username VARCHAR(128) NOT NULL DEFAULT '',
			password_blob BLOB NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE (instance_id, name))`,
		`INSERT INTO users (id, username, email) VALUES (1, 'alice', 'alice@example.com'), (2, 'bob', 'bob@example.com')`,
		`INSERT INTO instances (id, name, owner_id) VALUES (10, 'survival', 1)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
	return db
}

func TestInstanceUserRepositoryLifecycle(t *testing.T) {
	db := newInstanceNativeTestDB(t)
	repo := NewInstanceUserRepository(db)

	id, err := repo.Add(10, 2, []string{"terminal.access", "details.start"})
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if id <= 0 {
		t.Fatalf("add returned id %d", id)
	}
	if _, err := repo.Add(10, 2, nil); !errors.Is(err, ErrInstanceUserExists) {
		t.Fatalf("duplicate add err = %v, want ErrInstanceUserExists", err)
	}

	ids, err := repo.ListLinkedInstanceIDs(2)
	if err != nil || len(ids) != 1 || ids[0] != 10 {
		t.Fatalf("linked ids = (%v,%v), want [10]", ids, err)
	}
	if other, err := repo.ListLinkedInstanceIDs(1); err != nil || len(other) != 0 {
		t.Fatalf("owner linked ids = (%v,%v), want empty", other, err)
	}

	rows, err := repo.List(10)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(rows) != 1 || rows[0].Username != "bob" || rows[0].Email != "bob@example.com" {
		t.Fatalf("list = %+v", rows)
	}
	if len(rows[0].Permissions) != 2 || rows[0].Permissions[0] != "terminal.access" {
		t.Fatalf("list permissions = %v", rows[0].Permissions)
	}

	perms, linked, err := repo.Permissions(10, 2)
	if err != nil || !linked || len(perms) != 2 {
		t.Fatalf("permissions = (%v,%v,%v)", perms, linked, err)
	}
	if _, linked, err := repo.Permissions(10, 1); err != nil || linked {
		t.Fatalf("owner must not be linked: linked=%v err=%v", linked, err)
	}

	if err := repo.UpdatePermissions(10, 2, []string{"users.read"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	perms, _, _ = repo.Permissions(10, 2)
	if len(perms) != 1 || perms[0] != "users.read" {
		t.Fatalf("updated permissions = %v", perms)
	}
	if n, err := repo.Count(10); err != nil || n != 1 {
		t.Fatalf("count = (%d,%v)", n, err)
	}

	if err := repo.Remove(10, 2); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if ids, err := repo.ListLinkedInstanceIDs(2); err != nil || len(ids) != 0 {
		t.Fatalf("linked ids after remove = (%v,%v), want empty", ids, err)
	}
	if err := repo.Remove(10, 2); !errors.Is(err, ErrInstanceUserNotFound) {
		t.Fatalf("second remove err = %v, want ErrInstanceUserNotFound", err)
	}
}

func TestInstanceDatabaseRepositoryLifecycle(t *testing.T) {
	db := newInstanceNativeTestDB(t)
	repo := NewInstanceDatabaseRepository(db)

	created, err := repo.Create(10, InstanceDatabaseInput{
		Name: "game_data", Engine: "postgres", Host: "127.0.0.1", Port: 5432,
		Username: "ks10_game_data", Password: "s3cret-pass",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.ID <= 0 || created.Name != "game_data" || created.Port != 5432 {
		t.Fatalf("created = %+v", created)
	}
	if _, err := repo.Create(10, InstanceDatabaseInput{
		Name: "game_data", Engine: "mysql", Port: 3306, Password: "another-pass",
	}); !errors.Is(err, ErrInstanceDatabaseExists) {
		t.Fatalf("duplicate create err = %v, want ErrInstanceDatabaseExists", err)
	}

	rows, err := repo.List(10)
	if err != nil || len(rows) != 1 || rows[0].Username != "ks10_game_data" {
		t.Fatalf("list = (%+v,%v)", rows, err)
	}
	if n, err := repo.Count(10); err != nil || n != 1 {
		t.Fatalf("count = (%d,%v)", n, err)
	}

	got, err := repo.RevealPassword(10, created.ID)
	if err != nil || got != "s3cret-pass" {
		t.Fatalf("reveal = (%q,%v)", got, err)
	}
	if err := repo.RotatePassword(10, created.ID, "rotated-pass"); err != nil {
		t.Fatalf("rotate: %v", err)
	}
	got, err = repo.RevealPassword(10, created.ID)
	if err != nil || got != "rotated-pass" {
		t.Fatalf("reveal after rotate = (%q,%v)", got, err)
	}
	if err := repo.RotatePassword(10, 9999, "x"); !errors.Is(err, ErrInstanceDatabaseNotFound) {
		t.Fatalf("rotate missing err = %v, want ErrInstanceDatabaseNotFound", err)
	}

	if err := repo.Delete(10, created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := repo.Delete(10, created.ID); !errors.Is(err, ErrInstanceDatabaseNotFound) {
		t.Fatalf("second delete err = %v, want ErrInstanceDatabaseNotFound", err)
	}
	if _, err := repo.RevealPassword(10, created.ID); !errors.Is(err, ErrInstanceDatabaseNotFound) {
		t.Fatalf("reveal after delete err = %v, want ErrInstanceDatabaseNotFound", err)
	}
}
