package repository

import (
	"database/sql"
	"errors"
	"time"

	ksdb "github.com/example/kspanel/internal/db"
)

// Provisioning lifecycle states for panel-managed allocations.
const (
	DBStatePending          = "PENDING"
	DBStateProvisioning     = "PROVISIONING"
	DBStateActive           = "ACTIVE"
	DBStateFailed           = "FAILED"
	DBStateRotating         = "ROTATING"
	DBStateDeleting         = "DELETING"
	DBStateDeleteFailed     = "DELETE_FAILED"
	DBStateRecoveryRequired = "RECOVERY_REQUIRED"
)

// InstanceDatabaseProvisioning is the 1:1 sidecar row for a panel-provisioned
// allocation. External allocations have no row here.
type InstanceDatabaseProvisioning struct {
	ID                 int64  `json:"id"`
	DatabaseID         int64  `json:"database_id"`
	HostID             int64  `json:"host_id"`
	RemoteName         string `json:"remote_name"`
	RemoteUsername     string `json:"remote_username"`
	State              string `json:"state"`
	Provisioned        bool   `json:"provisioned"`
	LastError          string `json:"last_error"`
	EngineVersion      string `json:"engine_version"`
	LastRotatedAt      string `json:"last_rotated_at"`
	RetryCount         int    `json:"retry_count"`
	CreatedAt          string `json:"created_at"`
	UpdatedAt          string `json:"updated_at"`
}

// ErrProvisioningNotFound is returned when a managed sidecar row is missing.
var ErrProvisioningNotFound = errors.New("provisioning record not found")

// ErrRemoteNameTaken is returned when the deterministic remote name collides
// with another allocation on the same host.
var ErrRemoteNameTaken = errors.New("remote database name already allocated on this host")

// ErrOperationInProgress is returned when a conflicting lifecycle operation
// is already running for the allocation.
var ErrOperationInProgress = errors.New("another operation is in progress for this database")

// ErrHostUnavailable is returned when a host is disabled/maintenance/at capacity.
var ErrHostUnavailable = errors.New("database host is unavailable")

// InstanceDatabaseProvisioningRepository owns the provisioning sidecar (092).
type InstanceDatabaseProvisioningRepository struct {
	db *sql.DB
}

func NewInstanceDatabaseProvisioningRepository(db *sql.DB) *InstanceDatabaseProvisioningRepository {
	return &InstanceDatabaseProvisioningRepository{db: db}
}

func (r *InstanceDatabaseProvisioningRepository) engine() string {
	return detectEngine(r.db)
}

func (r *InstanceDatabaseProvisioningRepository) rebind(q string) string {
	return ksdb.Rebind(r.engine(), q)
}

// CreateManaged inserts the allocation row and its provisioning sidecar in a
// single local transaction. The host row is locked (MySQL/Postgres) and
// capacity is re-checked so concurrent creates cannot overshoot the limit.
func (r *InstanceDatabaseProvisioningRepository) CreateManaged(
	instanceID int64,
	in InstanceDatabaseInput,
	hostID int64,
	remoteName, remoteUsername string,
) (*InstanceDatabase, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	lock := ""
	if r.engine() == "postgres" || r.engine() == "mysql" {
		lock = " FOR UPDATE"
	}
	var enabled, maintenance, maxDatabases int
	var hostEngine string
	err = tx.QueryRow(r.rebind(`SELECT engine, enabled, maintenance, max_databases FROM database_hosts WHERE id = ?`+lock), hostID).
		Scan(&hostEngine, &enabled, &maintenance, &maxDatabases)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrDatabaseHostNotFound
	}
	if err != nil {
		return nil, err
	}
	if hostEngine != in.Engine || enabled == 0 || maintenance != 0 {
		return nil, ErrHostUnavailable
	}
	var used int
	if err := tx.QueryRow(r.rebind(`SELECT COUNT(*) FROM instance_database_provisioning WHERE host_id = ?`), hostID).Scan(&used); err != nil {
		return nil, err
	}
	if maxDatabases > 0 && used >= maxDatabases {
		return nil, ErrHostAtCapacity
	}

	blob, err := sealSecret([]byte(in.Password))
	if err != nil {
		return nil, err
	}
	var dbID int64
	insertAlloc := `INSERT INTO instance_databases (instance_id, name, engine, host, port, username, password_blob)
		VALUES (?, ?, ?, ?, ?, ?, ?)`
	if r.engine() == "postgres" {
		if err := tx.QueryRow(r.rebind(insertAlloc+` RETURNING id`),
			instanceID, in.Name, in.Engine, in.Host, in.Port, in.Username, blob).Scan(&dbID); err != nil {
			if isDupKeyErr(err) {
				return nil, ErrInstanceDatabaseExists
			}
			return nil, err
		}
	} else {
		res, err := tx.Exec(r.rebind(insertAlloc),
			instanceID, in.Name, in.Engine, in.Host, in.Port, in.Username, blob)
		if err != nil {
			if isDupKeyErr(err) {
				return nil, ErrInstanceDatabaseExists
			}
			return nil, err
		}
		dbID, err = res.LastInsertId()
		if err != nil {
			return nil, err
		}
	}

	insertProv := `INSERT INTO instance_database_provisioning
		(database_id, host_id, remote_name, remote_username, state, provisioned, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'PENDING', 0, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`
	if _, err := tx.Exec(r.rebind(insertProv), dbID, hostID, remoteName, remoteUsername); err != nil {
		if isDupKeyErr(err) {
			return nil, ErrRemoteNameTaken
		}
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return NewInstanceDatabaseRepository(r.db).Get(instanceID, dbID)
}

