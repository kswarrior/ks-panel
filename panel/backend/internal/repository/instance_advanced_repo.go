package repository

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	dbpkg "github.com/example/kspanel/internal/db"
	"github.com/example/kspanel/internal/models"
)

// ---------------- Instance snapshots ----------------------------------------

type SnapshotRepository struct {
	db *sql.DB
}

func NewSnapshotRepository(db *sql.DB) *SnapshotRepository {
	return &SnapshotRepository{db: db}
}

func (r *SnapshotRepository) rebind(q string) string { return dbpkg.Rebind(detectEngine(r.db), q) }

func (r *SnapshotRepository) List(instanceID int64) ([]models.InstanceSnapshot, error) {
	var n int
	if err := r.db.QueryRow(r.rebind(`SELECT COUNT(*) FROM instance_snapshots WHERE instance_id = ?`), instanceID).Scan(&n); err != nil {
		return nil, err
	}
	out := make([]models.InstanceSnapshot, 0, n)
	if n == 0 {
		return out, nil
	}
	rows, err := r.db.Query(r.rebind(`SELECT id, instance_id, name, external_ref, size_bytes, note, created_at
		FROM instance_snapshots WHERE instance_id = ? ORDER BY created_at DESC`), instanceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s models.InstanceSnapshot
		var created string
		if err := rows.Scan(&s.ID, &s.InstanceID, &s.Name, &s.ExternalRef, &s.SizeBytes, &s.Note, &created); err != nil {
			return nil, err
		}
		s.CreatedAt, _ = parseDBTime(created)
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *SnapshotRepository) Create(s models.InstanceSnapshot) (int64, error) {
	if detectEngine(r.db) == "postgres" {
		var id int64
		err := r.db.QueryRow(r.rebind(`INSERT INTO instance_snapshots (instance_id, name, external_ref, size_bytes, note)
			VALUES (?, ?, ?, ?, ?) RETURNING id`),
			s.InstanceID, s.Name, s.ExternalRef, s.SizeBytes, s.Note).Scan(&id)
		return id, err
	}
	res, err := r.db.Exec(r.rebind(`INSERT INTO instance_snapshots (instance_id, name, external_ref, size_bytes, note)
		VALUES (?, ?, ?, ?, ?)`),
		s.InstanceID, s.Name, s.ExternalRef, s.SizeBytes, s.Note)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (r *SnapshotRepository) Delete(instanceID int64, name string) error {
	res, err := r.db.Exec(r.rebind(`DELETE FROM instance_snapshots WHERE instance_id = ? AND name = ?`), instanceID, name)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("snapshot not found")
	}
	return nil
}

// ---------------- Instance audit ---------------------------------------------

type InstanceAuditRepository struct {
	db *sql.DB
}

func NewInstanceAuditRepository(db *sql.DB) *InstanceAuditRepository {
	return &InstanceAuditRepository{db: db}
}

func (r *InstanceAuditRepository) rebind(q string) string {
	return dbpkg.Rebind(detectEngine(r.db), q)
}

// AuditInput was the legacy instance_audit writer. It is intentionally gone:
// audit writes now go through ActivityRepository so the per-instance feed and
// the global Activity page share one canonical, queryable store.

// InstanceAuditFilter scopes a page of the canonical activity_logs feed.
// To is exclusive; callers that accept a calendar date should pass the next
// day at 00:00 UTC.
type InstanceAuditFilter struct {
	InstanceID      int64
	Action          string
	Actor           string
	Source          string
	IP              string
	From            time.Time
	To              time.Time
	CursorCreatedAt time.Time
	CursorID        int64
	HasCursor       bool
	Limit           int
	// MaxLimit caps Limit for this caller. The paginated UI uses 100; the
	// legacy bare-array contract allows up to 500. Zero defaults to 100.
	MaxLimit        int
	IncludeMetadata bool
	IncludeFacets   bool
}

type InstanceAuditFacets struct {
	Actions []string `json:"actions"`
	Actors  []string `json:"actors"`
	Sources []string `json:"sources"`
}

type InstanceAuditPage struct {
	Rows            []models.InstanceAuditRow `json:"rows"`
	NextCreatedAt   time.Time                 `json:"-"`
	NextID          int64                     `json:"-"`
	HasMore         bool                      `json:"has_more"`
	Total           int64                     `json:"total"`
	Facets          InstanceAuditFacets       `json:"facets"`
	CanViewMetadata bool                      `json:"can_view_metadata"`
}

// ListPage returns one keyset-paginated page of the instance's audit feed.
// activity_logs is canonical: lifecycle rows (deploy/start/stop/...) and
// page-action rows (ports/automation/snapshots/...) all live there with
// category='instance' and target_id=<instance id>.
func (r *InstanceAuditRepository) ListPage(f InstanceAuditFilter) (*InstanceAuditPage, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 25
	}
	maxLimit := f.MaxLimit
	if maxLimit <= 0 || maxLimit > 500 {
		maxLimit = 100
	}
	if limit > maxLimit {
		limit = maxLimit
	}

	baseConds := []string{"al.category = ?", "al.target_id = ?"}
	baseArgs := []any{string(models.ActivityCategoryInstance), f.InstanceID}
	if !f.From.IsZero() {
		baseConds = append(baseConds, "al.created_at >= ?")
		baseArgs = append(baseArgs, r.auditTimeArg(f.From))
	}
	if !f.To.IsZero() {
		baseConds = append(baseConds, "al.created_at < ?")
		baseArgs = append(baseArgs, r.auditTimeArg(f.To))
	}
	if f.IP != "" {
		baseConds = append(baseConds, "al.ip_address = ?")
		baseArgs = append(baseArgs, f.IP)
	}

	filterConds := append([]string{}, baseConds...)
	filterArgs := append([]any{}, baseArgs...)
	if f.Action != "" {
		filterConds = append(filterConds, "al.action = ?")
		filterArgs = append(filterArgs, f.Action)
	}
	if f.Actor != "" {
		filterConds = append(filterConds, "al.username = ?")
		filterArgs = append(filterArgs, f.Actor)
	}
	if f.Source != "" {
		filterConds = append(filterConds, "al.source = ?")
		filterArgs = append(filterArgs, f.Source)
	}

	var total int64
	countQ := `SELECT COUNT(*) FROM activity_logs al WHERE ` + strings.Join(filterConds, " AND ")
	if err := r.db.QueryRow(r.rebind(countQ), filterArgs...).Scan(&total); err != nil {
		return nil, err
	}

	pageConds := append([]string{}, filterConds...)
	pageArgs := append([]any{}, filterArgs...)
	if f.HasCursor && !f.CursorCreatedAt.IsZero() {
		pageConds = append(pageConds, "(al.created_at < ? OR (al.created_at = ? AND al.id < ?))")
		t := r.auditTimeArg(f.CursorCreatedAt)
		pageArgs = append(pageArgs, t, t, f.CursorID)
	}
	pageArgs = append(pageArgs, limit+1)

	query := `SELECT al.id, al.target_id, al.username, al.action,
		al.message, al.source, al.metadata, al.ip_address, al.user_agent, al.created_at
		FROM activity_logs al
		WHERE ` + strings.Join(pageConds, " AND ") +
		` ORDER BY al.created_at DESC, al.id DESC LIMIT ?`
	rows, err := r.db.Query(r.rebind(query), pageArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.InstanceAuditRow, 0, limit)
	for rows.Next() {
		var (
			a        models.InstanceAuditRow
			actor    sql.NullString
			action   sql.NullString
			detail   sql.NullString
			source   sql.NullString
			metadata sql.NullString
			ip       sql.NullString
			ua       sql.NullString
			created  any
		)
		if err := rows.Scan(&a.ID, &a.InstanceID, &actor, &action, &detail,
			&source, &metadata, &ip, &ua, &created); err != nil {
			return nil, err
		}
		a.Actor = actor.String
		a.Action = action.String
		a.Detail = detail.String
		a.Source = source.String
		a.CreatedAt = parseDBTimeValue(created)
		if f.IncludeMetadata {
			a.IPAddress = ip.String
			a.UserAgent = ua.String
			if metadata.Valid && json.Valid([]byte(metadata.String)) {
				a.Metadata = json.RawMessage(metadata.String)
			}
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	page := &InstanceAuditPage{
		Rows:            out,
		Total:           total,
		CanViewMetadata: f.IncludeMetadata,
		Facets:          InstanceAuditFacets{Actions: []string{}, Actors: []string{}, Sources: []string{}},
	}
	if len(out) > limit {
		page.HasMore = true
		out = out[:limit]
		page.Rows = out
		last := out[len(out)-1]
		page.NextCreatedAt = last.CreatedAt
		page.NextID = last.ID
	}

	if f.IncludeFacets {
		facets, err := r.auditFacets(baseConds, baseArgs)
		if err != nil {
			return nil, err
		}
		page.Facets = facets
	}
	return page, nil
}

func (r *InstanceAuditRepository) auditFacets(conds []string, args []any) (InstanceAuditFacets, error) {
	where := strings.Join(conds, " AND ")
	out := InstanceAuditFacets{Actions: []string{}, Actors: []string{}, Sources: []string{}}
	queries := []struct {
		dest  *[]string
		query string
	}{
		{&out.Actions, `SELECT DISTINCT al.action FROM activity_logs al WHERE ` + where + ` AND al.action <> '' ORDER BY al.action LIMIT 200`},
		{&out.Actors, `SELECT DISTINCT al.username FROM activity_logs al WHERE ` + where + ` AND al.username <> '' ORDER BY al.username LIMIT 200`},
		{&out.Sources, `SELECT DISTINCT al.source FROM activity_logs al WHERE ` + where + ` AND al.source <> '' ORDER BY al.source LIMIT 200`},
	}
	for _, q := range queries {
		rows, err := r.db.Query(r.rebind(q.query), args...)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				rows.Close()
				return out, err
			}
			*q.dest = append(*q.dest, v)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return out, err
		}
		rows.Close()
	}
	return out, nil
}

