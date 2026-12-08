package repository

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	ksdb "github.com/example/kspanel/internal/db"
)

// DatabaseHost is one administrator-configured database server. The admin
// password ciphertext never leaves the repository; HasPassword only reports
// whether one is stored.
type DatabaseHost struct {
	ID               int64  `json:"id"`
	Name             string `json:"name"`
	Engine           string `json:"engine"`
	Host             string `json:"host"`
	Port             int    `json:"port"`
	PublicHost       string `json:"public_host"`
	PublicPort       int    `json:"public_port"`
	AdminUsername    string `json:"admin_username"`
	HasPassword      bool   `json:"has_password"`
	TLS              bool   `json:"tls"`
	Options          string `json:"options"`
	Enabled          bool   `json:"enabled"`
	Maintenance      bool   `json:"maintenance"`
	Priority         int    `json:"priority"`
	MaxDatabases     int    `json:"max_databases"`
	AllowedPrefixes  string `json:"allowed_prefixes"`
	AllowedInstances string `json:"allowed_instances"`
	Version          string `json:"version"`
	Health           string `json:"health"`
	LastHealthAt     string `json:"last_health_at"`
	LastError        string `json:"last_error"`
	Allocations      int    `json:"allocations"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

// DatabaseHostInput is the validated admin create/update payload.
type DatabaseHostInput struct {
	Name             string
	Engine           string
	Host             string
	Port             int
	PublicHost       string
	PublicPort       int
	AdminUsername    string
	AdminPassword    string
	TLS              bool
	Options          string
	Enabled          bool
	Maintenance      bool
	Priority         int
	MaxDatabases     int
	AllowedPrefixes  string
	AllowedInstances string
}

// ErrDatabaseHostNotFound is returned when a host row does not exist.
var ErrDatabaseHostNotFound = errors.New("database host not found")

// ErrDatabaseHostNameExists is returned for a duplicate host name.
var ErrDatabaseHostNameExists = errors.New("database host name already exists")

// ErrHostAtCapacity is returned when a host's allocation limit is reached.
var ErrHostAtCapacity = errors.New("database host is at capacity")

// DatabaseHostRepository owns the database_hosts table (092).
type DatabaseHostRepository struct {
	db *sql.DB
}

func NewDatabaseHostRepository(db *sql.DB) *DatabaseHostRepository {
	return &DatabaseHostRepository{db: db}
}

func (r *DatabaseHostRepository) engine() string       { return detectEngine(r.db) }
func (r *DatabaseHostRepository) rebind(q string) string { return ksdb.Rebind(r.engine(), q) }

func (r *DatabaseHostRepository) insertID(q string, args ...any) (int64, error) {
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

const databaseHostSelect = `SELECT h.id, h.name, h.engine, h.host, h.port,
	h.public_host, h.public_port, h.admin_username, h.admin_password_blob, h.tls,
	h.options, h.enabled, h.maintenance, h.priority, h.max_databases,
	h.allowed_prefixes, h.allowed_instances, h.version, h.health,
	h.last_health_at, h.last_error,
	(SELECT COUNT(*) FROM instance_database_provisioning p WHERE p.host_id = h.id),
	h.created_at, h.updated_at
	FROM database_hosts h`

func scanDatabaseHost(rows interface {
	Scan(...any) error
}) (*DatabaseHost, error) {
	var h DatabaseHost
	var blob []byte
	var tls, enabled, maintenance int
	var lastHealth, created, updated sql.NullString
	if err := rows.Scan(&h.ID, &h.Name, &h.Engine, &h.Host, &h.Port,
		&h.PublicHost, &h.PublicPort, &h.AdminUsername, &blob, &tls,
		&h.Options, &enabled, &maintenance, &h.Priority, &h.MaxDatabases,
		&h.AllowedPrefixes, &h.AllowedInstances, &h.Version, &h.Health,
		&lastHealth, &h.LastError, &h.Allocations, &created, &updated); err != nil {
		return nil, err
	}
	h.HasPassword = len(blob) > 0
	h.TLS = tls != 0
	h.Enabled = enabled != 0
	h.Maintenance = maintenance != 0
	h.LastHealthAt = lastHealth.String
	h.CreatedAt = created.String
	h.UpdatedAt = updated.String
	return &h, nil
}

// List returns every host with its current allocation count.
func (r *DatabaseHostRepository) List() ([]DatabaseHost, error) {
	rows, err := r.db.Query(r.rebind(databaseHostSelect + ` ORDER BY h.priority DESC, h.name ASC`))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DatabaseHost{}
	for rows.Next() {
		h, err := scanDatabaseHost(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *h)
	}
	return out, rows.Err()
}

// Candidates returns enabled, non-maintenance hosts for the engine ordered by
// priority. Capacity and instance allow-lists are enforced by Claim/validation.
func (r *DatabaseHostRepository) Candidates(engine string) ([]DatabaseHost, error) {
	rows, err := r.db.Query(r.rebind(databaseHostSelect+
		` WHERE h.engine = ? AND h.enabled = 1 AND h.maintenance = 0
		 ORDER BY CASE WHEN h.health = 'healthy' THEN 0 ELSE 1 END,
		          h.priority DESC, h.id ASC`), engine)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DatabaseHost{}
	for rows.Next() {
		h, err := scanDatabaseHost(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *h)
	}
	return out, rows.Err()
}

// Get returns one host with its allocation count.
func (r *DatabaseHostRepository) Get(id int64) (*DatabaseHost, error) {
	row := r.db.QueryRow(r.rebind(databaseHostSelect+` WHERE h.id = ?`), id)
	h, err := scanDatabaseHost(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrDatabaseHostNotFound
	}
	return h, err
}

// Create stores a host. AdminPassword must be non-empty.
func (r *DatabaseHostRepository) Create(in DatabaseHostInput) (*DatabaseHost, error) {
	blob, err := sealSecret([]byte(in.AdminPassword))
	if err != nil {
		return nil, err
	}
	id, err := r.insertID(`INSERT INTO database_hosts
		(name, engine, host, port, public_host, public_port, admin_username,
		 admin_password_blob, tls, options, enabled, maintenance, priority,
		 max_databases, allowed_prefixes, allowed_instances, health, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'unknown', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		in.Name, in.Engine, in.Host, in.Port, in.PublicHost, in.PublicPort,
		in.AdminUsername, blob, boolInt(in.TLS), in.Options, boolInt(in.Enabled),
		boolInt(in.Maintenance), in.Priority, in.MaxDatabases,
		in.AllowedPrefixes, in.AllowedInstances,
	)
	if err != nil {
		if isDupKeyErr(err) {
			return nil, ErrDatabaseHostNameExists
		}
		return nil, err
	}
	return r.Get(id)
}

