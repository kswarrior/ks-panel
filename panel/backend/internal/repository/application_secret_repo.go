package repository

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/example/kspanel/internal/db"
	"github.com/example/kspanel/internal/models"
)

// ApplicationSecretRepository stores admin-managed, encrypted catalog-level
// secrets. The plaintext only exists in the API layer while sealing/opening;
// the repository sees ciphertext.
type ApplicationSecretRepository struct {
	db *sql.DB
}

func NewApplicationSecretRepository(db *sql.DB) *ApplicationSecretRepository {
	return &ApplicationSecretRepository{db: db}
}

func (r *ApplicationSecretRepository) engine() string { return detectEngine(r.db) }

func (r *ApplicationSecretRepository) rebind(q string) string { return db.Rebind(r.engine(), q) }

// ListApplicationSecrets returns metadata only (key + timestamps).
func (r *ApplicationSecretRepository) ListApplicationSecrets(appID int64) ([]models.ApplicationSecret, error) {
	rows, err := r.db.Query(r.rebind(
		`SELECT id, application_id, secret_key, updated_at FROM application_secrets WHERE application_id = ? ORDER BY secret_key ASC`),
		appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.ApplicationSecret, 0)
	for rows.Next() {
		var s models.ApplicationSecret
		var updated sql.NullString
		if err := rows.Scan(&s.ID, &s.ApplicationID, &s.Key, &updated); err != nil {
			return nil, err
		}
		s.UpdatedAt, _ = parseSQLiteTime(updated.String)
		out = append(out, s)
	}
	return out, rows.Err()
}

// GetApplicationSecrets returns the encrypted key->ciphertext map used by the
// run worker and installation start path.
func (r *ApplicationSecretRepository) GetApplicationSecrets(appID int64) (map[string]string, error) {
	rows, err := r.db.Query(r.rebind(
		`SELECT secret_key, value_encrypted FROM application_secrets WHERE application_id = ?`), appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// SetApplicationSecret upserts one encrypted secret.
func (r *ApplicationSecretRepository) SetApplicationSecret(appID int64, key, encrypted string) error {
	if appID <= 0 || key == "" {
		return fmt.Errorf("application and key are required")
	}
	now := time.Now().UTC()
	var id int64
	err := r.db.QueryRow(r.rebind(
		`SELECT id FROM application_secrets WHERE application_id = ? AND secret_key = ?`),
		appID, key).Scan(&id)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if id > 0 {
		_, err = r.db.Exec(r.rebind(
			`UPDATE application_secrets SET value_encrypted = ?, updated_at = ? WHERE id = ?`),
			encrypted, dbTimeArg(now), id)
		return err
	}
	_, err = r.db.Exec(r.rebind(
		`INSERT INTO application_secrets (application_id, secret_key, value_encrypted, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?)`),
		appID, key, encrypted, dbTimeArg(now), dbTimeArg(now))
	return err
}

func (r *ApplicationSecretRepository) DeleteApplicationSecret(appID int64, key string) error {
	_, err := r.db.Exec(r.rebind(
		`DELETE FROM application_secrets WHERE application_id = ? AND secret_key = ?`), appID, key)
	return err
}
