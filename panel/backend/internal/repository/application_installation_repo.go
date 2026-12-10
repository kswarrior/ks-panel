package repository

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/example/kspanel/internal/db"
	"github.com/example/kspanel/internal/models"
)

// ApplicationInstallationRepository owns the durable per-user installation
// rows. Config values are sealed by the API layer before they reach this
// repository; the column never stores plaintext for new writes
// (config_sealed=1 records that invariant).
type ApplicationInstallationRepository struct {
	db *sql.DB
}

func NewApplicationInstallationRepository(db *sql.DB) *ApplicationInstallationRepository {
	return &ApplicationInstallationRepository{db: db}
}

func (r *ApplicationInstallationRepository) engine() string { return detectEngine(r.db) }

func (r *ApplicationInstallationRepository) rebind(q string) string { return db.Rebind(r.engine(), q) }

const installationColumns = `id, application_id, owner_id, name, config_values, status, last_error, node_id,
	revision, config_sealed, auto_restart, memory_mb, pids_limit, cpu_shares, started_at, stopped_at,
	last_run_id, created_at, updated_at`

func scanInstallation(scanner interface{ Scan(...any) error }) (*models.ApplicationInstallation, error) {
	var in models.ApplicationInstallation
	var id, appID, ownerID, nodeID sql.NullInt64
	var name, config, status, lastErr sql.NullString
	var revision, configSealed, autoRestart, memoryMB, pidsLimit, cpuShares, lastRunID sql.NullInt64
	var startedAt, stoppedAt, created, updated sql.NullString
	if err := scanner.Scan(&id, &appID, &ownerID, &name, &config, &status, &lastErr, &nodeID,
		&revision, &configSealed, &autoRestart, &memoryMB, &pidsLimit, &cpuShares,
		&startedAt, &stoppedAt, &lastRunID, &created, &updated); err != nil {
		return nil, err
	}
	if !id.Valid {
		return nil, nil
	}
	in.ID = id.Int64
	in.ApplicationID = appID.Int64
	in.OwnerID = ownerID.Int64
	in.Name = name.String
	in.ConfigValues = config.String
	in.Status = status.String
	in.LastError = lastErr.String
	in.NodeID = nodeID.Int64
	in.Revision = revision.Int64
	if in.Revision == 0 {
		in.Revision = 1
	}
	in.ConfigSealed = configSealed.Int64 != 0
	in.AutoRestart = autoRestart.Int64 != 0
	in.MemoryMB = memoryMB.Int64
	in.PIDsLimit = pidsLimit.Int64
	in.CPUShares = cpuShares.Int64
	in.LastRunID = lastRunID.Int64
	if startedAt.Valid {
		if t, err := parseDBTime(startedAt.String); err == nil && !t.IsZero() {
			in.StartedAt = &t
		}
	}
	if stoppedAt.Valid {
		if t, err := parseDBTime(stoppedAt.String); err == nil && !t.IsZero() {
			in.StoppedAt = &t
		}
	}
	in.CreatedAt, _ = parseSQLiteTime(created.String)
	in.UpdatedAt, _ = parseSQLiteTime(updated.String)
	return &in, nil
}

// CreateInstallationInput is the validated installation manifest.
type CreateInstallationInput struct {
	ApplicationID int64
	OwnerID       int64
	Name          string
	SealedConfig  string
	NodeID        int64
	AutoRestart   bool
	MemoryMB      int64
	PIDsLimit     int64
	CPUShares     int64
}