// Update replaces a host configuration. When AdminPassword is empty the
// existing sealed password is kept.
func (r *DatabaseHostRepository) Update(id int64, in DatabaseHostInput) (*DatabaseHost, error) {
	var err error
	if in.AdminPassword != "" {
		var blob []byte
		blob, err = sealSecret([]byte(in.AdminPassword))
		if err != nil {
			return nil, err
		}
		_, err = r.db.Exec(r.rebind(`UPDATE database_hosts SET
			name = ?, engine = ?, host = ?, port = ?, public_host = ?, public_port = ?,
			admin_username = ?, admin_password_blob = ?, tls = ?, options = ?, enabled = ?,
			maintenance = ?, priority = ?, max_databases = ?, allowed_prefixes = ?,
			allowed_instances = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`),
			in.Name, in.Engine, in.Host, in.Port, in.PublicHost, in.PublicPort,
			in.AdminUsername, blob, boolInt(in.TLS), in.Options, boolInt(in.Enabled),
			boolInt(in.Maintenance), in.Priority, in.MaxDatabases,
			in.AllowedPrefixes, in.AllowedInstances, id)
	} else {
		_, err = r.db.Exec(r.rebind(`UPDATE database_hosts SET
			name = ?, engine = ?, host = ?, port = ?, public_host = ?, public_port = ?,
			admin_username = ?, tls = ?, options = ?, enabled = ?, maintenance = ?,
			priority = ?, max_databases = ?, allowed_prefixes = ?, allowed_instances = ?,
			updated_at = CURRENT_TIMESTAMP WHERE id = ?`),
			in.Name, in.Engine, in.Host, in.Port, in.PublicHost, in.PublicPort,
			in.AdminUsername, boolInt(in.TLS), in.Options, boolInt(in.Enabled),
			boolInt(in.Maintenance), in.Priority, in.MaxDatabases,
			in.AllowedPrefixes, in.AllowedInstances, id)
	}
	if err != nil {
		if isDupKeyErr(err) {
			return nil, ErrDatabaseHostNameExists
		}
		return nil, err
	}
	return r.Get(id)
}

