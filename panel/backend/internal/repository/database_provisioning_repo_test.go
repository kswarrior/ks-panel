package repository

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	kdb "github.com/example/kspanel/internal/db"
	_ "modernc.org/sqlite"
)

func newDatabaseProvisioningTestDB(t *testing.T) *sql.DB {
	t.Helper()
	p := filepath.Join(t.TempDir(), "databases.db")
	t.Setenv("KSPANEL_DB", p)
	t.Setenv("KSPANEL_DB_DSN", p)
	dialect, err := kdb.NewDialect("sqlite")
	if err != nil {
		t.Fatalf("dialect: %v", err)
	}
	con, err := dialect.Open(p)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { con.Close() })
	if err := kdb.RunMigrations(dialect, con); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	if _, err := con.Exec(`INSERT INTO nodes (id, name, address, token_hash, token_prefix) VALUES
		(1, 'edge-local', '127.0.0.1:8443', 'hash', 'prefix')`); err != nil {
		t.Fatalf("seed node: %v", err)
	}
	if _, err := con.Exec(`INSERT INTO instances (id, node_id, name, kind, status, config) VALUES
		(10, 1, 'survival', 'docker', 'running', '{}'),
		(11, 1, 'creative', 'docker', 'running', '{}')`); err != nil {
		t.Fatalf("seed instances: %v", err)
	}
	return con
}

func hostInput(name, engine string) DatabaseHostInput {
	return DatabaseHostInput{
		Name: name, Engine: engine, Host: "db.example.com", Port: 5432,
		AdminUsername: "postgres", AdminPassword: "admin-secret-pass",
		Enabled: true, MaxDatabases: 2,
	}
}

func TestDatabaseHostRepositoryLifecycle(t *testing.T) {
	con := newDatabaseProvisioningTestDB(t)
	repo := NewDatabaseHostRepository(con)

	host, err := repo.Create(hostInput("primary", "postgres"))
	if err != nil {
		t.Fatalf("create host: %v", err)
	}
	if host.ID <= 0 || host.Name != "primary" || !host.HasPassword {
		t.Fatalf("created host = %+v", host)
	}
	if _, err := repo.Create(hostInput("primary", "mysql")); !errors.Is(err, ErrDatabaseHostNameExists) {
		t.Fatalf("duplicate host err = %v", err)
	}
	secret, err := repo.RevealAdminPassword(host.ID)
	if err != nil || secret != "admin-secret-pass" {
		t.Fatalf("reveal admin = (%q,%v)", secret, err)
	}
	var raw []byte
	if err := con.QueryRow(`SELECT admin_password_blob FROM database_hosts WHERE id = ?`, host.ID).Scan(&raw); err != nil {
		t.Fatalf("read blob: %v", err)
	}
	if string(raw) == "admin-secret-pass" {
		t.Fatal("admin password stored in cleartext")
	}
	updated := hostInput("primary", "postgres")
	updated.AdminPassword = ""
	updated.Name = "primary-2"
	got, err := repo.Update(host.ID, updated)
	if err != nil {
		t.Fatalf("update host: %v", err)
	}
	if got.Name != "primary-2" {
		t.Fatalf("updated name = %q", got.Name)
	}
	if secret, err := repo.RevealAdminPassword(host.ID); err != nil || secret != "admin-secret-pass" {
		t.Fatalf("empty update password should be preserved, got (%q,%v)", secret, err)
	}
	if err := repo.SetHealth(host.ID, "healthy", "PostgreSQL 16", ""); err != nil {
		t.Fatalf("set health: %v", err)
	}
	got, _ = repo.Get(host.ID)
	if got.Health != "healthy" || got.Version != "PostgreSQL 16" {
		t.Fatalf("health not persisted: %+v", got)
	}
	if err := repo.Delete(host.ID); err != nil {
		t.Fatalf("delete host: %v", err)
	}
	if _, err := repo.Get(host.ID); !errors.Is(err, ErrDatabaseHostNotFound) {
		t.Fatalf("get deleted host err = %v", err)
	}
}

