package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/example/kspanel/internal/db"
	"github.com/example/kspanel/internal/models"
)

var (
	ErrApplicationPermissionsNotGranted = errors.New("application permissions not granted")
	ErrApplicationNotFound              = errors.New("application not found")
	ErrApplicationArchived              = errors.New("application is archived")
	ErrRunNotFound                      = errors.New("application run not found")
)

type ApplicationRepository struct {
	db *sql.DB
}

func NewApplicationRepository(db *sql.DB) *ApplicationRepository {
	return &ApplicationRepository{db: db}
}

// DB exposes the underlying handle for workers that share the connection
// pool (cancel polling, schedule updates).
func (r *ApplicationRepository) DB() *sql.DB { return r.db }

func (r *ApplicationRepository) engine() string { return detectEngine(r.db) }

func (r *ApplicationRepository) rebind(q string) string { return db.Rebind(r.engine(), q) }

func (r *ApplicationRepository) insertID(q string, args ...any) (int64, error) {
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

// applicationColumns intentionally includes owner_id, deleted_at and
// deleted_by. The original list omitted owner_id, which made every OWN-scope
// filter read owner_id=0 and hid/denied correctly owned rows.
const applicationColumns = `id, name, slug, category, version, description, icon, COALESCE(color, ''), runtime, entrypoint,
	config_schema, files, env, permissions, active, uploaded_by, owner_id, source, source_url, created_at, updated_at,
	deleted_at, deleted_by`

func scanApplication(scanner interface{ Scan(...any) error }) (*models.Application, error) {
	var a models.Application
	var cfgSchema, files, env, perms, source, sourceURL string
	var uploadedBy, ownerID, deletedBy sql.NullInt64
	var active int
	var created, updated string
	var deletedAt sql.NullString
	if err := scanner.Scan(&a.ID, &a.Name, &a.Slug, &a.Category, &a.Version, &a.Description,
		&a.Icon, &a.Color, &a.Runtime, &a.Entrypoint, &cfgSchema, &files, &env, &perms, &active,
		&uploadedBy, &ownerID, &source, &sourceURL, &created, &updated, &deletedAt, &deletedBy); err != nil {
		return nil, err
	}
	a.ConfigSchema = json.RawMessage(cfgSchema)
	a.Files = json.RawMessage(files)
	a.Env = json.RawMessage(env)
	a.Permissions = json.RawMessage(perms)
	a.Active = active != 0
	if source == "" {
		source = models.ApplicationSourceFile
	}
	a.Source = source
	a.SourceURL = sourceURL
	if uploadedBy.Valid {
		v := uploadedBy.Int64
		a.UploadedBy = &v
	}
	if ownerID.Valid {
		a.OwnerID = ownerID.Int64
	}
	if deletedAt.Valid {
		if t, terr := parseDBTime(deletedAt.String); terr == nil && !t.IsZero() {
			a.DeletedAt = &t
		}
	}
	if deletedBy.Valid {
		v := deletedBy.Int64
		a.DeletedBy = &v
	}
	a.CreatedAt, _ = parseSQLiteTime(created)
	a.UpdatedAt, _ = parseSQLiteTime(updated)
	return &a, nil
}

type ApplicationPermissionReq struct {
	Capability  string `json:"capability"`
	AccessLevel string `json:"access_level"`
}

type CreateApplicationInput struct {
	Name           string
	Slug           string
	Category       string
	Version        string
	Description    string
	Icon           string
	Color          string
	Runtime        string
	Entrypoint     string
	ConfigSchema   json.RawMessage
	Files          json.RawMessage
	PermissionsReq []ApplicationPermissionReq
	UploadedBy     int64
	Source         string
	SourceURL      string
}

func (r *ApplicationRepository) CreateApplication(in CreateApplicationInput) (*models.Application, error) {
	if in.Name == "" || in.Slug == "" {
		return nil, fmt.Errorf("name and slug are required")
	}
	if in.Category == "" {
		in.Category = "custom"
	}
	if in.Version == "" {
		in.Version = "1.0.0"
	}
	if in.Runtime == "" {
		in.Runtime = "nodejs"
	}
	cfgSchema := string(in.ConfigSchema)
	if cfgSchema == "" {
		cfgSchema = "[]"
	}
	files := string(in.Files)
	if files == "" {
		files = "[]"
	}
	perms, _ := json.Marshal(in.PermissionsReq)
	if string(perms) == "" {
		perms = []byte("[]")
	}
	source := in.Source
	if source == "" {
		source = models.ApplicationSourceFile
	}
	now := dbTimeArg(time.Now())

	tx, err := r.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var res sql.Result
	if in.UploadedBy != 0 {
		res, err = tx.Exec(r.rebind(
			`INSERT INTO applications (name, slug, category, version, description, icon, color, runtime, entrypoint,
				config_schema, files, permissions, active, uploaded_by, owner_id, source, source_url, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?, ?, ?)`),
			in.Name, in.Slug, in.Category, in.Version, in.Description, in.Icon, in.Color,
			in.Runtime, in.Entrypoint, cfgSchema, files, string(perms),
			in.UploadedBy, in.UploadedBy, source, in.SourceURL, now, now,
		)
	} else {
		res, err = tx.Exec(r.rebind(
			`INSERT INTO applications (name, slug, category, version, description, icon, color, runtime, entrypoint,
				config_schema, files, permissions, active, source, source_url, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?)`),
			in.Name, in.Slug, in.Category, in.Version, in.Description, in.Icon, in.Color,
			in.Runtime, in.Entrypoint, cfgSchema, files, string(perms),
			source, in.SourceURL, now, now,
		)
	}
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		// Postgres: LastInsertId is unsupported; re-insert with RETURNING is
		// not an option after the fact, so use the slug lookup (unique).
		if r.engine() == "postgres" {
			if qerr := tx.QueryRow(r.rebind(`SELECT id FROM applications WHERE slug = ?`), in.Slug).Scan(&id); qerr != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	for _, p := range in.PermissionsReq {
		if _, err := tx.Exec(r.rebind(
			`INSERT INTO application_permissions (application_id, capability, access_level, granted) VALUES (?, ?, ?, 0)`),
			id, p.Capability, p.AccessLevel,
		); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.GetApplication(id)
}

type UpdateApplicationInput struct {
	Name         string
	Category     string
	Version      string
	Description  string
	Icon         string
	Color        string
	Runtime      string
	Entrypoint   string
	ConfigSchema json.RawMessage
	// Files is optional; nil leaves the stored script files untouched so
	// partial editors (general-info form) don't wipe Studio files.
	Files json.RawMessage
}

func (r *ApplicationRepository) UpdateApplication(id int64, in UpdateApplicationInput) (*models.Application, error) {
	if id == 0 {
		return nil, fmt.Errorf("application id is required")
	}
	cfgSchema := string(in.ConfigSchema)
	if cfgSchema == "" {
		cfgSchema = "[]"
	}
	now := dbTimeArg(time.Now())
	var res sql.Result
	var err error
	if in.Files != nil {
		files := string(in.Files)
		if files == "" {
			files = "[]"
		}
		res, err = r.db.Exec(r.rebind(
			`UPDATE applications SET name = ?, category = ?, version = ?, description = ?,
			 icon = ?, color = ?, runtime = ?, entrypoint = ?, config_schema = ?, files = ?, updated_at = ?
			 WHERE id = ? AND deleted_at IS NULL`),
			in.Name, in.Category, in.Version, in.Description,
			in.Icon, in.Color, in.Runtime, in.Entrypoint, cfgSchema, files, now, id,
		)
	} else {
		res, err = r.db.Exec(r.rebind(
			`UPDATE applications SET name = ?, category = ?, version = ?, description = ?,
			 icon = ?, color = ?, runtime = ?, entrypoint = ?, config_schema = ?, updated_at = ?
			 WHERE id = ? AND deleted_at IS NULL`),
			in.Name, in.Category, in.Version, in.Description,
			in.Icon, in.Color, in.Runtime, in.Entrypoint, cfgSchema, now, id,
		)
	}
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrApplicationNotFound
	}
	return r.GetApplication(id)
}

// ListApplications returns the live catalog (archived rows excluded).
func (r *ApplicationRepository) ListApplications() ([]models.Application, error) {
	return r.ListApplicationsFiltered(false)
}

// ListApplicationsFiltered optionally includes archived (soft-deleted) rows.
func (r *ApplicationRepository) ListApplicationsFiltered(includeArchived bool) ([]models.Application, error) {
	where := "WHERE a.deleted_at IS NULL"
	if includeArchived {
		where = ""
	}
	rows, err := r.db.Query(`
		SELECT a.id, a.name, a.slug, a.category, a.version, a.description, a.icon, COALESCE(a.color, ''),
		       a.runtime, a.entrypoint, a.config_schema, a.files, a.env, a.permissions, a.active,
		       a.uploaded_by, a.owner_id, a.source, a.source_url, a.created_at, a.updated_at,
		       a.deleted_at, a.deleted_by, u.username
		FROM applications a
		LEFT JOIN users u ON u.id = a.uploaded_by
		` + where + `
		ORDER BY a.updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.Application, 0)
	for rows.Next() {
		var a models.Application
		var cfgSchema, files, env, perms, source, sourceURL string
		var uploadedBy, ownerID, deletedBy sql.NullInt64
		var active int
		var created, updated string
		var deletedAt sql.NullString
		var owner sql.NullString
		if err := rows.Scan(&a.ID, &a.Name, &a.Slug, &a.Category, &a.Version, &a.Description,
			&a.Icon, &a.Color, &a.Runtime, &a.Entrypoint, &cfgSchema, &files, &env, &perms, &active,
			&uploadedBy, &ownerID, &source, &sourceURL, &created, &updated, &deletedAt, &deletedBy, &owner); err != nil {
			return nil, err
		}
		a.ConfigSchema = json.RawMessage(cfgSchema)
		a.Files = json.RawMessage(files)
		a.Env = json.RawMessage(env)
		a.Permissions = json.RawMessage(perms)
		a.Active = active != 0
		if source == "" {
			source = models.ApplicationSourceFile
		}
		a.Source = source
		a.SourceURL = sourceURL
		if uploadedBy.Valid {
			v := uploadedBy.Int64
			a.UploadedBy = &v
		}
		if ownerID.Valid {
			a.OwnerID = ownerID.Int64
		}
		if deletedAt.Valid {
			if t, terr := parseDBTime(deletedAt.String); terr == nil && !t.IsZero() {
				a.DeletedAt = &t
			}
		}
		if deletedBy.Valid {
			v := deletedBy.Int64
			a.DeletedBy = &v
		}
		a.CreatedAt, _ = parseSQLiteTime(created)
		a.UpdatedAt, _ = parseSQLiteTime(updated)
		a.OwnerName = owner.String
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *ApplicationRepository) GetApplication(id int64) (*models.Application, error) {
	row := r.db.QueryRow(r.rebind(`SELECT `+applicationColumns+` FROM applications WHERE id = ?`), id)
	a, err := scanApplication(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrApplicationNotFound
		}
		return nil, err
	}
	if a.UploadedBy != nil {
		var nm sql.NullString
		_ = r.db.QueryRow(r.rebind(`SELECT username FROM users WHERE id = ?`), *a.UploadedBy).Scan(&nm)
		a.OwnerName = nm.String
	}
	return a, nil
}

func (r *ApplicationRepository) ListApplicationPermissions(appID int64) ([]models.ApplicationPermission, error) {
	rows, err := r.db.Query(r.rebind(`SELECT id, application_id, capability, access_level, granted FROM application_permissions WHERE application_id = ? ORDER BY id ASC`), appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.ApplicationPermission, 0)
	for rows.Next() {
		var p models.ApplicationPermission
		var granted int
		if err := rows.Scan(&p.ID, &p.ApplicationID, &p.Capability, &p.AccessLevel, &granted); err != nil {
			return nil, err
		}
		p.Granted = granted != 0
		out = append(out, p)
	}
	return out, rows.Err()
}

type AppGrantDecision struct {
	Capability string
	Granted    bool
}

func (r *ApplicationRepository) SetApplicationGrants(appID int64, decisions []AppGrantDecision) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, d := range decisions {
		flag := 0
		if d.Granted {
			flag = 1
		}
		if _, err := tx.Exec(r.rebind(
			`UPDATE application_permissions SET granted = ? WHERE application_id = ? AND capability = ?`),
			flag, appID, d.Capability,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *ApplicationRepository) AllApplicationGrantsGranted(appID int64) (bool, error) {
	var pending int
	if err := r.db.QueryRow(r.rebind(
		`SELECT COUNT(*) FROM application_permissions WHERE application_id = ? AND granted = 0`),
		appID,
	).Scan(&pending); err != nil {
		return false, err
	}
	return pending == 0, nil
}

func (r *ApplicationRepository) ActivateApplication(appID int64) error {
	ok, err := r.AllApplicationGrantsGranted(appID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrApplicationPermissionsNotGranted
	}
	now := dbTimeArg(time.Now())
	res, err := r.db.Exec(r.rebind(`UPDATE applications SET active = 1, updated_at = ? WHERE id = ? AND deleted_at IS NULL`), now, appID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrApplicationNotFound
	}
	return nil
}

func (r *ApplicationRepository) DeactivateApplication(appID int64) error {
	now := dbTimeArg(time.Now())
	res, err := r.db.Exec(r.rebind(`UPDATE applications SET active = 0, updated_at = ? WHERE id = ? AND deleted_at IS NULL`), now, appID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrApplicationNotFound
	}
	return nil
}

// DeleteApplication soft-deletes the catalog row. Run history and
// installation rows stay intact; archived rows are excluded from the live
// catalog and can be restored or explicitly purged.
func (r *ApplicationRepository) DeleteApplication(id int64) error {
	return r.SoftDeleteApplication(id, 0)
}

// SoftDeleteApplication archives an application. deletedBy=0 leaves the actor
// unset (legacy callers/tests).
func (r *ApplicationRepository) SoftDeleteApplication(id, deletedBy int64) error {
	now := dbTimeArg(time.Now())
	var deletedByArg any
	if deletedBy > 0 {
		deletedByArg = deletedBy
	}
	res, err := r.db.Exec(r.rebind(
		`UPDATE applications SET deleted_at = ?, deleted_by = ?, active = 0, updated_at = ?
		 WHERE id = ? AND deleted_at IS NULL`),
		now, deletedByArg, now, id,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrApplicationNotFound
	}
	return nil
}

// RestoreApplication un-archives a catalog row.
func (r *ApplicationRepository) RestoreApplication(id int64) error {
	now := dbTimeArg(time.Now())
	res, err := r.db.Exec(r.rebind(
		`UPDATE applications SET deleted_at = NULL, deleted_by = NULL, updated_at = ?
		 WHERE id = ? AND deleted_at IS NOT NULL`),
		now, id,
	)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrApplicationNotFound
	}
	return nil
}

// PurgeApplication permanently removes an archived row. The FK cascades
// remove grants/secrets/schedules/installations; run history is detached
// from the catalog instead of being destroyed (application_id kept for
// audit) by deleting the app row only after copying nothing — callers that
// need retention use the archive path instead.
func (r *ApplicationRepository) PurgeApplication(id int64) error {
	// Preserve run history across a hard purge by detaching it first. The
	// runs stay queryable in the admin audit feed via the null-able
	// application_id (schema allows 0/NULL? keep the FK satisfied by
	// setting 0 would violate FK, so runs are explicitly deleted per the
	// documented purge contract: purge = "remove everything").
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var archived sql.NullString
	if err := tx.QueryRow(r.rebind(`SELECT deleted_at FROM applications WHERE id = ?`), id).Scan(&archived); err != nil {
		if err == sql.ErrNoRows {
			return ErrApplicationNotFound
		}
		return err
	}
	if !archived.Valid {
		return fmt.Errorf("application must be archived before purge")
	}
	if _, err := tx.Exec(r.rebind(`DELETE FROM application_runs WHERE application_id = ?`), id); err != nil {
		return err
	}
	if _, err := tx.Exec(r.rebind(`DELETE FROM applications WHERE id = ?`), id); err != nil {
		return err
	}
	return tx.Commit()
}

// PurgeArchivedOlderThan removes archived applications older than cutoff
// (retention sweep). Returns the number purged.
func (r *ApplicationRepository) PurgeArchivedOlderThan(cutoff time.Time) (int, error) {
	rows, err := r.db.Query(r.rebind(
		`SELECT id FROM applications WHERE deleted_at IS NOT NULL AND deleted_at < ?`), dbTimeArg(cutoff))
	if err != nil {
		return 0, err
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	for _, id := range ids {
		if err := r.PurgeApplication(id); err == nil {
			n++
		}
	}
	return n, nil
}

func (r *ApplicationRepository) UpdateApplicationEnv(id int64, envJSON string) error {
	now := dbTimeArg(time.Now())
	res, err := r.db.Exec(r.rebind(`UPDATE applications SET env = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`), envJSON, now, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrApplicationNotFound
	}
	return nil
}

// ApplicationRunStatuses lists the queue/execution lifecycle values.
var ApplicationRunStatuses = []string{
	models.AppRunStatusQueued, models.AppRunStatusRunning, models.AppRunStatusSucceeded,
	models.AppRunStatusFailed, models.AppRunStatusError, models.AppRunStatusCancelled,
}

const applicationRunColumns = `id, application_id, installation_id, triggered_by, target, node_id, node_name,
	exec_mode, workload, status, exit_code, output, error_output, error, timeout_sec,
	source, idempotency_key, priority, attempt, max_attempts, cancel_requested,
	available_at, started_at, created_at, ended_at`

const applicationRunWorkerColumns = applicationRunColumns + `, sealed_env`

func scanApplicationRunWithEnv(scanner interface{ Scan(...any) error }, withEnv bool) (*models.ApplicationRun, error) {
	var run models.ApplicationRun
	var id, appID, installationID, nodeID, exitCode, timeoutSec, priority, attempt, maxAttempts, cancel sql.NullInt64
	var triggeredBy sql.NullInt64
	var target, nodeName, execMode, workload, status, output, errorOutput, runErr sql.NullString
	var source, idemKey sql.NullString
	var availableAt, startedAt, created, ended sql.NullString
	var sealedEnv sql.NullString
	dest := []any{&id, &appID, &installationID, &triggeredBy, &target, &nodeID,
		&nodeName, &execMode, &workload, &status, &exitCode, &output, &errorOutput,
		&runErr, &timeoutSec, &source, &idemKey, &priority, &attempt, &maxAttempts,
		&cancel, &availableAt, &startedAt, &created, &ended}
	if withEnv {
		dest = append(dest, &sealedEnv)
	}
	if err := scanner.Scan(dest...); err != nil {
		return nil, err
	}
	if !id.Valid {
		return nil, nil
	}
	run.ID = id.Int64
	run.ApplicationID = appID.Int64
	run.InstallationID = installationID.Int64
	run.Target = target.String
	run.NodeID = nodeID.Int64
	if triggeredBy.Valid {
		v := triggeredBy.Int64
		run.TriggeredBy = &v
	}
	run.NodeName = nodeName.String
	run.ExecMode = execMode.String
	run.Workload = workload.String
	run.Status = status.String
	run.Output = output.String
	run.ErrorOutput = errorOutput.String
	run.Error = runErr.String
	run.ExitCode = int(exitCode.Int64)
	run.TimeoutSec = int(timeoutSec.Int64)
	run.Source = source.String
	run.IdempotencyKey = idemKey.String
	run.Priority = int(priority.Int64)
	run.Attempt = int(attempt.Int64)
	run.MaxAttempts = int(maxAttempts.Int64)
	run.CancelRequested = cancel.Int64 != 0
	if availableAt.Valid {
		if t, err := parseDBTime(availableAt.String); err == nil && !t.IsZero() {
			run.AvailableAt = &t
		}
	}
	if startedAt.Valid {
		if t, err := parseDBTime(startedAt.String); err == nil && !t.IsZero() {
			run.StartedAt = &t
		}
	}
	run.CreatedAt, _ = parseSQLiteTime(created.String)
	run.EndedAt, _ = parseSQLiteTime(ended.String)
	if withEnv {
		run.SealedEnv = sealedEnv.String
	}
	return &run, nil
}

// EnqueueRunInput is the durable queue write for a new execution.
type EnqueueRunInput struct {
	Run            *models.ApplicationRun
	SealedEnv      string
	AvailableAt    *time.Time
	MaxAttempts    int
	IdempotencyKey string
}

// EnqueueApplicationRun inserts a queued run. When IdempotencyKey is set and
// a row for the same application+key already exists, the existing run id is
// returned with existed=true (retries never double-execute a run).
func (r *ApplicationRepository) EnqueueApplicationRun(in EnqueueRunInput) (id int64, existed bool, err error) {
	run := in.Run
	if run == nil || run.ApplicationID <= 0 {
		return 0, false, fmt.Errorf("application id is required")
	}
	if in.IdempotencyKey != "" {
		var existing int64
		qerr := r.db.QueryRow(r.rebind(
			`SELECT id FROM application_runs WHERE application_id = ? AND idempotency_key = ?`),
			run.ApplicationID, in.IdempotencyKey).Scan(&existing)
		if qerr == nil {
			return existing, true, nil
		}
		if qerr != sql.ErrNoRows {
			return 0, false, qerr
		}
	}
	now := time.Now().UTC()
	available := now
	if in.AvailableAt != nil {
		available = in.AvailableAt.UTC()
	}
	maxAttempts := in.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 1
	}
	source := run.Source
	if source == "" {
		source = models.AppRunSourceDashboard
	}
	var idemArg any
	if in.IdempotencyKey != "" {
		idemArg = in.IdempotencyKey
	}
	var triggeredArg any
	if run.TriggeredBy != nil {
		triggeredArg = *run.TriggeredBy
	}
	q := `INSERT INTO application_runs
		(application_id, installation_id, triggered_by, target, node_id, node_name, exec_mode, workload,
		 status, timeout_sec, source, idempotency_key, priority, attempt, max_attempts,
		 available_at, created_at, ended_at, sealed_env)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, '', ?)`
	id, err = r.insertID(q,
		run.ApplicationID, run.InstallationID, triggeredArg, run.Target, run.NodeID, run.NodeName,
		run.ExecMode, run.Workload, models.AppRunStatusQueued, run.TimeoutSec, source,
		idemArg, run.Priority, maxAttempts, dbTimeArg(available), dbTimeArg(now), in.SealedEnv,
	)
	if err != nil && in.IdempotencyKey != "" {
		// Unique-race fallback: another request inserted the same key.
		var existing int64
		if qerr := r.db.QueryRow(r.rebind(
			`SELECT id FROM application_runs WHERE application_id = ? AND idempotency_key = ?`),
			run.ApplicationID, in.IdempotencyKey).Scan(&existing); qerr == nil {
			return existing, true, nil
		}
	}
	return id, false, err
}

// CreateApplicationRun records an already-running legacy execution row. Kept
// for callers that still execute synchronously; new code enqueues instead.
func (r *ApplicationRepository) CreateApplicationRun(run *models.ApplicationRun) (int64, error) {
	now := dbTimeArg(time.Now())
	status := run.Status
	if status == "" {
		status = models.AppRunStatusRunning
	}
	source := run.Source
	if source == "" {
		source = models.AppRunSourceDashboard
	}
	var triggeredArg any
	if run.TriggeredBy != nil {
		triggeredArg = *run.TriggeredBy
	}
	q := `INSERT INTO application_runs
		(application_id, installation_id, triggered_by, target, node_id, node_name, exec_mode, workload,
		 status, timeout_sec, source, priority, attempt, max_attempts, started_at, created_at, ended_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?, '')`
	return r.insertID(q,
		run.ApplicationID, run.InstallationID, triggeredArg, run.Target, run.NodeID, run.NodeName,
		run.ExecMode, run.Workload, status, run.TimeoutSec, source, run.Priority, run.MaxAttempts,
		now, now,
	)
}

// GetApplicationRun loads one run including its sealed environment. Callers
// must not serialise SealedEnv to clients.
func (r *ApplicationRepository) GetApplicationRun(id int64) (*models.ApplicationRun, error) {
	row := r.db.QueryRow(r.rebind(`SELECT `+applicationRunWorkerColumns+` FROM application_runs WHERE id = ?`), id)
	run, err := scanApplicationRunWithEnv(row, true)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrRunNotFound
		}
		return nil, err
	}
	if run == nil {
		return nil, ErrRunNotFound
	}
	return run, nil
}

// ClaimQueuedRuns atomically claims up to limit due queued runs for a worker.
// The conditional UPDATE (status='queued') makes the claim safe across
// multiple panel processes on every engine, without engine-specific
// SELECT FOR UPDATE syntax.
func (r *ApplicationRepository) ClaimQueuedRuns(workerID string, limit int, lease time.Duration, now time.Time) ([]models.ApplicationRun, error) {
	if limit <= 0 || limit > 100 {
		limit = 10
	}
	rows, err := r.db.Query(r.rebind(
		`SELECT id FROM application_runs
		 WHERE status = ? AND cancel_requested = 0
		   AND (available_at IS NULL OR available_at <= ?)
		 ORDER BY priority DESC, id ASC LIMIT `+strconv.Itoa(limit*4)),
		models.AppRunStatusQueued, dbTimeArg(now))
	if err != nil {
		return nil, err
	}
	candidates := make([]int64, 0, limit)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		candidates = append(candidates, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	claimed := make([]models.ApplicationRun, 0, limit)
	leaseUntil := dbTimeArg(now.Add(lease))
	started := dbTimeArg(now)
	for _, id := range candidates {
		res, uerr := r.db.Exec(r.rebind(
			`UPDATE application_runs
			 SET status = ?, worker_id = ?, lease_until = ?, started_at = ?, attempt = attempt + 1
			 WHERE id = ? AND status = ? AND cancel_requested = 0`),
			models.AppRunStatusRunning, workerID, leaseUntil, started, id, models.AppRunStatusQueued,
		)
		if uerr != nil {
			return claimed, uerr
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue
		}
		run, gerr := r.GetApplicationRun(id)
		if gerr != nil {
			return claimed, gerr
		}
		claimed = append(claimed, *run)
		if len(claimed) >= limit {
			break
		}
	}
	return claimed, nil
}

// RenewRunLease extends the worker lease for long-running executions.
func (r *ApplicationRepository) RenewRunLease(id int64, workerID string, lease time.Duration) error {
	_, err := r.db.Exec(r.rebind(
		`UPDATE application_runs SET lease_until = ? WHERE id = ? AND worker_id = ? AND status = ?`),
		dbTimeArg(time.Now().Add(lease)), id, workerID, models.AppRunStatusRunning)
	return err
}

// CompleteApplicationRun stores the final outcome of a run row and releases
// the lease.
func (r *ApplicationRepository) CompleteApplicationRun(id int64, status string, exitCode int, output, errorOutput, runErr string, nodeID int64, nodeName string) error {
	now := dbTimeArg(time.Now())
	_, err := r.db.Exec(r.rebind(
		`UPDATE application_runs SET status = ?, exit_code = ?, output = ?, error_output = ?, error = ?,
		 node_id = ?, node_name = ?, ended_at = ?, worker_id = '', lease_until = NULL WHERE id = ?`),
		status, exitCode, output, errorOutput, runErr, nodeID, nodeName, now, id,
	)
	return err
}

// RequeueRun returns a run to the queue after a retryable failure, or marks
// it terminal when attempts are exhausted. The status update is conditional
// on the worker still owning the row.
func (r *ApplicationRepository) RequeueRun(id int64, workerID, failStatus, failErr string, delay time.Duration) (retried bool, err error) {
	run, err := r.GetApplicationRun(id)
	if err != nil {
		return false, err
	}
	if run.Attempt < run.MaxAttempts && failStatus != models.AppRunStatusCancelled {
		_, err = r.db.Exec(r.rebind(
			`UPDATE application_runs SET status = ?, available_at = ?, worker_id = '', lease_until = NULL, error = ?
			 WHERE id = ? AND worker_id = ?`),
			models.AppRunStatusQueued, dbTimeArg(time.Now().Add(delay)), failErr, id, workerID)
		return err == nil, err
	}
	now := dbTimeArg(time.Now())
	_, err = r.db.Exec(r.rebind(
		`UPDATE application_runs SET status = ?, error = ?, ended_at = ?, worker_id = '', lease_until = NULL
		 WHERE id = ?`),
		failStatus, failErr, now, id)
	return false, err
}

// RecoverExpiredRuns requeues or fails runs whose worker lease expired (panel
// crash / stuck worker). Returns the number of rows touched.
func (r *ApplicationRepository) RecoverExpiredRuns(now time.Time) (int, error) {
	rows, err := r.db.Query(r.rebind(
		`SELECT id, attempt, max_attempts FROM application_runs
		 WHERE status = ? AND (lease_until IS NULL OR lease_until < ?)`),
		models.AppRunStatusRunning, dbTimeArg(now))
	if err != nil {
		return 0, err
	}
	type stuck struct {
		id                   int64
		attempt, maxAttempts int
	}
	var list []stuck
	for rows.Next() {
		var s stuck
		if err := rows.Scan(&s.id, &s.attempt, &s.maxAttempts); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	for _, s := range list {
		if s.attempt < s.maxAttempts {
			_, err = r.db.Exec(r.rebind(
				`UPDATE application_runs SET status = ?, available_at = ?, worker_id = '', lease_until = NULL,
				 error = ? WHERE id = ?`),
				models.AppRunStatusQueued, dbTimeArg(now), "worker lease expired; requeued", s.id)
		} else {
			_, err = r.db.Exec(r.rebind(
				`UPDATE application_runs SET status = ?, error = ?, ended_at = ?, worker_id = '', lease_until = NULL
				 WHERE id = ?`),
				models.AppRunStatusError, "worker lease expired; giving up after max attempts", dbTimeArg(now), s.id)
		}
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// CancelApplicationRun marks a queued run cancelled immediately, or flags a
// running run for cancellation. Returns the run (pre-cancel snapshot for a
// running run, post-cancel for a queued/terminal one) so the caller can send
// the edge cancel RPC when needed.
func (r *ApplicationRepository) CancelApplicationRun(id int64) (*models.ApplicationRun, error) {
	run, err := r.GetApplicationRun(id)
	if err != nil {
		return nil, err
	}
	switch run.Status {
	case models.AppRunStatusQueued:
		now := dbTimeArg(time.Now())
		_, err = r.db.Exec(r.rebind(
			`UPDATE application_runs SET status = ?, cancel_requested = 1, ended_at = ?, error = ?
			 WHERE id = ? AND status = ?`),
			models.AppRunStatusCancelled, now, "cancelled before execution", id, models.AppRunStatusQueued)
		if err != nil {
			return nil, err
		}
		return r.GetApplicationRun(id)
	case models.AppRunStatusRunning:
		if _, err := r.db.Exec(r.rebind(
			`UPDATE application_runs SET cancel_requested = 1 WHERE id = ? AND status = ?`),
			id, models.AppRunStatusRunning); err != nil {
			return nil, err
		}
	}
	return run, nil
}

// IsRunCancelRequested is polled by the worker while the edge call is open.
func (r *ApplicationRepository) IsRunCancelRequested(id int64) bool {
	var flag int
	if err := r.db.QueryRow(r.rebind(
		`SELECT cancel_requested FROM application_runs WHERE id = ?`), id).Scan(&flag); err != nil {
		return false
	}
	return flag != 0
}

// CancelRequestedRuns returns running runs flagged for cancellation.
func (r *ApplicationRepository) CancelRequestedRuns() ([]models.ApplicationRun, error) {
	rows, err := r.db.Query(r.rebind(
		`SELECT `+applicationRunColumns+` FROM application_runs WHERE status = ? AND cancel_requested = 1`),
		models.AppRunStatusRunning)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.ApplicationRun, 0)
	for rows.Next() {
		run, err := scanApplicationRunWithEnv(rows, false)
		if err != nil {
			return nil, err
		}
		if run != nil {
			out = append(out, *run)
		}
	}
	return out, rows.Err()
}

// ListApplicationRuns returns the most recent runs for an application.
func (r *ApplicationRepository) ListApplicationRuns(appID int64, limit int) ([]models.ApplicationRun, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	rows, err := r.db.Query(r.rebind(
		`SELECT `+applicationRunColumns+` FROM application_runs WHERE application_id = ? ORDER BY id DESC LIMIT `+strconv.Itoa(limit)),
		appID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.ApplicationRun, 0, limit)
	for rows.Next() {
		run, scanErr := scanApplicationRunWithEnv(rows, false)
		if scanErr != nil {
			return nil, scanErr
		}
		if run == nil {
			continue
		}
		out = append(out, *run)
	}
	return out, rows.Err()
}

// ListRunsFilter is the admin queue/history filter.
type ListRunsFilter struct {
	ApplicationID  int64
	InstallationID int64
	Status         string
	Limit          int
}

// ListApplicationRunsFiltered supports the run queue UI and audit views.
func (r *ApplicationRepository) ListApplicationRunsFiltered(f ListRunsFilter) ([]models.ApplicationRun, error) {
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var where []string
	var args []any
	if f.ApplicationID > 0 {
		where = append(where, "application_id = ?")
		args = append(args, f.ApplicationID)
	}
	if f.InstallationID > 0 {
		where = append(where, "installation_id = ?")
		args = append(args, f.InstallationID)
	}
	if f.Status != "" {
		where = append(where, "status = ?")
		args = append(args, f.Status)
	}
	q := `SELECT ` + applicationRunColumns + ` FROM application_runs`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY id DESC LIMIT " + strconv.Itoa(limit)
	rows, err := r.db.Query(r.rebind(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.ApplicationRun, 0, limit)
	for rows.Next() {
		run, scanErr := scanApplicationRunWithEnv(rows, false)
		if scanErr != nil {
			return nil, scanErr
		}
		if run != nil {
			out = append(out, *run)
		}
	}
	return out, rows.Err()
}
