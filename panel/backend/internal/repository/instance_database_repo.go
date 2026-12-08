package repository

import (
	"database/sql"
	"errors"

	ksdb "github.com/example/kspanel/internal/db"
)

// InstanceDatabase is one database allocation record for an instance. The
// password ciphertext stays internal; RevealPassword is the only decrypt path.
//
// Managed fields are joined from instance_database_provisioning (nil for
// externally managed allocations).
type InstanceDatabase struct {
	ID         int64  `json:"id"`
	InstanceID int64  `json:"instance_id"`
	Name       string `json:"name"`
	Engine     string `json:"engine"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	Managed    bool   `json:"managed"`
	HostID     int64  `json:"host_id,omitempty"`
	HostName   string `json:"host_name,omitempty"`
	HostHealth string `json:"host_health,omitempty"`
	State      string `json:"state,omitempty"`
	Provisioned bool  `json:"provisioned"`
	EngineVersion string `json:"engine_version,omitempty"`
	LastError     string `json:"last_error,omitempty"`
	LastRotatedAt string `json:"last_rotated_at,omitempty"`
	RemoteName    string `json:"remote_name,omitempty"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}

// InstanceDatabaseInput is the validated create payload.
type InstanceDatabaseInput struct {
	Name     string
	Engine   string
	Host     string
	Port     int
	Username string
	Password string
}

// ErrInstanceDatabaseExists is returned when the (instance, name) pair is
// already allocated.
var ErrInstanceDatabaseExists = errors.New("instance database already exists")

// ErrInstanceDatabaseNotFound is returned when a row lookup matches nothing.
var ErrInstanceDatabaseNotFound = errors.New("instance database not found")

// InstanceDatabaseRepository owns the instance_databases table (088).
type InstanceDatabaseRepository struct {
	db *sql.DB
}

func NewInstanceDatabaseRepository(db *sql.DB) *InstanceDatabaseRepository {
	return &InstanceDatabaseRepository{db: db}
}

func (r *InstanceDatabaseRepository) engine() string { return detectEngine(r.db) }

func (r *InstanceDatabaseRepository) rebind(q string) string { return ksdb.Rebind(r.engine(), q) }