func (r *InstanceAuditRepository) auditTimeArg(t time.Time) any {
	if detectEngine(r.db) == "postgres" {
		return t.UTC()
	}
	// The .999999999 layout prints no fractional part for whole seconds and
	// trims trailing zeros otherwise, matching the DATETIME text SQLite stores
	// for both CURRENT_TIMESTAMP rows and sub-second writes.
	return t.UTC().Format("2006-01-02 15:04:05.999999999")
}

// ---------------- Live state cache ------------------------------------------

type LiveStateRepository struct {
	db *sql.DB
}

func NewLiveStateRepository(db *sql.DB) *LiveStateRepository {
	return &LiveStateRepository{db: db}
}

// Get returns the cached state for an instance, or a zero-value row when no
// row exists yet (paused first paint).
func (r *LiveStateRepository) Get(instanceID int64) (*models.InstanceLiveState, error) {
	var ls models.InstanceLiveState
	var updated string
	err := r.db.QueryRow(`SELECT instance_id, updated_at, metrics, processes, ports, info
		FROM instance_live_state WHERE instance_id = ?`, instanceID).
		Scan(&ls.InstanceID, &updated, &ls.Metrics, &ls.Processes, &ls.Ports, &ls.Info)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ls.UpdatedAt, _ = parseDBTime(updated)
	return &ls, nil
}