func scanProvisioning(rows interface{ Scan(...any) error }) (*InstanceDatabaseProvisioning, error) {
	var p InstanceDatabaseProvisioning
	var provisioned int
	var rotated sql.NullString
	var created, updated sql.NullString
	if err := rows.Scan(&p.ID, &p.DatabaseID, &p.HostID, &p.RemoteName, &p.RemoteUsername,
		&p.State, &provisioned, &p.LastError, &p.EngineVersion, &rotated,
		&p.RetryCount, &created, &updated); err != nil {
		return nil, err
	}
	p.Provisioned = provisioned != 0
	p.LastRotatedAt = rotated.String
	p.CreatedAt = created.String
	p.UpdatedAt = updated.String
	return &p, nil
}

const provisioningSelect = `SELECT id, database_id, host_id, remote_name, remote_username,
	state, provisioned, last_error, engine_version, last_rotated_at, retry_count,
	created_at, updated_at FROM instance_database_provisioning`

// Get returns the sidecar row for a database owned by the instance.
func (r *InstanceDatabaseProvisioningRepository) Get(instanceID, databaseID int64) (*InstanceDatabaseProvisioning, error) {
	row := r.db.QueryRow(r.rebind(provisioningSelect+`
		WHERE database_id = ? AND database_id IN
		(SELECT id FROM instance_databases WHERE id = ? AND instance_id = ?)`),
		databaseID, databaseID, instanceID)
	p, err := scanProvisioning(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrProvisioningNotFound
	}
	return p, err
}

// RemoteIdentifiers returns the remote object names for an allocation. It is
// used by the orchestration path that already owns the database row.
func (r *InstanceDatabaseProvisioningRepository) RemoteIdentifiers(databaseID int64) (string, string, error) {
	var name, username string
	err := r.db.QueryRow(r.rebind(`SELECT remote_name, remote_username FROM instance_database_provisioning WHERE database_id = ?`), databaseID).Scan(&name, &username)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrProvisioningNotFound
	}
	return name, username, err
}

// ListByHost lists managed allocations on one host, joined with instance and
// logical allocation names for the admin host view.
func (r *InstanceDatabaseProvisioningRepository) ListByHost(hostID int64) ([]map[string]any, error) {
	rows, err := r.db.Query(r.rebind(`SELECT p.database_id, p.remote_name, p.remote_username,
		p.state, p.provisioned, p.engine_version, p.last_error, p.created_at,
		d.instance_id, d.name, d.engine, i.name
		FROM instance_database_provisioning p
		JOIN instance_databases d ON d.id = p.database_id
		LEFT JOIN instances i ON i.id = d.instance_id
		WHERE p.host_id = ? ORDER BY d.name ASC`), hostID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var dbID, instanceID int64
		var remoteName, state, version, lastError, name, engine string
		var provisioned int
		var created sql.NullString
		var instName sql.NullString
		var remoteUsername sql.NullString
		if err := rows.Scan(&dbID, &remoteName, &remoteUsername, &state, &provisioned,
			&version, &lastError, &created, &instanceID, &name, &engine, &instName); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"database_id": dbID, "instance_id": instanceID, "instance_name": instName.String,
			"name": name, "engine": engine, "remote_name": remoteName,
			"state": state, "provisioned": provisioned != 0,
			"engine_version": version, "last_error": lastError, "created_at": created.String,
		})
	}
	return out, rows.Err()
}

