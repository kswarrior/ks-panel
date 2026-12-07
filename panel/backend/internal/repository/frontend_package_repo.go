package repository

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/example/kspanel/internal/models"
)

// FrontendPackageRepository persists custom frontend packages installed by admins.
type FrontendPackageRepository struct {
	db *sql.DB
}

func NewFrontendPackageRepository(db *sql.DB) *FrontendPackageRepository {
	return &FrontendPackageRepository{db: db}
}

const frontendPackageColumns = "id, name, description, version, path, index_html, size_bytes, file_count, installed_by, installed_at, updated_at"

func scanFrontendPackage(scanner interface{ Scan(...any) error }) (*models.FrontendPackage, error) {
	var p models.FrontendPackage
	var installedBy sql.NullInt64
	var installed, updated string
	if err := scanner.Scan(&p.ID, &p.Name, &p.Description, &p.Version, &p.Path, &p.IndexHTML, &p.SizeBytes, &p.FileCount, &installedBy, &installed, &updated); err != nil {
		return nil, err
	}
	if installedBy.Valid {
		p.InstalledBy = new(int64)
		*p.InstalledBy = installedBy.Int64
	}
	p.InstalledAt, _ = parseSQLiteTime(installed)
	p.UpdatedAt, _ = parseSQLiteTime(updated)
	return &p, nil
}

func scanFrontendPackageWithInstaller(scanner interface{ Scan(...any) error }) (*models.FrontendPackageWithInstaller, error) {
	var p models.FrontendPackageWithInstaller
	var installedBy sql.NullInt64
	var installed, updated string
	var installer sql.NullString
	if err := scanner.Scan(&p.ID, &p.Name, &p.Description, &p.Version, &p.Path, &p.IndexHTML, &p.SizeBytes, &p.FileCount, &installedBy, &installed, &updated, &installer); err != nil {
		return nil, err
	}
	if installedBy.Valid {
		p.InstalledBy = new(int64)
		*p.InstalledBy = installedBy.Int64
	}
	if installer.Valid {
		p.InstallerName = installer.String
	}
	p.InstalledAt, _ = parseSQLiteTime(installed)
	p.UpdatedAt, _ = parseSQLiteTime(updated)
	return &p, nil
}

// ListFrontendPackages returns every installed frontend package, newest-first.
func (r *FrontendPackageRepository) ListFrontendPackages() ([]models.FrontendPackage, error) {
	var n int
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM frontend_packages`).Scan(&n); err != nil {
		return nil, err
	}
	packages := make([]models.FrontendPackage, 0, n)
	if n == 0 {
		return packages, nil
	}
	rows, err := r.db.Query(`SELECT ` + frontendPackageColumns + ` FROM frontend_packages ORDER BY installed_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		p, err := scanFrontendPackage(rows)
		if err != nil {
			return nil, err
		}
		packages = append(packages, *p)
	}
	return packages, rows.Err()
}

// ListFrontendPackagesWithInstaller returns every package with the installer's username.
func (r *FrontendPackageRepository) ListFrontendPackagesWithInstaller() ([]models.FrontendPackageWithInstaller, error) {
	var n int
	if err := r.db.QueryRow(`SELECT COUNT(*) FROM frontend_packages`).Scan(&n); err != nil {
		return nil, err
	}
	out := make([]models.FrontendPackageWithInstaller, 0, n)
	if n == 0 {
		return out, nil
	}
	rows, err := r.db.Query(`
		SELECT fp.id, fp.name, fp.description, fp.version, fp.path, fp.index_html, fp.size_bytes, fp.file_count, fp.installed_by, fp.installed_at, fp.updated_at, u.username
		FROM frontend_packages fp
		LEFT JOIN users u ON u.id = fp.installed_by
		ORDER BY fp.installed_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		p, err := scanFrontendPackageWithInstaller(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// GetFrontendPackage returns a single package by id.
func (r *FrontendPackageRepository) GetFrontendPackage(id string) (*models.FrontendPackage, error) {
	row := r.db.QueryRow(`SELECT `+frontendPackageColumns+` FROM frontend_packages WHERE id = ?`, id)
	p, err := scanFrontendPackage(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("frontend package not found")
		}
		return nil, err
	}
	return p, nil
}

// UpsertFrontendPackageInput is the payload Create/Update accept.
type UpsertFrontendPackageInput struct {
	ID          string
	Name        string
	Description string
	Version     string
	Path        string
	IndexHTML   string
	SizeBytes   int64
	FileCount   int
	InstalledBy int64
}

// CreateFrontendPackage inserts a new frontend package.
func (r *FrontendPackageRepository) CreateFrontendPackage(in UpsertFrontendPackageInput) (*models.FrontendPackage, error) {
	if in.ID == "" {
		return nil, fmt.Errorf("package id is required")
	}
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	if in.InstalledBy != 0 {
		if _, err := r.db.Exec(
			`INSERT INTO frontend_packages (id, name, description, version, path, index_html, size_bytes, file_count, installed_by, installed_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			in.ID, in.Name, in.Description, in.Version, in.Path, in.IndexHTML, in.SizeBytes, in.FileCount, in.InstalledBy, now, now,
		); err != nil {
			return nil, err
		}
	} else {
		if _, err := r.db.Exec(
			`INSERT INTO frontend_packages (id, name, description, version, path, index_html, size_bytes, file_count, installed_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			in.ID, in.Name, in.Description, in.Version, in.Path, in.IndexHTML, in.SizeBytes, in.FileCount, now, now,
		); err != nil {
			return nil, err
		}
	}
	return r.GetFrontendPackage(in.ID)
}

// UpdateFrontendPackage updates name/description/version and bumps updated_at.
func (r *FrontendPackageRepository) UpdateFrontendPackage(id, name, description, version string) (*models.FrontendPackage, error) {
	if id == "" {
		return nil, fmt.Errorf("package id is required")
	}
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	res, err := r.db.Exec(
		`UPDATE frontend_packages SET name = ?, description = ?, version = ?, updated_at = ? WHERE id = ?`,
		name, description, version, now, id,
	)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, fmt.Errorf("frontend package not found")
	}
	return r.GetFrontendPackage(id)
}

// DeleteFrontendPackage removes a frontend package.
func (r *FrontendPackageRepository) DeleteFrontendPackage(id string) error {
	if id == "" {
		return fmt.Errorf("package id is required")
	}
	res, err := r.db.Exec(`DELETE FROM frontend_packages WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("frontend package not found")
	}
	return nil
}

// GetActiveFrontendPackageID returns the currently active frontend package id from settings.
// Empty string means the embedded default frontend is active.
func (r *FrontendPackageRepository) GetActiveFrontendPackageID() (string, error) {
	var v string
	err := r.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, "active_frontend_package").Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read active frontend package: %w", err)
	}
	return v, nil
}

// SetActiveFrontendPackageID sets the currently active frontend package id.
// Empty string means "use embedded default frontend".
func (r *FrontendPackageRepository) SetActiveFrontendPackageID(packageID string) error {
	now := time.Now().UTC().Format("2006-01-02 15:04:05")
	res, err := r.db.Exec(
		`UPDATE settings SET value = ? WHERE key = ?`,
		packageID, "active_frontend_package",
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	if _, err := r.db.Exec(
		`INSERT INTO settings (key, value) VALUES (?, ?)`,
		"active_frontend_package", packageID,
	); err != nil {
		return err
	}
	return nil
}