// Save updates the cached state. Portable UPDATE-then-INSERT so it works
// on SQLite / Postgres / MySQL (ON CONFLICT is a MySQL syntax error;
// mirrors NodeRepository.upsertHeartbeatBucket + settingsSet).
func (r *LiveStateRepository) Save(ls models.InstanceLiveState) error {
	ls.Metrics = defaultJSON(ls.Metrics, "{}")
	ls.Processes = defaultJSON(ls.Processes, "[]")
	ls.Ports = defaultJSON(ls.Ports, "[]")
	ls.Info = defaultJSON(ls.Info, "{}")
	res, err := r.db.Exec(`UPDATE instance_live_state SET updated_at = CURRENT_TIMESTAMP,
		metrics = ?, processes = ?, ports = ?, info = ?
		WHERE instance_id = ?`,
		ls.Metrics, ls.Processes, ls.Ports, ls.Info, ls.InstanceID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	_, err = r.db.Exec(`INSERT INTO instance_live_state (instance_id, updated_at, metrics, processes, ports, info)
		VALUES (?, CURRENT_TIMESTAMP, ?, ?, ?, ?)`,
		ls.InstanceID, ls.Metrics, ls.Processes, ls.Ports, ls.Info)
	if err != nil {
		if isDupKeyErr(err) {
			_, _ = r.db.Exec(`UPDATE instance_live_state SET updated_at = CURRENT_TIMESTAMP,
				metrics = ?, processes = ?, ports = ?, info = ?
				WHERE instance_id = ?`,
				ls.Metrics, ls.Processes, ls.Ports, ls.Info, ls.InstanceID)
			return nil
		}
		return err
	}
	return nil
}

func defaultJSON(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
