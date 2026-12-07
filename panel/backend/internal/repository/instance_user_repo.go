package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	ksdb "github.com/example/kspanel/internal/db"
)

// InstanceUser is one panel account linked to an instance. The owner is not
// stored here — it is instances.owner_id and rendered separately by the API.
type InstanceUser struct {
	ID          int64    `json:"id"`
	InstanceID  int64    `json:"instance_id"`
	UserID      int64    `json:"user_id"`
	Username    string   `json:"username"`
	Email       string   `json:"email"`
	Permissions []string `json:"permissions"`
	CreatedAt   string   `json:"created_at"`
}

// ErrInstanceUserExists is returned by Add when the (instance, user) pair is
// already linked.
var ErrInstanceUserExists = errors.New("instance user already linked")

// ErrInstanceUserNotFound is returned when an update/delete matches no row.
var ErrInstanceUserNotFound = errors.New("instance user not found")

// InstanceUserRepository owns the instance_users table (088).
type InstanceUserRepository struct {
	db *sql.DB
}

func NewInstanceUserRepository(db *sql.DB) *InstanceUserRepository {
	return &InstanceUserRepository{db: db}
}

func (r *InstanceUserRepository) engine() string { return detectEngine(r.db) }

func (r *InstanceUserRepository) rebind(q string) string { return ksdb.Rebind(r.engine(), q) }

// insertID executes an INSERT and returns the new primary key on every engine
// (pgx has no LastInsertId, so Postgres appends RETURNING id).
func (r *InstanceUserRepository) insertID(q string, args ...any) (int64, error) {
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

// List returns the linked accounts for an instance joined with their current
// username/email, ordered by username.
func (r *InstanceUserRepository) List(instanceID int64) ([]InstanceUser, error) {
	var n int
	if err := r.db.QueryRow(r.rebind(`SELECT COUNT(*) FROM instance_users WHERE instance_id = ?`), instanceID).Scan(&n); err != nil {
		return nil, err
	}
	out := make([]InstanceUser, 0, n)
	if n == 0 {
		return out, nil
	}
	rows, err := r.db.Query(
		r.rebind(`SELECT iu.id, iu.instance_id, iu.user_id, COALESCE(u.username, ''), COALESCE(u.email, ''),
		        iu.permissions, iu.created_at
		 FROM instance_users iu
		 JOIN users u ON u.id = iu.user_id
		 WHERE iu.instance_id = ?
		 ORDER BY u.username ASC`), instanceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var u InstanceUser
		var rawPerms, created sql.NullString
		if err := rows.Scan(&u.ID, &u.InstanceID, &u.UserID, &u.Username, &u.Email, &rawPerms, &created); err != nil {
			return nil, err
		}
		u.Permissions = decodeInstancePermissions(rawPerms.String)
		u.CreatedAt = created.String
		out = append(out, u)
	}
	return out, rows.Err()
}

// Permissions returns the linked account's permission keys. linked=false (nil
// perms, nil error) means the user is not a member of the instance.
func (r *InstanceUserRepository) Permissions(instanceID, userID int64) (perms []string, linked bool, err error) {
	var raw sql.NullString
	err = r.db.QueryRow(
		r.rebind(`SELECT permissions FROM instance_users WHERE instance_id = ? AND user_id = ?`),
		instanceID, userID,
	).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return decodeInstancePermissions(raw.String), true, nil
}

// ListLinkedInstanceIDs returns the ids of every instance the user is linked
// to as a subuser. Used by /api/me/instances so linked accounts see their
// instances alongside the ones they own.
func (r *InstanceUserRepository) ListLinkedInstanceIDs(userID int64) ([]int64, error) {
	rows, err := r.db.Query(
		r.rebind(`SELECT instance_id FROM instance_users WHERE user_id = ? ORDER BY instance_id ASC`),
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// Add links a panel user to an instance with the given permission keys.
func (r *InstanceUserRepository) Add(instanceID, userID int64, perms []string) (int64, error) {
	id, err := r.insertID(
		`INSERT INTO instance_users (instance_id, user_id, permissions) VALUES (?, ?, ?)`,
		instanceID, userID, encodeInstancePermissions(perms),
	)
	if err != nil {
		if isDupKeyErr(err) {
			return 0, ErrInstanceUserExists
		}
		return 0, err
	}
	return id, nil
}

// UpdatePermissions replaces the permission keys for one linked account.
func (r *InstanceUserRepository) UpdatePermissions(instanceID, userID int64, perms []string) error {
	res, err := r.db.Exec(
		r.rebind(`UPDATE instance_users SET permissions = ? WHERE instance_id = ? AND user_id = ?`),
		encodeInstancePermissions(perms), instanceID, userID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrInstanceUserNotFound
	}
	return nil
}

// Remove unlinks one account. Returns ErrInstanceUserNotFound when no row
// matched.
func (r *InstanceUserRepository) Remove(instanceID, userID int64) error {
	res, err := r.db.Exec(
		r.rebind(`DELETE FROM instance_users WHERE instance_id = ? AND user_id = ?`),
		instanceID, userID,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrInstanceUserNotFound
	}
	return nil
}

// Count returns how many accounts are linked to an instance.
func (r *InstanceUserRepository) Count(instanceID int64) (int, error) {
	var n int
	err := r.db.QueryRow(r.rebind(`SELECT COUNT(*) FROM instance_users WHERE instance_id = ?`), instanceID).Scan(&n)
	return n, err
}

func decodeInstancePermissions(raw string) []string {
	out := []string{}
	if strings.TrimSpace(raw) == "" {
		return out
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

func encodeInstancePermissions(perms []string) string {
	if perms == nil {
		perms = []string{}
	}
	b, err := json.Marshal(perms)
	if err != nil {
		return "[]"
	}
	return string(b)
}
