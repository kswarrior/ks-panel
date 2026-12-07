package repository

import (
	"database/sql"
	"errors"

	ksdb "github.com/example/kspanel/internal/db"
)

// InstanceDatabase is one database allocation record for an instance. The
// password ciphertext stays internal; RevealPassword is the only decrypt path.
type InstanceDatabase struct {
	ID         int64  `json:"id"`
	InstanceID int64  `json:"instance_id"`
	Name       string `json:"name"`
	Engine     string `json:"engine"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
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

// List returns allocation records without password material.
func (r *InstanceDatabaseRepository) List(instanceID int64) ([]InstanceDatabase, error) {
	var n int
	if err := r.db.QueryRow(r.rebind(`SELECT COUNT(*) FROM instance_databases WHERE instance_id = ?`), instanceID).Scan(&n); err != nil {
		return nil, err
	}
	out := make([]InstanceDatabase, 0, n)
	if n == 0 {
		return out, nil
	}
	rows, err := r.db.Query(
		r.rebind(`SELECT id, instance_id, name, engine, host, port, username, created_at, updated_at
		 FROM instance_databases WHERE instance_id = ? ORDER BY name ASC`), instanceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var db InstanceDatabase
		var created, updated sql.NullString
		if err := rows.Scan(&db.ID, &db.InstanceID, &db.Name, &db.Engine, &db.Host, &db.Port, &db.Username, &created, &updated); err != nil {
			return nil, err
		}
		db.CreatedAt = created.String
		db.UpdatedAt = updated.String
		out = append(out, db)
	}
	return out, rows.Err()
}

// Get returns one allocation owned by the instance.
func (r *InstanceDatabaseRepository) Get(instanceID, id int64) (*InstanceDatabase, error) {
	var db InstanceDatabase
	var created, updated sql.NullString
	err := r.db.QueryRow(
		r.rebind(`SELECT id, instance_id, name, engine, host, port, username, created_at, updated_at
		 FROM instance_databases WHERE instance_id = ? AND id = ?`), instanceID, id,
	).Scan(&db.ID, &db.InstanceID, &db.Name, &db.Engine, &db.Host, &db.Port, &db.Username, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInstanceDatabaseNotFound
	}
	if err != nil {
		return nil, err
	}
	db.CreatedAt = created.String
	db.UpdatedAt = updated.String
	return &db, nil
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

// Delete removes one allocation.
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