func TestManagedProvisioningLifecycleAndCapacity(t *testing.T) {
	con := newDatabaseProvisioningTestDB(t)
	hostRepo := NewDatabaseHostRepository(con)
	provRepo := NewInstanceDatabaseProvisioningRepository(con)
	host, err := hostRepo.Create(hostInput("primary", "postgres"))
	if err != nil {
		t.Fatalf("create host: %v", err)
	}
	input := InstanceDatabaseInput{Name: "game_data", Engine: "postgres", Host: host.Host, Port: host.Port, Username: "ks10_game_data", Password: "db-secret-pass"}
	alloc, err := provRepo.CreateManaged(10, input, host.ID, "ks10_game_data", "ks10_game_data")
	if err != nil {
		t.Fatalf("create managed: %v", err)
	}
	if !alloc.Managed || alloc.State != DBStatePending || alloc.HostID != host.ID {
		t.Fatalf("managed allocation = %+v", alloc)
	}
	if n, _ := hostRepo.CountAllocations(host.ID); n != 1 {
		t.Fatalf("allocations = %d", n)
	}
	if _, err := provRepo.CreateManaged(11, input, host.ID, "ks10_game_data", "ks10_game_data"); !errors.Is(err, ErrRemoteNameTaken) {
		t.Fatalf("duplicate remote name err = %v", err)
	}
	second, err := provRepo.CreateManaged(11, InstanceDatabaseInput{Name: "other", Engine: "postgres", Host: host.Host, Port: host.Port, Password: "db-secret-pass"}, host.ID, "ks11_other", "ks11_other")
	if err != nil {
		t.Fatalf("second allocation: %v", err)
	}
	if _, err := provRepo.CreateManaged(11, InstanceDatabaseInput{Name: "third", Engine: "postgres", Host: host.Host, Port: host.Port, Password: "db-secret-pass"}, host.ID, "ks11_third", "ks11_third"); !errors.Is(err, ErrHostAtCapacity) {
		t.Fatalf("capacity err = %v", err)
	}
	if err := hostRepo.Delete(host.ID); err == nil {
		t.Fatal("deleted host with allocations")
	}

	owned, err := provRepo.StartOperation(alloc.ID, []string{DBStatePending}, DBStateProvisioning)
	if err != nil || !owned {
		t.Fatalf("start provisioning = (%v,%v)", owned, err)
	}
	if owned, _ := provRepo.StartOperation(alloc.ID, []string{DBStatePending, DBStateFailed}, DBStateProvisioning); owned {
		t.Fatal("second concurrent provisioning operation was admitted")
	}
	if err := provRepo.MarkActive(alloc.ID, "PostgreSQL 16", false); err != nil {
		t.Fatalf("mark active: %v", err)
	}
	alloc, _ = NewInstanceDatabaseRepository(con).Get(10, alloc.ID)
	if alloc.State != DBStateActive || !alloc.Provisioned || alloc.EngineVersion != "PostgreSQL 16" {
		t.Fatalf("active allocation = %+v", alloc)
	}
	if owned, _ := provRepo.StartOperation(alloc.ID, []string{DBStateActive}, DBStateRotating); !owned {
		t.Fatal("rotation transition rejected")
	}
	if err := provRepo.MarkActive(alloc.ID, "", true); err != nil {
		t.Fatalf("mark rotated: %v", err)
	}
	alloc, _ = NewInstanceDatabaseRepository(con).Get(10, alloc.ID)
	if alloc.LastRotatedAt == "" {
		t.Fatal("last_rotated_at not recorded")
	}
	if err := provRepo.MarkRecoveryRequired(alloc.ID, "manual recovery"); err != nil {
		t.Fatalf("mark recovery: %v", err)
	}
	alloc, _ = NewInstanceDatabaseRepository(con).Get(10, alloc.ID)
	if alloc.State != DBStateRecoveryRequired || alloc.LastError == "" {
		t.Fatalf("recovery state = %+v", alloc)
	}
	if err := provRepo.MarkFailed(alloc.ID, "failed again"); err != nil {
		t.Fatalf("mark failed: %v", err)
	}
	alloc, _ = NewInstanceDatabaseRepository(con).Get(10, alloc.ID)
	if alloc.State != DBStateFailed {
		t.Fatalf("failed state = %+v", alloc)
	}
	if err := NewInstanceDatabaseRepository(con).Delete(10, alloc.ID); err != nil {
		t.Fatalf("delete allocation: %v", err)
	}
	if _, _, err := provRepo.RemoteIdentifiers(alloc.ID); !errors.Is(err, ErrProvisioningNotFound) {
		t.Fatalf("sidecar not cascaded: %v", err)
	}
	if err := NewInstanceDatabaseRepository(con).Delete(11, second.ID); err != nil {
		t.Fatalf("delete second allocation: %v", err)
	}
	if n, _ := hostRepo.CountAllocations(host.ID); n != 0 {
		t.Fatalf("remaining allocations = %d", n)
	}
	if err := hostRepo.Delete(host.ID); err != nil {
		t.Fatalf("delete empty host: %v", err)
	}
}