func (r *ApplicationInstallationRepository) CreateInstallation(in CreateInstallationInput) (*models.ApplicationInstallation, error) {
	if in.ApplicationID <= 0 || in.OwnerID <= 0 {
		return nil, fmt.Errorf("application and owner are required")
	}
	if in.Name == "" {
		return nil, fmt.Errorf("installation name is required")
	}
	autoRestart := 0
	if in.AutoRestart {
		autoRestart = 1
	}
	now := dbTimeArg(time.Now())
	sealed := 0
	if in.SealedConfig != "" {
		sealed = 1
	}
	var id int64
	var err error
	if r.engine() == "postgres" {
		err = r.db.QueryRow(r.rebind(
			`INSERT INTO application_installations
			 (application_id, owner_id, name, config_values, status, last_error, node_id,
			  revision, config_sealed, auto_restart, memory_mb, pids_limit, cpu_shares, created_at, updated_at)
			 VALUES (?, ?, ?, ?, 'pending', '', ?, 1, ?, ?, ?, ?, ?, ?, ?) RETURNING id`),
			in.ApplicationID, in.OwnerID, in.Name, in.SealedConfig, in.NodeID,
			sealed, autoRestart, in.MemoryMB, in.PIDsLimit, in.CPUShares, now, now,
		).Scan(&id)
	} else {
		res, xerr := r.db.Exec(r.rebind(
			`INSERT INTO application_installations
			 (application_id, owner_id, name, config_values, status, last_error, node_id,
			  revision, config_sealed, auto_restart, memory_mb, pids_limit, cpu_shares, created_at, updated_at)
			 VALUES (?, ?, ?, ?, 'pending', '', ?, 1, ?, ?, ?, ?, ?, ?, ?)`),
			in.ApplicationID, in.OwnerID, in.Name, in.SealedConfig, in.NodeID,
			sealed, autoRestart, in.MemoryMB, in.PIDsLimit, in.CPUShares, now, now,
		)
		if xerr == nil {
			id, xerr = res.LastInsertId()
		}
		err = xerr
	}
	if err != nil {
		return nil, err
	}
	return r.GetInstallation(id)
}

func (r *ApplicationInstallationRepository) GetInstallation(id int64) (*models.ApplicationInstallation, error) {
	row := r.db.QueryRow(r.rebind(`SELECT `+installationColumns+` FROM application_installations WHERE id = ?`), id)
	in, err := scanInstallation(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("installation not found")
		}
		return nil, err
	}
	if in == nil {
		return nil, fmt.Errorf("installation not found")
	}
	return in, nil
}

// ListInstallationsFilter narrows the installation list.
type ListInstallationsFilter struct {
	ApplicationID  int64
	OwnerID        int64
	IncludeDeleted bool
}

