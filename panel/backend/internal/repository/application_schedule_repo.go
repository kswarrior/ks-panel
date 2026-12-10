package repository

import (
	"database/sql"
	"fmt"
	"strconv"
	"time"

	"github.com/example/kspanel/internal/db"
	"github.com/example/kspanel/internal/models"
)

// ApplicationScheduleRepository is the durable schedule store.
type ApplicationScheduleRepository struct {
	db *sql.DB
}

func NewApplicationScheduleRepository(db *sql.DB) *ApplicationScheduleRepository {
	return &ApplicationScheduleRepository{db: db}
}

func (r *ApplicationScheduleRepository) DB() *sql.DB { return r.db }

func (r *ApplicationScheduleRepository) engine() string { return detectEngine(r.db) }

func (r *ApplicationScheduleRepository) rebind(q string) string { return db.Rebind(r.engine(), q) }

const scheduleColumns = `id, application_id, installation_id, owner_id, name, kind, cron_expr, run_at,
	timezone, target, node_id, exec_mode, workload, enabled, overlap_policy, missed_policy,
	last_run_at, next_run_at, last_run_id, last_status, last_error, created_at, updated_at`

func scanSchedule(scanner interface{ Scan(...any) error }) (*models.ApplicationSchedule, error) {
	var s models.ApplicationSchedule
	var id, appID, installID, ownerID, nodeID, enabled, lastRunID sql.NullInt64
	var name, kind, cronExpr, timezone, target, execMode, workload sql.NullString
	var overlap, missed, lastStatus, lastErr sql.NullString
	var runAt, lastRunAt, nextRunAt, created, updated sql.NullString
	if err := scanner.Scan(&id, &appID, &installID, &ownerID, &name, &kind, &cronExpr, &runAt,
		&timezone, &target, &nodeID, &execMode, &workload, &enabled, &overlap, &missed,
		&lastRunAt, &nextRunAt, &lastRunID, &lastStatus, &lastErr, &created, &updated); err != nil {
		return nil, err
	}
	if !id.Valid {
		return nil, nil
	}
	s.ID = id.Int64
	s.ApplicationID = appID.Int64
	s.InstallationID = installID.Int64
	s.OwnerID = ownerID.Int64
	s.Name = name.String
	s.Kind = kind.String
	s.CronExpr = cronExpr.String
	s.Timezone = timezone.String
	s.Target = target.String
	s.NodeID = nodeID.Int64
	s.ExecMode = execMode.String
	s.Workload = workload.String
	s.Enabled = enabled.Int64 != 0
	s.OverlapPolicy = overlap.String
	s.MissedPolicy = missed.String
	s.LastRunID = lastRunID.Int64
	s.LastStatus = lastStatus.String
	s.LastError = lastErr.String
	if runAt.Valid {
		if t, err := parseDBTime(runAt.String); err == nil && !t.IsZero() {
			s.RunAt = &t
		}
	}
	if lastRunAt.Valid {
		if t, err := parseDBTime(lastRunAt.String); err == nil && !t.IsZero() {
			s.LastRunAt = &t
		}
	}
	if nextRunAt.Valid {
		if t, err := parseDBTime(nextRunAt.String); err == nil && !t.IsZero() {
			s.NextRunAt = &t
		}
	}
	s.CreatedAt, _ = parseSQLiteTime(created.String)
	s.UpdatedAt, _ = parseSQLiteTime(updated.String)
	return &s, nil
}

// CreateScheduleInput is the validated schedule write.
type CreateScheduleInput struct {
	ApplicationID  int64
	InstallationID int64
	OwnerID        int64
	Name           string
	Kind           string
	CronExpr       string
	RunAt          *time.Time
	Timezone       string
	Target         string
	NodeID         int64
	ExecMode       string
	Workload       string
	Enabled        bool
	OverlapPolicy  string
	MissedPolicy   string
	NextRunAt      *time.Time
}

func (r *ApplicationScheduleRepository) CreateSchedule(in CreateScheduleInput) (*models.ApplicationSchedule, error) {
	if in.ApplicationID <= 0 || in.OwnerID <= 0 {
		return nil, fmt.Errorf("application and owner are required")
	}
	if in.Name == "" {
		return nil, fmt.Errorf("schedule name is required")
	}
	enabled := 0
	if in.Enabled {
		enabled = 1
	}
	now := dbTimeArg(time.Now())
	runAtArg := dbTimePtr(in.RunAt)
	nextArg := dbTimePtr(in.NextRunAt)
	var id int64
	var err error
	if r.engine() == "postgres" {
		err = r.db.QueryRow(r.rebind(
			`INSERT INTO application_schedules
			 (application_id, installation_id, owner_id, name, kind, cron_expr, run_at, timezone,
			  target, node_id, exec_mode, workload, enabled, overlap_policy, missed_policy,
			  next_run_at, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`),
			in.ApplicationID, in.InstallationID, in.OwnerID, in.Name, in.Kind, in.CronExpr, runAtArg,
			in.Timezone, in.Target, in.NodeID, in.ExecMode, in.Workload, enabled,
			in.OverlapPolicy, in.MissedPolicy, nextArg, now, now,
		).Scan(&id)
	} else {
		var res sql.Result
		res, err = r.db.Exec(r.rebind(
			`INSERT INTO application_schedules
			 (application_id, installation_id, owner_id, name, kind, cron_expr, run_at, timezone,
			  target, node_id, exec_mode, workload, enabled, overlap_policy, missed_policy,
			  next_run_at, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`),
			in.ApplicationID, in.InstallationID, in.OwnerID, in.Name, in.Kind, in.CronExpr, runAtArg,
			in.Timezone, in.Target, in.NodeID, in.ExecMode, in.Workload, enabled,
			in.OverlapPolicy, in.MissedPolicy, nextArg, now, now,
		)
		if err == nil {
			id, err = res.LastInsertId()
		}
	}
	if err != nil {
		return nil, err
	}
	return r.GetSchedule(id)
}