func TestExternalDatabaseImmutableAfterManaged(t *testing.T) {
	con := newDatabaseProvisioningTestDB(t)
	hostRepo := NewDatabaseHostRepository(con)
	provRepo := NewInstanceDatabaseProvisioningRepository(con)
	host, _ := hostRepo.Create(hostInput("primary", "postgres"))
	alloc, err := provRepo.CreateManaged(10, InstanceDatabaseInput{Name: "game_data", Engine: "postgres", Host: host.Host, Port: host.Port, Password: "db-secret-pass"}, host.ID, "ks10_game_data", "ks10_game_data")
	if err != nil {
		t.Fatalf("create managed: %v", err)
	}
	err = NewInstanceDatabaseRepository(con).UpdateConnection(10, alloc.ID, "evil.example.com", 5432, "attacker", "new-password")
	if !errors.Is(err, ErrManagedDatabaseImmutable) {
		t.Fatalf("managed connection update err = %v", err)
	}
}

func TestDatabaseBackupMetadataLifecycle(t *testing.T) {
	con := newDatabaseProvisioningTestDB(t)
	alloc, err := NewInstanceDatabaseRepository(con).Create(10, InstanceDatabaseInput{
		Name: "game_data", Engine: "postgres", Host: "db.example.com", Port: 5432,
		Username: "ks10_game_data", Password: "db-secret-pass",
	})
	if err != nil {
		t.Fatalf("create allocation: %v", err)
	}
	repo := NewInstanceDatabaseBackupRepository(con)
	row, err := repo.Create(alloc.ID, "postgres", 7)
	if err != nil {
		t.Fatalf("create backup: %v", err)
	}
	if row.Status != DBBackupPending || row.CreatedBy != 7 {
		t.Fatalf("backup = %+v", row)
	}
	if n, err := repo.CountRunning(alloc.ID); err != nil || n != 1 {
		t.Fatalf("running count = (%d,%v)", n, err)
	}
	if err := repo.MarkStatus(row.ID, DBBackupRunning, "", 0, ""); err != nil {
		t.Fatalf("mark running: %v", err)
	}
	if err := repo.MarkStatus(row.ID, DBBackupCompleted, "backup_1.sql", 1024, ""); err != nil {
		t.Fatalf("mark completed: %v", err)
	}
	if err := repo.MarkRestore(row.ID, "RUNNING", ""); err != nil {
		t.Fatalf("mark restore: %v", err)
	}
	if err := repo.MarkRestore(row.ID, "COMPLETED", ""); err != nil {
		t.Fatalf("complete restore: %v", err)
	}
	rows, err := repo.List(alloc.ID)
	if err != nil || len(rows) != 1 || rows[0].Filename != "backup_1.sql" || rows[0].SizeBytes != 1024 || rows[0].RestoreStatus != "COMPLETED" {
		t.Fatalf("list = (%+v,%v)", rows, err)
	}
	if _, err := repo.Get(alloc.ID, 99999); !errors.Is(err, ErrDatabaseBackupNotFound) {
		t.Fatalf("missing backup err = %v", err)
	}
	if _, err := repo.Get(11, row.ID); !errors.Is(err, ErrDatabaseBackupNotFound) {
		t.Fatalf("cross-instance backup lookup err = %v", err)
	}
	if _, err := con.Exec(`UPDATE instance_database_backups SET status = 'RUNNING', updated_at = '2000-01-01 00:00:00' WHERE id = ?`, row.ID); err != nil {
		t.Fatalf("age backup: %v", err)
	}
	if err := repo.FailStale(alloc.ID, 2); err != nil {
		t.Fatalf("fail stale: %v", err)
	}
	row, _ = repo.Get(alloc.ID, row.ID)
	if row.Status != DBBackupFailed {
		t.Fatalf("stale backup status = %q", row.Status)
	}
	name, err := repo.Delete(alloc.ID, row.ID)
	if err != nil || name != "backup_1.sql" {
		t.Fatalf("delete backup = (%q,%v)", name, err)
	}
}