func (r *ApplicationInstallationRepository) ListInstallations(f ListInstallationsFilter) ([]models.ApplicationInstallation, error) {
	q := `SELECT ` + installationColumns + ` FROM application_installations`
	var where []string
	var args []any
	if f.ApplicationID > 0 {
		where = append(where, "application_id = ?")
		args = append(args, f.ApplicationID)
	}
	if f.OwnerID > 0 {
		where = append(where, "owner_id = ?")
		args = append(args, f.OwnerID)
	}
	if len(where) > 0 {
		q += " WHERE " + joinAnd(where)
	}
	q += " ORDER BY id DESC"
	rows, err := r.db.Query(r.rebind(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.ApplicationInstallation, 0)
	for rows.Next() {
		in, err := scanInstallation(rows)
		if err != nil {
			return nil, err
		}
		if in != nil {
			out = append(out, *in)
		}
	}
	return out, rows.Err()
}

func (r *ApplicationInstallationRepository) CountInstallations(appID int64) (int, error) {
	var n int
	err := r.db.QueryRow(r.rebind(
		`SELECT COUNT(*) FROM application_installations WHERE application_id = ?`), appID).Scan(&n)
	return n, err
}

// UpdateInstallationConfig replaces the sealed config and bumps revision.
func (r *ApplicationInstallationRepository) UpdateInstallationConfig(id int64, sealedConfig string, nodeID int64) (*models.ApplicationInstallation, error) {
	now := dbTimeArg(time.Now())
	sealed := 0
	if sealedConfig != "" {
		sealed = 1
	}
	res, err := r.db.Exec(r.rebind(
		`UPDATE application_installations
		 SET config_values = ?, config_sealed = ?, node_id = ?, revision = revision + 1, updated_at = ?
		 WHERE id = ?`),
		sealedConfig, sealed, nodeID, now, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, fmt.Errorf("installation not found")
	}
	return r.GetInstallation(id)
}

// UpdateInstallationSettings replaces the editable installation fields and
// bumps revision. Config is sealed by the API layer before it reaches here.
type UpdateInstallationInput struct {
	Name         string
	SealedConfig string
	NodeID       int64
	AutoRestart  bool
	MemoryMB     int64
	PIDsLimit    int64
	CPUShares    int64
}

func (r *ApplicationInstallationRepository) UpdateInstallationSettings(id int64, in UpdateInstallationInput) (*models.ApplicationInstallation, error) {
	autoRestart := 0
	if in.AutoRestart {
		autoRestart = 1
	}
	sealed := 0
	if in.SealedConfig != "" {
		sealed = 1
	}
	now := dbTimeArg(time.Now())
	res, err := r.db.Exec(r.rebind(
		`UPDATE application_installations
		 SET name = ?, config_values = ?, config_sealed = ?, node_id = ?,
		     auto_restart = ?, memory_mb = ?, pids_limit = ?, cpu_shares = ?,
		     revision = revision + 1, updated_at = ?
		 WHERE id = ?`),
		in.Name, in.SealedConfig, sealed, in.NodeID,
		autoRestart, in.MemoryMB, in.PIDsLimit, in.CPUShares, now, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, fmt.Errorf("installation not found")
	}
	return r.GetInstallation(id)
}

// SetInstallationStatus applies a validated lifecycle transition and bumps
// the revision so an in-flight start for an older revision cannot win.
func (r *ApplicationInstallationRepository) SetInstallationStatus(id int64, from, to, lastErr string) error {
	now := dbTimeArg(time.Now())
	var startedArg, stoppedArg any
	switch to {
	case "running", "starting":
		startedArg = now
	case "stopped", "failed", "error":
		stoppedArg = now
	}
	res, err := r.db.Exec(r.rebind(
		`UPDATE application_installations
		 SET status = ?, last_error = ?, revision = revision + 1, updated_at = ?,
		     started_at = COALESCE(?, started_at), stopped_at = COALESCE(?, stopped_at)
		 WHERE id = ? AND status = ?`),
		to, lastErr, now, startedArg, stoppedArg, id, from)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("installation not found or status changed concurrently")
	}
	return nil
}

// SetInstallationStatusUnconditional is used when reconciling with the edge's
// authoritative state (which may differ from our last optimistic write).
func (r *ApplicationInstallationRepository) SetInstallationStatusUnconditional(id int64, to, lastErr string) error {
	now := dbTimeArg(time.Now())
	var startedArg, stoppedArg any
	switch to {
	case "running":
		startedArg = now
	case "stopped", "failed", "error":
		stoppedArg = now
	}
	_, err := r.db.Exec(r.rebind(
		`UPDATE application_installations
		 SET status = ?, last_error = ?, revision = revision + 1, updated_at = ?,
		     started_at = COALESCE(?, started_at), stopped_at = COALESCE(?, stopped_at)
		 WHERE id = ?`),
		to, lastErr, now, startedArg, stoppedArg, id)
	return err
}

func (r *ApplicationInstallationRepository) SetInstallationLastRun(id, runID int64, status, lastErr string) error {
	now := dbTimeArg(time.Now())
	_, err := r.db.Exec(r.rebind(
		`UPDATE application_installations SET last_run_id = ?, last_error = ?, updated_at = ? WHERE id = ?`),
		runID, lastErr, now, id)
	return err
}

func (r *ApplicationInstallationRepository) DeleteInstallation(id int64) error {
	res, err := r.db.Exec(r.rebind(`DELETE FROM application_installations WHERE id = ?`), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("installation not found")
	}
	return nil
}

func joinAnd(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += " AND "
		}
		out += p
	}
	return out
}