// Delete removes a host only when no managed allocation references it. The FK
// is the final guard; callers get a meaningful error first.
func (r *DatabaseHostRepository) Delete(id int64) error {
	n, err := r.CountAllocations(id)
	if err != nil {
		return err
	}
	if n > 0 {
		return errors.New("database host still has managed allocations")
	}
	res, err := r.db.Exec(r.rebind(`DELETE FROM database_hosts WHERE id = ?`), id)
	if err != nil {
		return err
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return ErrDatabaseHostNotFound
	}
	return nil
}

// CountAllocations counts managed (panel-provisioned) records on a host.
func (r *DatabaseHostRepository) CountAllocations(id int64) (int, error) {
	var n int
	err := r.db.QueryRow(r.rebind(`SELECT COUNT(*) FROM instance_database_provisioning WHERE host_id = ?`), id).Scan(&n)
	return n, err
}

// RevealAdminPassword decrypts the admin credential. Only orchestration code
// in the panel may call this; no handler returns it.
func (r *DatabaseHostRepository) RevealAdminPassword(id int64) (string, error) {
	var blob []byte
	err := r.db.QueryRow(r.rebind(`SELECT admin_password_blob FROM database_hosts WHERE id = ?`), id).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrDatabaseHostNotFound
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

// SetHealth records the outcome of a connection test.
func (r *DatabaseHostRepository) SetHealth(id int64, health, version, lastError string) error {
	_, err := r.db.Exec(r.rebind(`UPDATE database_hosts SET health = ?, version = ?, last_error = ?,
		last_health_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP WHERE id = ?`),
		health, version, lastError, id)
	return err
}

// TouchHealth records a successful implicit health observation (for example a
// successful provisioning) without overwriting the stored version with "".
func (r *DatabaseHostRepository) TouchHealth(id int64, version string) error {
	if strings.TrimSpace(version) == "" {
		_, err := r.db.Exec(r.rebind(`UPDATE database_hosts SET health = 'healthy', last_error = '',
			last_health_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP WHERE id = ?`), id)
		return err
	}
	_, err := r.db.Exec(r.rebind(`UPDATE database_hosts SET health = 'healthy', version = ?, last_error = '',
		last_health_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP WHERE id = ?`), version, id)
	return err
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// HostAllowsInstance reports whether an instance may use a host. An empty
// allow-list means every instance.
func HostAllowsInstance(host *DatabaseHost, instanceID int64) bool {
	raw := strings.TrimSpace(host.AllowedInstances)
	if raw == "" {
		return true
	}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if part == "*" {
			return true
		}
		if id, err := strconv.ParseInt(part, 10, 64); err == nil && id == instanceID {
			return true
		}
	}
	return false
}

// HostAllowsPrefix reports whether the logical allocation name is permitted
// by the host's prefix list (comma separated; empty permits everything).
func HostAllowsPrefix(host *DatabaseHost, logicalName string) bool {
	raw := strings.TrimSpace(host.AllowedPrefixes)
	if raw == "" {
		return true
	}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.HasPrefix(logicalName, part) {
			return true
		}
	}
	return false
}

// HealthStaleFor reports whether the cached health observation is older than
// d. Unparseable timestamps count as stale.
func HealthStaleFor(h *DatabaseHost, d time.Duration) bool {
	if h.LastHealthAt == "" {
		return true
	}
	for _, layout := range []string{"2006-01-02 15:04:05", time.RFC3339, "2006-01-02T15:04:05Z07:00"} {
		if ts, err := time.Parse(layout, h.LastHealthAt); err == nil {
			return time.Since(ts) > d
		}
	}
	return true
}