// insertID executes an INSERT and returns the new primary key on every engine
// (pgx has no LastInsertId, so Postgres appends RETURNING id).
func (r *InstanceDatabaseRepository) insertID(q string, args ...any) (int64, error) {
	if r.engine() == "postgres" {
		var id int64
		if err := r.db.QueryRow(r.rebind(q+" RETURNING id"), args...).Scan(&id); err != nil {
			return 0, err
		}
		return id, nil
	}
	res, err := r.db.Exec(r.rebind(q), args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// lastRotatedExpr formats the nullable rotation timestamp as a portable
// string so every driver scans it into sql.NullString.
func (r *InstanceDatabaseRepository) lastRotatedExpr() string {
	switch r.engine() {
	case "postgres":
		return `COALESCE(to_char(p.last_rotated_at, 'YYYY-MM-DD"T"HH24:MI:SS'), '')`
	case "mysql":
		return `COALESCE(DATE_FORMAT(p.last_rotated_at, '%Y-%m-%dT%H:%i:%s'), '')`
	default:
		return `COALESCE(CAST(p.last_rotated_at AS TEXT), '')`
	}
}

func (r *InstanceDatabaseRepository) selectCols() string {
	return `SELECT d.id, d.instance_id, d.name, d.engine, d.host, d.port, d.username,
		CASE WHEN p.id IS NULL THEN 0 ELSE 1 END,
		COALESCE(p.host_id, 0), COALESCE(h.name, ''), COALESCE(h.health, ''),
		COALESCE(p.state, ''), COALESCE(p.provisioned, 0),
		COALESCE(p.engine_version, ''), COALESCE(p.last_error, ''),
		` + r.lastRotatedExpr() + `, COALESCE(p.remote_name, ''),
		d.created_at, d.updated_at
		FROM instance_databases d
		LEFT JOIN instance_database_provisioning p ON p.database_id = d.id
		LEFT JOIN database_hosts h ON h.id = p.host_id`
}

func scanInstanceDatabase(rows interface{ Scan(...any) error }) (*InstanceDatabase, error) {
	var db InstanceDatabase
	var managed, provisioned int
	var lastRotated sql.NullString
	var created, updated sql.NullString
	if err := rows.Scan(&db.ID, &db.InstanceID, &db.Name, &db.Engine, &db.Host, &db.Port,
		&db.Username, &managed, &db.HostID, &db.HostName, &db.HostHealth, &db.State,
		&provisioned, &db.EngineVersion, &db.LastError, &lastRotated, &db.RemoteName,
		&created, &updated); err != nil {
		return nil, err
	}
	db.Managed = managed != 0
	db.Provisioned = provisioned != 0
	db.LastRotatedAt = lastRotated.String
	db.CreatedAt = created.String
	db.UpdatedAt = updated.String
	return &db, nil
}

// List returns allocation records without password material.
func (r *InstanceDatabaseRepository) List(instanceID int64) ([]InstanceDatabase, error) {
	rows, err := r.db.Query(r.rebind(r.selectCols()+` WHERE d.instance_id = ? ORDER BY d.name ASC`), instanceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InstanceDatabase{}
	for rows.Next() {
		db, err := scanInstanceDatabase(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *db)
	}
	return out, rows.Err()
}

// Get returns one allocation owned by the instance.
func (r *InstanceDatabaseRepository) Get(instanceID, id int64) (*InstanceDatabase, error) {
	row := r.db.QueryRow(r.rebind(r.selectCols()+` WHERE d.instance_id = ? AND d.id = ?`), instanceID, id)
	db, err := scanInstanceDatabase(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInstanceDatabaseNotFound
	}
	return db, err
}

// Create seals the password and inserts the allocation. Returns the stored
// record (without the password).
func (r *InstanceDatabaseRepository) Create(instanceID int64, in InstanceDatabaseInput) (*InstanceDatabase, error) {
	blob, err := sealSecret([]byte(in.Password))
	if err != nil {
		return nil, err
	}
	id, err := r.insertID(
		`INSERT INTO instance_databases (instance_id, name, engine, host, port, username, password_blob)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		instanceID, in.Name, in.Engine, in.Host, in.Port, in.Username, blob,
	)
	if err != nil {
		if isDupKeyErr(err) {
			return nil, ErrInstanceDatabaseExists
		}
		return nil, err
	}
	return r.Get(instanceID, id)
}

// UpdateConnection replaces the stored connection metadata for an externally
// managed allocation.
func (r *InstanceDatabaseRepository) UpdateConnection(instanceID, id int64, host string, port int, username, password string) error {
	blob, err := sealSecret([]byte(password))
	if err != nil {
		return err
	}
	res, err := r.db.Exec(r.rebind(`UPDATE instance_databases SET host = ?, port = ?, username = ?,
		password_blob = ?, updated_at = CURRENT_TIMESTAMP
		WHERE instance_id = ? AND id = ? AND id NOT IN (SELECT database_id FROM instance_database_provisioning)`),
		host, port, username, blob, instanceID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		// Distinguish a missing row from a managed row so the handler can
		// explain why metadata updates are refused.
		if _, gerr := r.Get(instanceID, id); gerr == nil {
			return ErrManagedDatabaseImmutable
		}
		return ErrInstanceDatabaseNotFound
	}
	return nil
}

// ErrManagedDatabaseImmutable is returned when a caller tries to edit the
// connection metadata of a panel-provisioned allocation.
var ErrManagedDatabaseImmutable = errors.New("panel-provisioned database connection details are managed by the panel")

// RevealPassword decrypts and returns the stored password.
func (r *InstanceDatabaseRepository) RevealPassword(instanceID, id int64) (string, error) {
	var blob []byte
	err := r.db.QueryRow(
		r.rebind(`SELECT password_blob FROM instance_databases WHERE instance_id = ? AND id = ?`),
		instanceID, id,
	).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrInstanceDatabaseNotFound
	}
	if err != nil {
		return "", err
	}
	plain, err := openSecret(blob)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// RotatePassword replaces the saved password with a sealed new value.
func (r *InstanceDatabaseRepository) RotatePassword(instanceID, id int64, password string) error {
	blob, err := sealSecret([]byte(password))
	if err != nil {
		return err
	}
	res, err := r.db.Exec(
		r.rebind(`UPDATE instance_databases SET password_blob = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE instance_id = ? AND id = ?`), blob, instanceID, id,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrInstanceDatabaseNotFound
	}
	return nil
}

// Delete removes one allocation (the provisioning sidecar cascades).
func (r *InstanceDatabaseRepository) Delete(instanceID, id int64) error {
	res, err := r.db.Exec(
		r.rebind(`DELETE FROM instance_databases WHERE instance_id = ? AND id = ?`), instanceID, id,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrInstanceDatabaseNotFound
	}
	return nil
}

// Count returns how many database allocations an instance owns.
func (r *InstanceDatabaseRepository) Count(instanceID int64) (int, error) {
	var n int
	err := r.db.QueryRow(r.rebind(`SELECT COUNT(*) FROM instance_databases WHERE instance_id = ?`), instanceID).Scan(&n)
	return n, err
}