func (r *ApplicationScheduleRepository) GetSchedule(id int64) (*models.ApplicationSchedule, error) {
	row := r.db.QueryRow(r.rebind(`SELECT `+scheduleColumns+` FROM application_schedules WHERE id = ?`), id)
	s, err := scanSchedule(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("schedule not found")
		}
		return nil, err
	}
	if s == nil {
		return nil, fmt.Errorf("schedule not found")
	}
	return s, nil
}

func (r *ApplicationScheduleRepository) ListSchedules(appID, ownerID int64) ([]models.ApplicationSchedule, error) {
	q := `SELECT ` + scheduleColumns + ` FROM application_schedules`
	var where []string
	var args []any
	if appID > 0 {
		where = append(where, "application_id = ?")
		args = append(args, appID)
	}
	if ownerID > 0 {
		where = append(where, "owner_id = ?")
		args = append(args, ownerID)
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
	out := make([]models.ApplicationSchedule, 0)
	for rows.Next() {
		s, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		if s != nil {
			out = append(out, *s)
		}
	}
	return out, rows.Err()
}

// DueSchedules returns enabled schedules whose next_run_at is due.
func (r *ApplicationScheduleRepository) DueSchedules(now time.Time, limit int) ([]models.ApplicationSchedule, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.db.Query(r.rebind(
		`SELECT `+scheduleColumns+` FROM application_schedules
		 WHERE enabled = 1 AND next_run_at IS NOT NULL AND next_run_at <= ?
		 ORDER BY next_run_at ASC LIMIT `+strconv.Itoa(limit)), dbTimeArg(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.ApplicationSchedule, 0)
	for rows.Next() {
		s, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		if s != nil {
			out = append(out, *s)
		}
	}
	return out, rows.Err()
}

// UpdateScheduleInput replaces the editable definition (all fields).
type UpdateScheduleInput struct {
	Name          string
	Kind          string
	CronExpr      string
	RunAt         *time.Time
	Timezone      string
	Target        string
	NodeID        int64
	ExecMode      string
	Workload      string
	Enabled       bool
	OverlapPolicy string
	MissedPolicy  string
	NextRunAt     *time.Time
}

func (r *ApplicationScheduleRepository) UpdateSchedule(id int64, in UpdateScheduleInput) (*models.ApplicationSchedule, error) {
	enabled := 0
	if in.Enabled {
		enabled = 1
	}
	now := dbTimeArg(time.Now())
	res, err := r.db.Exec(r.rebind(
		`UPDATE application_schedules SET name = ?, kind = ?, cron_expr = ?, run_at = ?, timezone = ?,
		 target = ?, node_id = ?, exec_mode = ?, workload = ?, enabled = ?, overlap_policy = ?,
		 missed_policy = ?, next_run_at = ?, updated_at = ? WHERE id = ?`),
		in.Name, in.Kind, in.CronExpr, dbTimePtr(in.RunAt), in.Timezone,
		in.Target, in.NodeID, in.ExecMode, in.Workload, enabled, in.OverlapPolicy,
		in.MissedPolicy, dbTimePtr(in.NextRunAt), now, id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, fmt.Errorf("schedule not found")
	}
	return r.GetSchedule(id)
}

// UpdateScheduleRun records the outcome and advances next_run_at.
func (r *ApplicationScheduleRepository) UpdateScheduleRun(id, runID int64, status, lastErr string, lastRunAt, nextRunAt *time.Time) error {
	now := dbTimeArg(time.Now())
	_, err := r.db.Exec(r.rebind(
		`UPDATE application_schedules SET last_run_id = ?, last_status = ?, last_error = ?,
		 last_run_at = ?, next_run_at = ?, updated_at = ? WHERE id = ?`),
		runID, status, lastErr, dbTimePtr(lastRunAt), dbTimePtr(nextRunAt), now, id)
	return err
}

func (r *ApplicationScheduleRepository) SetScheduleEnabled(id int64, enabled bool) error {
	flag := 0
	if enabled {
		flag = 1
	}
	_, err := r.db.Exec(r.rebind(
		`UPDATE application_schedules SET enabled = ?, updated_at = ? WHERE id = ?`),
		flag, dbTimeArg(time.Now()), id)
	return err
}

func (r *ApplicationScheduleRepository) DeleteSchedule(id int64) error {
	res, err := r.db.Exec(r.rebind(`DELETE FROM application_schedules WHERE id = ?`), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("schedule not found")
	}
	return nil
}

// HasActiveRun reports whether the application/installation already has a
// queued or running run, for the schedule overlap policy.
func (r *ApplicationScheduleRepository) HasActiveRun(appID, installationID int64) (bool, error) {
	q := `SELECT COUNT(*) FROM application_runs WHERE status IN ('queued','running') AND application_id = ?`
	args := []any{appID}
	if installationID > 0 {
		q += " AND installation_id = ?"
		args = append(args, installationID)
	}
	var n int
	err := r.db.QueryRow(r.rebind(q), args...).Scan(&n)
	return n > 0, err
}