// StartOperation atomically transitions the sidecar state. It returns false
// when the current state is not one of fromStates (another operation owns it).
func (r *InstanceDatabaseProvisioningRepository) StartOperation(databaseID int64, fromStates []string, to string) (bool, error) {
	if len(fromStates) == 0 {
		return false, nil
	}
	args := []any{to, databaseID}
	placeholders := ""
	for i, st := range fromStates {
		if i > 0 {
			placeholders += ", "
		}
		placeholders += "?"
		args = append(args, st)
	}
	res, err := r.db.Exec(r.rebind(`UPDATE instance_database_provisioning
		SET state = ?, last_error = '', operation_started_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
		WHERE database_id = ? AND state IN (`+placeholders+`)`), args...)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// MarkActive records a successful lifecycle operation.
func (r *InstanceDatabaseProvisioningRepository) MarkActive(databaseID int64, version string, rotated bool) error {
	versionExpr := "engine_version"
	args := []any{}
	if version != "" {
		versionExpr = "?"
		args = append(args, version)
	}
	rotatedExpr := ""
	if rotated {
		rotatedExpr = ", last_rotated_at = CURRENT_TIMESTAMP"
	}
	args = append(args, databaseID)
	_, err := r.db.Exec(r.rebind(`UPDATE instance_database_provisioning SET
		state = 'ACTIVE', provisioned = 1, last_error = '', operation_started_at = NULL,
		engine_version = `+versionExpr+rotatedExpr+`, updated_at = CURRENT_TIMESTAMP
		WHERE database_id = ?`), args...)
	return err
}

// MarkFailed records a failed operation. Provisioned stays whatever the last
// successful state was so a failed rotation does not claim the DB vanished.
func (r *InstanceDatabaseProvisioningRepository) MarkFailed(databaseID int64, message string) error {
	_, err := r.db.Exec(r.rebind(`UPDATE instance_database_provisioning SET
		state = 'FAILED', last_error = ?, operation_started_at = NULL, updated_at = CURRENT_TIMESTAMP
		WHERE database_id = ?`), truncateDBError(message), databaseID)
	return err
}

// MarkDeleteFailed records a failed remote drop while keeping the allocation
// (and its remote names) available for a delete retry. It is deliberately
// distinct from FAILED so a provisioning retry cannot recreate a database the
// operator was trying to delete.
func (r *InstanceDatabaseProvisioningRepository) MarkDeleteFailed(databaseID int64, message string) error {
	_, err := r.db.Exec(r.rebind(`UPDATE instance_database_provisioning SET
		state = 'DELETE_FAILED', last_error = ?, operation_started_at = NULL,
		updated_at = CURRENT_TIMESTAMP WHERE database_id = ?`), truncateDBError(message), databaseID)
	return err
}

// MarkRecoveryRequired flags a credential state that the panel could not make
// consistent (e.g. remote password changed but local vault write failed and
// the rollback failed too). Operators see the error and must re-rotate.
func (r *InstanceDatabaseProvisioningRepository) MarkRecoveryRequired(databaseID int64, message string) error {
	_, err := r.db.Exec(r.rebind(`UPDATE instance_database_provisioning SET
		state = 'RECOVERY_REQUIRED', last_error = ?, operation_started_at = NULL,
		updated_at = CURRENT_TIMESTAMP WHERE database_id = ?`), truncateDBError(message), databaseID)
	return err
}

// RestoreActive is used when an operation fails without changing the remote
// state; the allocation returns to ACTIVE with the failure message recorded.
func (r *InstanceDatabaseProvisioningRepository) RestoreActive(databaseID int64, message string) error {
	_, err := r.db.Exec(r.rebind(`UPDATE instance_database_provisioning SET
		state = 'ACTIVE', last_error = ?, operation_started_at = NULL, updated_at = CURRENT_TIMESTAMP
		WHERE database_id = ?`), truncateDBError(message), databaseID)
	return err
}

// RecoverStaleOperations unblocks an allocation whose operation was
// interrupted (panel restart, crash, lost worker). Provisioning returns to
// FAILED so it can be retried; rotations/deletions become RECOVERY_REQUIRED
// because the remote side may already have changed.
func (r *InstanceDatabaseProvisioningRepository) RecoverStaleOperations(databaseID int64, olderThan time.Duration) (int64, error) {
	threshold := time.Now().Add(-olderThan).Format("2006-01-02 15:04:05")
	res, err := r.db.Exec(r.rebind(`UPDATE instance_database_provisioning SET
		state = CASE WHEN state = 'PROVISIONING' THEN 'FAILED'
		             WHEN state = 'DELETING' THEN 'DELETE_FAILED'
		             ELSE 'RECOVERY_REQUIRED' END,
		last_error = 'operation was interrupted; review and retry',
		operation_started_at = NULL, updated_at = CURRENT_TIMESTAMP
		WHERE database_id = ? AND state IN ('PROVISIONING', 'ROTATING', 'DELETING')
		AND (operation_started_at IS NULL OR operation_started_at < ?)`), databaseID, threshold)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// IncrementRetry counts provisioning attempts.
func (r *InstanceDatabaseProvisioningRepository) IncrementRetry(databaseID int64) error {
	_, err := r.db.Exec(r.rebind(`UPDATE instance_database_provisioning SET
		retry_count = retry_count + 1, updated_at = CURRENT_TIMESTAMP WHERE database_id = ?`), databaseID)
	return err
}

func truncateDBError(msg string) string {
	if len(msg) > 500 {
		return msg[:500]
	}
	return msg
}
