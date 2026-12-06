package repository

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/example/kspanel/internal/cron"
	"github.com/example/kspanel/internal/db"
	"github.com/example/kspanel/internal/models"
)

// AutomationRepository manages the per-instance scheduled task store. The
// panel is the source of truth for job specs; ksedge runs the task on each
// fire. The scheduler lives in internal/scheduler and uses ClaimDue so
// several panel/worker processes can share one database without double
// firing a due job.
type AutomationRepository struct {
	db *sql.DB
}

func NewAutomationRepository(db *sql.DB) *AutomationRepository {
	return &AutomationRepository{db: db}
}

func (r *AutomationRepository) engine() string { return detectEngine(r.db) }

// rebind makes every "?" statement portable to Postgres ($N).
func (r *AutomationRepository) rebind(q string) string { return db.Rebind(r.engine(), q) }

// insertID executes an INSERT and returns the new primary key on all
// engines (pgx has no LastInsertId, so Postgres appends RETURNING id).
func (r *AutomationRepository) insertID(q string, args ...any) (int64, error) {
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

func dbTimeArg(t time.Time) string { return t.UTC().Format("2006-01-02 15:04:05") }
func dbTimePtr(t *time.Time) interface{} {
	if t == nil || t.IsZero() {
		return nil
	}
	return dbTimeArg(*t)
}

const automationColumns = `id, instance_id, name, command, kind, payload, schedule, enabled, secret_refs,
	timeout_sec, steps, timezone, paused, max_retries, retry_delay_sec, overlap_policy,
	lock_token, lock_owner, locked_until, last_run_at, next_run_at, created_at, updated_at`

func scanAutomation(rows *sql.Rows, s *models.Automation) error {
	var id, instanceID sql.NullInt64
	var refsJSON string
	var kind, payload, stepsJSON sql.NullString
	var timezone, overlap, lockToken, lockOwner sql.NullString
	var enabled, paused, maxRetries, retryDelay sql.NullInt64
	var created, updated string
	var lastRun, nextRun, lockedUntil sql.NullString
	if err := rows.Scan(&id, &instanceID, &s.Name, &s.Command, &kind, &payload, &s.Schedule,
		&enabled, &refsJSON, &s.TimeoutSec, &stepsJSON, &timezone, &paused,
		&maxRetries, &retryDelay, &overlap, &lockToken, &lockOwner, &lockedUntil,
		&lastRun, &nextRun, &created, &updated); err != nil {
		return err
	}
	if !id.Valid || !instanceID.Valid {
		return fmt.Errorf("automation row has NULL id or instance_id")
	}
	s.ID = id.Int64
	s.InstanceID = instanceID.Int64
	s.Enabled = enabled.Valid && enabled.Int64 == 1
	s.Paused = paused.Valid && paused.Int64 == 1
	s.MaxRetries = int(maxRetries.Int64)
	s.RetryDelaySec = int(retryDelay.Int64)
	s.Timezone = timezone.String
	s.OverlapPolicy = models.NormalizeAutomationOverlap(overlap.String)
	s.LockToken = lockToken.String
	s.LockOwner = lockOwner.String
	// kind/payload are NOT NULL with defaults since migration 073, but
	// NullString keeps the scan honest on any legacy read path.
	s.Kind = models.NormalizeAutomationKind(kind.String)
	s.Payload = payload.String
	_ = json.Unmarshal([]byte(refsJSON), &s.SecretRefs)
	if s.SecretRefs == nil {
		s.SecretRefs = []string{}
	}
	if stepsJSON.Valid && stepsJSON.String != "" {
		var steps []models.AutomationStep
		if err := json.Unmarshal([]byte(stepsJSON.String), &steps); err == nil && steps != nil {
			for i := range steps {
				steps[i].Kind = models.NormalizeAutomationKind(steps[i].Kind)
				steps[i].If = models.NormalizeAutomationIf(steps[i].If)
			}
			s.Steps = steps
		}
	}
	if lastRun.Valid {
		if t, err := parseDBTime(lastRun.String); err == nil && !t.IsZero() {
			s.LastRunAt = &t
		}
	}
	if nextRun.Valid {
		if t, err := parseDBTime(nextRun.String); err == nil && !t.IsZero() {
			s.NextRunAt = &t
		}
	}
	if lockedUntil.Valid {
		if t, err := parseDBTime(lockedUntil.String); err == nil && !t.IsZero() {
			s.LockedUntil = &t
		}
	}
	s.CreatedAt, _ = parseDBTime(created)
	s.UpdatedAt, _ = parseDBTime(updated)
	return nil
}

// ListByInstance returns all automation jobs for an instance.
func (r *AutomationRepository) ListByInstance(instanceID int64) ([]models.Automation, error) {
	rows, err := r.db.Query(r.rebind(`SELECT `+automationColumns+` FROM instance_automation
		WHERE instance_id = ? ORDER BY id ASC`), instanceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.Automation, 0, 8)
	for rows.Next() {
		var s models.Automation
		if err := scanAutomation(rows, &s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Get returns one job by id.
func (r *AutomationRepository) Get(id int64) (*models.Automation, error) {
	rows, err := r.db.Query(r.rebind(`SELECT `+automationColumns+` FROM instance_automation WHERE id = ?`), id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, fmt.Errorf("automation not found")
	}
	var s models.Automation
	if err := scanAutomation(rows, &s); err != nil {
		return nil, err
	}
	return &s, rows.Err()
}

// AutomationUpsertInput is the write payload for Create/Update. Kind selects
// the execution path (shell|power|action|backup); Payload carries the power
// op, action ID or optional backup label (empty for shell jobs, whose script
// stays in Command). Steps carries the optional multi-step plan (empty =
// legacy single-shot: the top-level kind/payload/command fire once).
type AutomationUpsertInput struct {
	InstanceID    int64
	Name          string
	Command       string
	Kind          string
	Payload       string
	Schedule      string
	Enabled       bool
	SecretRefs    []string
	TimeoutSec    int
	Steps         []models.AutomationStep
	Timezone      string
	Paused        bool
	MaxRetries    int
	RetryDelaySec int
	OverlapPolicy string
}

func (in AutomationUpsertInput) refsJSON() string {
	if in.SecretRefs == nil {
		in.SecretRefs = []string{}
	}
	b, _ := json.Marshal(in.SecretRefs)
	return string(b)
}

// MaxAutomationSteps caps the steps array so a hostile/bloated payload
// can't force the executor to run hundreds of edge RPCs per fire.
const MaxAutomationSteps = 32

func (in AutomationUpsertInput) stepsJSON() string {
	if len(in.Steps) == 0 {
		return ""
	}
	steps := make([]models.AutomationStep, 0, len(in.Steps))
	for _, st := range in.Steps {
		steps = append(steps, normalizeStep(st))
	}
	b, _ := json.Marshal(steps)
	return string(b)
}

func normalizeStep(st models.AutomationStep) models.AutomationStep {
	return models.AutomationStep{
		Name:           st.Name,
		Kind:           models.NormalizeAutomationKind(st.Kind),
		Command:        st.Command,
		Payload:        st.Payload,
		If:             models.NormalizeAutomationIf(st.If),
		TimeoutSec:     st.TimeoutSec,
		DelaySec:       st.DelaySec,
		Retries:        st.Retries,
		RetryDelaySec:  st.RetryDelaySec,
		AbortOnFailure: st.AbortOnFailure,
	}
}

// ValidateSteps enforces the per-step shape: name required, kind-folded,
// power op allow-list, action-ID presence, shell command presence, timeout /
// delay / retry sanity, count cap. Mirrors the top-level per-kind rules in
// Create/Update so a multi-step job can never smuggle what a single-shot job
// forbids.
func ValidateSteps(steps []models.AutomationStep) error {
	if len(steps) > MaxAutomationSteps {
		return fmt.Errorf("too many steps (max %d)", MaxAutomationSteps)
	}
	for i := range steps {
		st := steps[i]
		n := i + 1
		if strings.TrimSpace(st.Name) == "" {
			return fmt.Errorf("step %d: name is required", n)
		}
		if len(st.Name) > 100 {
			return fmt.Errorf("step %d: name too long (max 100)", n)
		}
		kind := models.NormalizeAutomationKind(st.Kind)
		switch kind {
		case models.AutomationKindPower:
			if !models.IsAutomationPowerOp(st.Payload) {
				return fmt.Errorf("step %d: invalid power op %q (want start|stop|restart|kill)", n, st.Payload)
			}
		case models.AutomationKindAction:
			if st.Payload == "" {
				return fmt.Errorf("step %d: action id is required for action steps", n)
			}
			if len(st.Payload) > 128 {
				return fmt.Errorf("step %d: action id too long", n)
			}
		case models.AutomationKindBackup:
			if len(st.Payload) > 64 {
				return fmt.Errorf("step %d: backup label too long (max 64)", n)
			}
		default:
			if st.Command == "" {
				return fmt.Errorf("step %d: command is required for shell steps", n)
			}
			if len(st.Command) > 8000 {
				return fmt.Errorf("step %d: command too long (max 8000)", n)
			}
		}
		if st.TimeoutSec < 0 || st.TimeoutSec > 1800 {
			return fmt.Errorf("step %d: timeout must be 0-1800s (0 = inherit job timeout)", n)
		}
		if st.DelaySec < 0 || st.DelaySec > 3600 {
			return fmt.Errorf("step %d: delay must be 0-3600s", n)
		}
		if st.Retries < 0 || st.Retries > 10 {
			return fmt.Errorf("step %d: retries must be 0-10", n)
		}
		if st.RetryDelaySec < 0 || st.RetryDelaySec > 3600 {
			return fmt.Errorf("step %d: retry delay must be 0-3600s", n)
		}
	}
	return nil
}

// validateUpsertPolicy applies the shared job-level rules used by Create and
// Update. It deliberately returns plain errors (handlers add HTTP status).
func validateUpsertPolicy(in AutomationUpsertInput) error {
	kind := models.NormalizeAutomationKind(in.Kind)
	if strings.TrimSpace(in.Name) == "" {
		return fmt.Errorf("name is required")
	}
	if len(in.Name) > 100 {
		return fmt.Errorf("name too long (max 100)")
	}
	if in.Timezone != "" {
		if _, err := cron.ResolveLocation(in.Timezone); err != nil {
			return err
		}
	}
	if in.MaxRetries < 0 || in.MaxRetries > 10 {
		return fmt.Errorf("max_retries must be 0-10")
	}
	if in.RetryDelaySec < 0 || in.RetryDelaySec > 3600 {
		return fmt.Errorf("retry_delay_sec must be 0-3600")
	}
	if in.OverlapPolicy != "" && in.OverlapPolicy != models.AutomationOverlapSkip && in.OverlapPolicy != models.AutomationOverlapAllow {
		return fmt.Errorf("overlap_policy must be skip or allow")
	}
	hasSteps := len(in.Steps) > 0
	switch kind {
	case models.AutomationKindPower:
		if in.Payload == "" && !hasSteps {
			return fmt.Errorf("invalid power op %q (want start|stop|restart|kill)", in.Payload)
		}
		if in.Payload != "" && !models.IsAutomationPowerOp(in.Payload) {
			return fmt.Errorf("invalid power op %q (want start|stop|restart|kill)", in.Payload)
		}
	case models.AutomationKindAction:
		if in.Payload == "" && !hasSteps {
			return fmt.Errorf("action id is required for action jobs")
		}
		if len(in.Payload) > 128 {
			return fmt.Errorf("action id too long")
		}
	case models.AutomationKindBackup:
		if len(in.Payload) > 64 {
			return fmt.Errorf("backup label too long (max 64)")
		}
	default:
		if in.Command == "" && len(in.Steps) == 0 {
			return fmt.Errorf("command is required for shell jobs")
		}
		if len(in.Command) > 8000 {
			return fmt.Errorf("command too long (max 8000)")
		}
	}
	return ValidateSteps(in.Steps)
}

// Create inserts a new job and returns its id.
func (r *AutomationRepository) Create(in AutomationUpsertInput) (int64, error) {
	if err := validateUpsertPolicy(in); err != nil {
		return 0, err
	}
	kind := models.NormalizeAutomationKind(in.Kind)
	enabled := 0
	if in.Enabled {
		enabled = 1
	}
	paused := 0
	if in.Paused {
		paused = 1
	}
	to := in.TimeoutSec
	if to <= 0 {
		to = 300
	}
	stepsArg := in.stepsJSON()
	var stepsVal interface{}
	if stepsArg == "" {
		stepsVal = nil
	} else {
		stepsVal = stepsArg
	}
	return r.insertID(`INSERT INTO instance_automation (instance_id, name, command, kind, payload, schedule,
		enabled, secret_refs, timeout_sec, steps, timezone, paused, max_retries, retry_delay_sec, overlap_policy)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.InstanceID, strings.TrimSpace(in.Name), in.Command, kind, in.Payload, strings.TrimSpace(in.Schedule),
		enabled, in.refsJSON(), to, stepsVal, in.Timezone, paused, in.MaxRetries, in.RetryDelaySec,
		models.NormalizeAutomationOverlap(in.OverlapPolicy))
}

// Update replaces an existing job's mutable fields (same per-kind rules as
// Create). The distributed-runner lock is intentionally preserved: editing a
// job while it runs must not let a second worker start it concurrently.
func (r *AutomationRepository) Update(id int64, in AutomationUpsertInput) error {
	if err := validateUpsertPolicy(in); err != nil {
		return err
	}
	kind := models.NormalizeAutomationKind(in.Kind)
	enabled := 0
	if in.Enabled {
		enabled = 1
	}
	paused := 0
	if in.Paused {
		paused = 1
	}
	to := in.TimeoutSec
	if to <= 0 {
		to = 300
	}
	stepsArg := in.stepsJSON()
	var stepsVal interface{}
	if stepsArg == "" {
		stepsVal = nil
	} else {
		stepsVal = stepsArg
	}
	_, err := r.db.Exec(r.rebind(`UPDATE instance_automation SET name = ?, command = ?, kind = ?, payload = ?,
		schedule = ?, enabled = ?, secret_refs = ?, timeout_sec = ?, steps = ?, timezone = ?, paused = ?,
		max_retries = ?, retry_delay_sec = ?, overlap_policy = ?, next_run_at = NULL, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?`),
		strings.TrimSpace(in.Name), in.Command, kind, in.Payload, strings.TrimSpace(in.Schedule), enabled,
		in.refsJSON(), to, stepsVal, in.Timezone, paused, in.MaxRetries, in.RetryDelaySec,
		models.NormalizeAutomationOverlap(in.OverlapPolicy), id)
	return err
}

// Delete removes a job (runs cascade via the FK).
func (r *AutomationRepository) Delete(id int64) error {
	res, err := r.db.Exec(r.rebind(`DELETE FROM instance_automation WHERE id = ?`), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("automation not found")
	}
	return nil
}

// MarkRan records the time a job last fired and sets the next-due slot.
func (r *AutomationRepository) MarkRan(id int64, next time.Time) error {
	var nextVal interface{}
	if !next.IsZero() {
		nextVal = dbTimeArg(next)
	}
	_, err := r.db.Exec(r.rebind(`UPDATE instance_automation SET last_run_at = CURRENT_TIMESTAMP,
		next_run_at = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`), nextVal, id)
	return err
}

// TouchLastRun updates last_run_at without touching the cron arming (used by
// manual runs, which must not disturb the next scheduled occurrence).
func (r *AutomationRepository) TouchLastRun(id int64, at time.Time) error {
	_, err := r.db.Exec(r.rebind(`UPDATE instance_automation SET last_run_at = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`),
		dbTimeArg(at), id)
	return err
}

// Due returns jobs whose next_run_at has passed AND that are enabled,
// unpaused AND have a schedule. On-demand jobs are never auto-fired.
func (r *AutomationRepository) Due(now time.Time) ([]models.Automation, error) {
	rows, err := r.db.Query(r.rebind(`SELECT `+automationColumns+` FROM instance_automation
		WHERE enabled = 1 AND paused = 0 AND schedule != '' AND next_run_at IS NOT NULL AND next_run_at <= ?
		ORDER BY next_run_at ASC, id ASC`), dbTimeArg(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Automation
	for rows.Next() {
		var s models.Automation
		if err := scanAutomation(rows, &s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ScheduleNext sets the next due stamp for a freshly-created or rescheduled
// job based on a precomputed cron time. Zero clears the stamp.
func (r *AutomationRepository) ScheduleNext(id int64, next time.Time) error {
	_, err := r.db.Exec(r.rebind(`UPDATE instance_automation SET next_run_at = ? WHERE id = ?`),
		dbTimePtr(&next), id)
	return err
}

// NextDue computes the next cron instant for a job's schedule/timezone. A
// corrupt/non-occurring expression is parked far in the future instead of
// zero so it cannot re-fire every tick.
func NextDue(schedule, timezone string, from time.Time) time.Time {
	if strings.TrimSpace(schedule) == "" {
		return time.Time{}
	}
	n, err := cron.NextIn(schedule, timezone, from)
	if err != nil || n.IsZero() {
		return from.AddDate(100, 0, 0)
	}
	return n
}

// SetPaused flips the paused flag and optionally re-arms the next run.
// Pausing keeps the row and its last/next stamps for display; the scheduler
// ignores paused rows entirely.
func (r *AutomationRepository) SetPaused(id int64, paused bool, next *time.Time) error {
	p := 0
	if paused {
		p = 1
	}
	_, err := r.db.Exec(r.rebind(`UPDATE instance_automation SET paused = ?, next_run_at = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`),
		p, dbTimePtr(next), id)
	return err
}

// ArmMissing arms enabled, unpaused, scheduled jobs whose next_run_at is
// NULL (e.g. a job created before a panel crash, or paused then resumed
// outside the API). It is best-effort and bounded so one broken fleet cannot
// stall a tick.
func (r *AutomationRepository) ArmMissing(now time.Time) (int, error) {
	rows, err := r.db.Query(r.rebind(`SELECT id, schedule, timezone FROM instance_automation
		WHERE enabled = 1 AND paused = 0 AND schedule != '' AND next_run_at IS NULL LIMIT 500`))
	if err != nil {
		return 0, err
	}
	type row struct {
		id       int64
		schedule string
		timezone string
	}
	var todo []row
	for rows.Next() {
		var rr row
		if err := rows.Scan(&rr.id, &rr.schedule, &rr.timezone); err != nil {
			rows.Close()
			return 0, err
		}
		todo = append(todo, rr)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	armed := 0
	for _, rr := range todo {
		next := NextDue(rr.schedule, rr.timezone, now)
		if next.IsZero() {
			continue
		}
		res, err := r.db.Exec(r.rebind(`UPDATE instance_automation SET next_run_at = ?
			WHERE id = ? AND next_run_at IS NULL AND enabled = 1 AND paused = 0`), dbTimeArg(next), rr.id)
		if err != nil {
			return armed, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			armed++
		}
	}
	return armed, nil
}

// --- distributed claim / lease ---------------------------------------------

// newLockToken returns a random 32-hex-char claim token.
func newLockToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// ClaimDue atomically claims every due job for this worker. The conditional
// UPDATE is the cross-engine mutex: two workers racing on the same row can
// only get RowsAffected==1 for one of them. locked_until bounds a crashed
// worker's claim so the job becomes recoverable without operator action.
func (r *AutomationRepository) ClaimDue(now time.Time, owner string, lease time.Duration) ([]models.Automation, error) {
	due, err := r.Due(now)
	if err != nil {
		return nil, err
	}
	until := dbTimeArg(now.Add(lease))
	nowStr := dbTimeArg(now)
	claimed := make([]models.Automation, 0, len(due))
	for i := range due {
		job := due[i]
		token := newLockToken()
		res, err := r.db.Exec(r.rebind(`UPDATE instance_automation SET lock_token = ?, lock_owner = ?, locked_until = ?
			WHERE id = ? AND enabled = 1 AND paused = 0 AND schedule != '' AND next_run_at IS NOT NULL
			AND next_run_at <= ? AND (lock_token = '' OR locked_until IS NULL OR locked_until <= ?)`),
			token, owner, until, job.ID, nowStr, nowStr)
		if err != nil {
			return claimed, err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			job.LockToken = token
			job.LockOwner = owner
			u := now.Add(lease)
			job.LockedUntil = &u
			claimed = append(claimed, job)
		}
	}
	return claimed, nil
}

// ClaimJob claims one due job for this worker, but only while it is still
// due and unlocked. The scheduler calls it after acquiring a concurrency
// permit so a queued job's lease never starts ticking before it can run.
func (r *AutomationRepository) ClaimJob(jobID int64, now time.Time, owner string, lease time.Duration) (string, bool, error) {
	token := newLockToken()
	until := dbTimeArg(now.Add(lease))
	nowStr := dbTimeArg(now)
	res, err := r.db.Exec(r.rebind(`UPDATE instance_automation SET lock_token = ?, lock_owner = ?, locked_until = ?
		WHERE id = ? AND enabled = 1 AND paused = 0 AND schedule != '' AND next_run_at IS NOT NULL
		AND next_run_at <= ? AND (lock_token = '' OR locked_until IS NULL OR locked_until <= ?)`),
		token, owner, until, jobID, nowStr, nowStr)
	if err != nil {
		return "", false, err
	}
	n, _ := res.RowsAffected()
	return token, n == 1, nil
}

// TryLockJob claims one job for an on-demand run. It ignores enabled/paused
// so a paused or disabled job can still be run manually, but respects an
// unexpired lock held by another execution.
func (r *AutomationRepository) TryLockJob(jobID int64, owner string, lease time.Duration) (string, bool, error) {
	now := time.Now()
	token := newLockToken()
	res, err := r.db.Exec(r.rebind(`UPDATE instance_automation SET lock_token = ?, lock_owner = ?, locked_until = ?
		WHERE id = ? AND (lock_token = '' OR locked_until IS NULL OR locked_until <= ?)`),
		token, owner, dbTimeArg(now.Add(lease)), jobID, dbTimeArg(now))
	if err != nil {
		return "", false, err
	}
	n, _ := res.RowsAffected()
	return token, n == 1, nil
}

// RenewLock extends a claim. The token check prevents a worker whose lease
// already expired (and was re-claimed) from stealing the job back.
func (r *AutomationRepository) RenewLock(jobID int64, token string, until time.Time) error {
	if token == "" {
		return nil
	}
	_, err := r.db.Exec(r.rebind(`UPDATE instance_automation SET locked_until = ? WHERE id = ? AND lock_token = ?`),
		dbTimeArg(until), jobID, token)
	return err
}

// ReleaseLock clears a claim held by token.
func (r *AutomationRepository) ReleaseLock(jobID int64, token string) error {
	if token == "" {
		return nil
	}
	_, err := r.db.Exec(r.rebind(`UPDATE instance_automation SET lock_token = '', lock_owner = '', locked_until = NULL
		WHERE id = ? AND lock_token = ?`), jobID, token)
	return err
}

// ActiveRunExists reports whether an unexpired pending/running/retrying run
// exists for the job. New runs are created with a lease, so an orphaned row
// from a dead worker stops blocking once its lease expires.
func (r *AutomationRepository) ActiveRunExists(jobID int64, now time.Time) (bool, error) {
	var n int
	err := r.db.QueryRow(r.rebind(`SELECT COUNT(*) FROM automation_runs
		WHERE job_id = ? AND status IN (?, ?, ?) AND (lease_until IS NULL OR lease_until > ?)`),
		jobID, models.AutomationRunPending, models.AutomationRunRunning, models.AutomationRunRetrying,
		dbTimeArg(now)).Scan(&n)
	return n > 0, err
}

// --- runs -------------------------------------------------------------------

// AutomationRunInput is the write payload for RecordRun (legacy synchronous
// helper). New code should prefer CreateRun + FinishRun so a run row exists
// before execution starts.
type AutomationRunInput struct {
	JobID      int64
	InstanceID int64
	Trigger    string
	Command    string
	Stdout     string
	Stderr     string
	ExitCode   int
	DurationMS int64
	Error      string
	StartedAt  time.Time
	FinishedAt time.Time
}

// RecordRun appends a completed run row and returns its id. Kept for
// compatibility with existing callers/tests that fire and record in one go.
func (r *AutomationRepository) RecordRun(in AutomationRunInput) (int64, error) {
	finished := in.FinishedAt
	if finished.IsZero() {
		finished = time.Now()
	}
	status := models.AutomationRunSuccess
	if in.ExitCode != 0 || strings.TrimSpace(in.Error) != "" {
		status = models.AutomationRunFailed
	}
	started := in.StartedAt
	if started.IsZero() {
		started = finished
	}
	return r.insertID(`INSERT INTO automation_runs (job_id, instance_id, trigger, command, stdout, stderr,
		exit_code, duration_ms, error, started_at, finished_at, execution_id, status, attempt, max_attempts,
		worker_id, cancel_requested)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, 1, '', 0)`,
		in.JobID, in.InstanceID, in.Trigger, in.Command, in.Stdout, in.Stderr,
		in.ExitCode, in.DurationMS, in.Error, dbTimeArg(started), dbTimeArg(finished),
		NewExecutionID(), status)
}

// RunCreateInput creates a persistent run row before execution begins.
type RunCreateInput struct {
	JobID        int64
	InstanceID   int64
	Trigger      string
	Command      string
	ExecutionID  string
	Status       string
	Attempt      int
	MaxAttempts  int
	ScheduledFor *time.Time
	WorkerID     string
	LeaseUntil   *time.Time
	StartedAt    time.Time
}

// NewExecutionID returns a unique idempotency/execution key. It is generated
// before the edge call so a recovered run can be matched and never silently
// re-issued under the same scheduled occurrence.
func NewExecutionID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("exec-%d", time.Now().UnixNano())
	}
	return "exec-" + hex.EncodeToString(b)
}

// CreateRun inserts a running/pending run row and returns its id.
func (r *AutomationRepository) CreateRun(in RunCreateInput) (int64, error) {
	if in.ExecutionID == "" {
		in.ExecutionID = NewExecutionID()
	}
	status := in.Status
	if status == "" {
		status = models.AutomationRunRunning
	}
	if in.Attempt <= 0 {
		in.Attempt = 1
	}
	if in.MaxAttempts <= 0 {
		in.MaxAttempts = 1
	}
	started := in.StartedAt
	if started.IsZero() {
		started = time.Now()
	}
	return r.insertID(`INSERT INTO automation_runs (job_id, instance_id, trigger, command, stdout, stderr,
		exit_code, duration_ms, error, started_at, finished_at, execution_id, status, attempt, max_attempts,
		scheduled_for, worker_id, lease_until, cancel_requested)
		VALUES (?, ?, ?, ?, '', '', 0, 0, '', ?, NULL, ?, ?, ?, ?, ?, ?, ?, 0)`,
		in.JobID, in.InstanceID, in.Trigger, in.Command, dbTimeArg(started), in.ExecutionID, status,
		in.Attempt, in.MaxAttempts, dbTimePtr(in.ScheduledFor), in.WorkerID, dbTimePtr(in.LeaseUntil))
}

// FinishRun writes the final state + per-task results for a run.
type RunFinishInput struct {
	Status     string
	Stdout     string
	Stderr     string
	ExitCode   int
	DurationMS int64
	Error      string
	Steps      []models.AutomationTaskResult
	Attempt    int
}

func (r *AutomationRepository) FinishRun(id int64, in RunFinishInput) error {
	status := in.Status
	if status == "" {
		status = models.AutomationRunFailed
		if in.ExitCode == 0 && strings.TrimSpace(in.Error) == "" {
			status = models.AutomationRunSuccess
		}
	}
	stepsJSON := ""
	if len(in.Steps) > 0 {
		b, _ := json.Marshal(in.Steps)
		stepsJSON = string(b)
	}
	var stepsVal interface{}
	if stepsJSON == "" {
		stepsVal = nil
	} else {
		stepsVal = stepsJSON
	}
	attempt := in.Attempt
	if attempt <= 0 {
		attempt = 1
	}
	_, err := r.db.Exec(r.rebind(`UPDATE automation_runs SET status = ?, stdout = ?, stderr = ?, exit_code = ?,
		duration_ms = ?, error = ?, steps_json = ?, attempt = ?, finished_at = CURRENT_TIMESTAMP,
		lease_until = NULL WHERE id = ?`),
		status, in.Stdout, in.Stderr, in.ExitCode, in.DurationMS, in.Error, stepsVal, attempt, id)
	return err
}

// UpdateRunAttempt advances a run into the next retrying attempt.
func (r *AutomationRepository) UpdateRunAttempt(id int64, attempt int, lease time.Duration) error {
	until := time.Now().Add(lease)
	_, err := r.db.Exec(r.rebind(`UPDATE automation_runs SET status = ?, attempt = ?, lease_until = ?
		WHERE id = ?`), models.AutomationRunRetrying, attempt, dbTimeArg(until), id)
	return err
}

// TouchRunLease renews the run's crash-detection lease.
func (r *AutomationRepository) TouchRunLease(id int64, lease time.Duration) error {
	until := time.Now().Add(lease)
	_, err := r.db.Exec(r.rebind(`UPDATE automation_runs SET lease_until = ? WHERE id = ? AND finished_at IS NULL`),
		dbTimeArg(until), id)
	return err
}

// UpdateRunProgress persists the live per-task results of an active run.
func (r *AutomationRepository) UpdateRunProgress(id int64, steps []models.AutomationTaskResult) error {
	if len(steps) == 0 {
		return nil
	}
	b, err := json.Marshal(steps)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(r.rebind(`UPDATE automation_runs SET steps_json = ? WHERE id = ? AND finished_at IS NULL`),
		string(b), id)
	return err
}

// RequestCancel marks an active run cancelled-at-next-checkpoint. It returns
// true only when a pending/running/retrying row was updated.
func (r *AutomationRepository) RequestCancel(instanceID, runID int64) (bool, error) {
	res, err := r.db.Exec(r.rebind(`UPDATE automation_runs SET cancel_requested = 1
		WHERE id = ? AND instance_id = ? AND finished_at IS NULL AND status IN (?, ?, ?)`),
		runID, instanceID, models.AutomationRunPending, models.AutomationRunRunning, models.AutomationRunRetrying)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// CancelRequested reports whether a run has been asked to stop.
func (r *AutomationRepository) CancelRequested(runID int64) bool {
	var n int
	err := r.db.QueryRow(r.rebind(`SELECT cancel_requested FROM automation_runs WHERE id = ?`), runID).Scan(&n)
	return err == nil && n == 1
}

// RecoverExpired marks runs whose worker lease lapsed as failed and re-arms
// their recurring jobs at the next future occurrence (skipping the crashed
// occurrence so an action is never replayed merely because a worker died).
// It also clears expired job locks. Returns (runsRecovered, locksCleared).
func (r *AutomationRepository) RecoverExpired(now time.Time, reason string) (int, int, error) {
	rows, err := r.db.Query(r.rebind(`SELECT id, job_id, instance_id FROM automation_runs
		WHERE finished_at IS NULL AND status IN (?, ?, ?)
		AND (lease_until IS NULL OR lease_until <= ?)`),
		models.AutomationRunPending, models.AutomationRunRunning, models.AutomationRunRetrying, dbTimeArg(now))
	if err != nil {
		return 0, 0, err
	}
	type stale struct{ runID, jobID, instID int64 }
	var list []stale
	for rows.Next() {
		var s stale
		if err := rows.Scan(&s.runID, &s.jobID, &s.instID); err != nil {
			rows.Close()
			return 0, 0, err
		}
		list = append(list, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	recovered := 0
	for _, s := range list {
		_, err := r.db.Exec(r.rebind(`UPDATE automation_runs SET status = ?, error = CASE WHEN error = '' THEN ? ELSE error END,
			finished_at = CURRENT_TIMESTAMP, lease_until = NULL WHERE id = ?`),
			models.AutomationRunFailed, reason, s.runID)
		if err != nil {
			return recovered, 0, err
		}
		recovered++
		// Skip the crashed occurrence: re-arm recurring jobs at the next
		// future instant rather than leaving next_run_at in the past (which
		// would immediately fire again on the next sweep).
		if job, jerr := r.Get(s.jobID); jerr == nil && strings.TrimSpace(job.Schedule) != "" {
			_ = r.MarkRan(job.ID, NextDue(job.Schedule, job.Timezone, now))
		}
	}
	res, err := r.db.Exec(r.rebind(`UPDATE instance_automation SET lock_token = '', lock_owner = '', locked_until = NULL
		WHERE locked_until IS NOT NULL AND locked_until <= ?`), dbTimeArg(now))
	if err != nil {
		return recovered, 0, err
	}
	n, _ := res.RowsAffected()
	return recovered, int(n), nil
}

// RunFilter narrows ListRunsFiltered. Zero values are ignored.
type RunFilter struct {
	JobID   int64
	Status  string
	Trigger string
	Query   string
	From    *time.Time
	To      *time.Time
	Limit   int
	Offset  int
}

func runScanColumns() string {
	return `id, job_id, instance_id, trigger, command, COALESCE(stdout, ''), COALESCE(stderr, ''),
		exit_code, duration_ms, COALESCE(error, ''), started_at, finished_at, COALESCE(execution_id, ''),
		COALESCE(status, 'success'), COALESCE(attempt, 1), COALESCE(max_attempts, 1), scheduled_for,
		steps_json, COALESCE(worker_id, ''), lease_until, COALESCE(cancel_requested, 0)`
}

func scanRun(rows *sql.Rows) (models.AutomationRun, bool, error) {
	var run models.AutomationRun
	var id, jobID, instID, exitCode, durationMS, attempt, maxAttempts, cancelReq sql.NullInt64
	var trigger, command, stdout, stderr, errStr, started, finished sql.NullString
	var execID, status, workerID, stepsJSON, scheduledFor, leaseUntil sql.NullString
	if err := rows.Scan(&id, &jobID, &instID, &trigger, &command, &stdout, &stderr,
		&exitCode, &durationMS, &errStr, &started, &finished, &execID, &status,
		&attempt, &maxAttempts, &scheduledFor, &stepsJSON, &workerID, &leaseUntil, &cancelReq); err != nil {
		return run, false, err
	}
	// Drop the modernc phantom-NULL iteration (its `id` is NULL).
	if !id.Valid {
		return run, false, nil
	}
	run.ID = id.Int64
	run.JobID = jobID.Int64
	run.InstanceID = instID.Int64
	run.Trigger = trigger.String
	run.Command = command.String
	run.Stdout = stdout.String
	run.Stderr = stderr.String
	run.ExitCode = int(exitCode.Int64)
	run.DurationMS = durationMS.Int64
	run.Error = errStr.String
	run.ExecutionID = execID.String
	run.Status = status.String
	run.Attempt = int(attempt.Int64)
	run.MaxAttempts = int(maxAttempts.Int64)
	run.WorkerID = workerID.String
	run.CancelRequested = cancelReq.Int64 == 1
	// Rows recorded before migration 085 only exist for completed fires and
	// were stamped status='success' by the column default even when the
	// command failed. Derive the honest status for those legacy rows; new
	// runs always carry an execution_id and their real status.
	if run.ExecutionID == "" && run.Status == models.AutomationRunSuccess &&
		(run.ExitCode != 0 || strings.TrimSpace(run.Error) != "") {
		run.Status = models.AutomationRunFailed
	}
	if stepsJSON.Valid && strings.TrimSpace(stepsJSON.String) != "" {
		var steps []models.AutomationTaskResult
		if err := json.Unmarshal([]byte(stepsJSON.String), &steps); err == nil {
			run.Steps = steps
		}
	}
	if t, perr := parseDBTime(started.String); perr == nil && !t.IsZero() {
		run.StartedAt = t
	}
	if finished.Valid && finished.String != "" {
		if t, perr := parseDBTime(finished.String); perr == nil && !t.IsZero() {
			run.FinishedAt = &t
		}
	}
	if scheduledFor.Valid && scheduledFor.String != "" {
		if t, perr := parseDBTime(scheduledFor.String); perr == nil && !t.IsZero() {
			run.ScheduledFor = &t
		}
	}
	if leaseUntil.Valid && leaseUntil.String != "" {
		if t, perr := parseDBTime(leaseUntil.String); perr == nil && !t.IsZero() {
			run.LeaseUntil = &t
		}
	}
	return run, true, nil
}

func (r *AutomationRepository) queryRuns(where string, args []interface{}, orderLimit string) ([]models.AutomationRun, error) {
	q := `SELECT ` + runScanColumns() + ` FROM automation_runs ` + where + ` ` + orderLimit
	rows, err := r.db.Query(r.rebind(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.AutomationRun, 0, 16)
	for rows.Next() {
		run, ok, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, run)
		}
	}
	return out, rows.Err()
}

// ListRunsFiltered returns run history for one instance with optional
// filters. It is the single implementation behind the legacy per-instance /
// per-job list endpoints and the new search UI.
func (r *AutomationRepository) ListRunsFiltered(instanceID int64, f RunFilter) ([]models.AutomationRun, error) {
	limit := f.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	where := `WHERE instance_id = ?`
	args := []interface{}{instanceID}
	if f.JobID > 0 {
		where += ` AND job_id = ?`
		args = append(args, f.JobID)
	}
	if s := strings.TrimSpace(f.Status); s != "" {
		where += ` AND status = ?`
		args = append(args, s)
	}
	if s := strings.TrimSpace(f.Trigger); s != "" {
		where += ` AND trigger = ?`
		args = append(args, s)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		pat := "%" + q + "%"
		where += ` AND (command LIKE ? OR error LIKE ? OR execution_id LIKE ? OR stdout LIKE ?)`
		args = append(args, pat, pat, pat, pat)
	}
	if f.From != nil {
		where += ` AND started_at >= ?`
		args = append(args, dbTimeArg(*f.From))
	}
	if f.To != nil {
		where += ` AND started_at <= ?`
		args = append(args, dbTimeArg(*f.To))
	}
	args = append(args, limit, offset)
	return r.queryRuns(where, args, `ORDER BY started_at DESC, id DESC LIMIT ? OFFSET ?`)
}

// ListRunsByJob returns the most recent runs for a job.
func (r *AutomationRepository) ListRunsByJob(jobID int64, limit int) ([]models.AutomationRun, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	return r.queryRuns(`WHERE job_id = ?`, []interface{}{jobID, limit}, `ORDER BY started_at DESC, id DESC LIMIT ?`)
}

// ListRunsByInstance returns the most recent runs across all jobs of an
// instance (legacy endpoint).
func (r *AutomationRepository) ListRunsByInstance(instanceID int64, limit int) ([]models.AutomationRun, error) {
	return r.ListRunsFiltered(instanceID, RunFilter{Limit: limit})
}

// GetRun returns one run scoped to its instance.
func (r *AutomationRepository) GetRun(instanceID, runID int64) (*models.AutomationRun, error) {
	runs, err := r.queryRuns(`WHERE instance_id = ? AND id = ?`, []interface{}{instanceID, runID}, `LIMIT 1`)
	if err != nil {
		return nil, err
	}
	if len(runs) == 0 {
		return nil, fmt.Errorf("run not found")
	}
	return &runs[0], nil
}

// GetRunAnyInstance is used by the scheduler/internal callers that already
// know the run belongs to a claimed job.
func (r *AutomationRepository) GetRunAnyInstance(runID int64) (*models.AutomationRun, error) {
	runs, err := r.queryRuns(`WHERE id = ?`, []interface{}{runID}, `LIMIT 1`)
	if err != nil {
		return nil, err
	}
	if len(runs) == 0 {
		return nil, fmt.Errorf("run not found")
	}
	return &runs[0], nil
}

// AutomationRetentionDaysKey is the settings KV key for run-history
// retention. The scheduler prunes finished runs older than this many days.
const AutomationRetentionDaysKey = "automation_retention_days"

// RetentionDays returns the configured run-history retention in days
// (default 30, clamped to 1..3650).
func (r *AutomationRepository) RetentionDays() int {
	var raw string
	err := r.db.QueryRow(r.rebind(`SELECT value FROM settings WHERE key = ?`), AutomationRetentionDaysKey).Scan(&raw)
	if err != nil {
		return 30
	}
	n, perr := strconv.Atoi(strings.TrimSpace(raw))
	if perr != nil || n <= 0 {
		return 30
	}
	if n > 3650 {
		return 3650
	}
	return n
}

// SetRetentionDays persists the run-history retention setting.
func (r *AutomationRepository) SetRetentionDays(days int) error {
	if days <= 0 || days > 3650 {
		return fmt.Errorf("retention days must be 1-3650")
	}
	val := strconv.Itoa(days)
	if _, err := r.db.Exec(r.rebind(`UPDATE settings SET value = ? WHERE key = ?`), val, AutomationRetentionDaysKey); err == nil {
		var n int
		if r.db.QueryRow(r.rebind(`SELECT COUNT(*) FROM settings WHERE key = ?`), AutomationRetentionDaysKey).Scan(&n) == nil && n > 0 {
			return nil
		}
	}
	_, err := r.db.Exec(r.rebind(`INSERT INTO settings (key, value) VALUES (?, ?)`), AutomationRetentionDaysKey, val)
	return err
}

// PruneRuns deletes completed runs older than cutoff. Active runs are never
// deleted. Returns the number removed.
func (r *AutomationRepository) PruneRuns(cutoff time.Time) (int, error) {
	res, err := r.db.Exec(r.rebind(`DELETE FROM automation_runs WHERE finished_at IS NOT NULL
		AND finished_at < ? AND status NOT IN (?, ?, ?)`),
		dbTimeArg(cutoff), models.AutomationRunPending, models.AutomationRunRunning, models.AutomationRunRetrying)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// ParseRunTime parses a UI/query timestamp (RFC3339 or SQL layout).
func ParseRunTime(s string) (*time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return &t, nil
	}
	if t, err := parseDBTime(s); err == nil {
		return &t, nil
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 0 {
		t := time.Unix(n, 0).UTC()
		return &t, nil
	}
	return nil, fmt.Errorf("invalid time %q", s)
}
