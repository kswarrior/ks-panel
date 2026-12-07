package repository

import (
	"database/sql"
	"encoding/json"
	"strings"

	dbpkg "github.com/example/kspanel/internal/db"
	"github.com/example/kspanel/internal/models"
)

// ActivityRepository writes + reads the panel's audit timeline. The store is
// append-only by intent: there is no Update / Delete surface, only insert +
// list (and a small helper for the Dashboard's recent-events strip).
type ActivityRepository struct {
	db *sql.DB
}

func NewActivityRepository(db *sql.DB) *ActivityRepository {
	return &ActivityRepository{db: db}
}

func (r *ActivityRepository) rebind(q string) string {
	return dbpkg.Rebind(detectEngine(r.db), q)
}

// ActivityInput is the write-time payload. All fields except Category and
// Action are optional; the Activity handler fills in user/IP/MAC from the
// request context right before calling Create.
type ActivityInput struct {
	UserID      *int64
	Username    string
	Role        string
	Category    models.ActivityCategory
	Action      string
	TargetID    *int64
	TargetLabel string
	Message     string
	IPAddress   string
	UserAgent   string
	// Source is dashboard / api / system / automation. Empty values are
	// normalized from the actor (user event → dashboard, no user → system).
	Source string
	// Metadata is a JSON object with small, non-secret structured context.
	// Empty/invalid values are stored as "{}".
	Metadata string
}

// Create appends a new audit row. Returns the assigned id so callers can
// echo it in the response if they want.
//
// modernc.org/sqlite rejects a raw Go nil as a parameter value, so the
// optional pointer fields (user_id, target_id) can't be passed through
// Exec as Go `*int64`. We handle the two optional columns by switching on
// whether they're nil — binding the integer directly when present, and
// substituting a literal SQL NULL otherwise. Username / role /
// target_label / message / ip_address / user_agent are user-controllable
// strings, so they are ALWAYS bound as ?-parameters to keep injection
// out of the picture.
func (r *ActivityRepository) Create(in ActivityInput) (int64, error) {
	var (
		q    string
		args []interface{}
	)
	source := strings.ToLower(strings.TrimSpace(in.Source))
	if source == "" {
		if in.UserID == nil {
			source = models.ActivitySourceSystem
		} else {
			source = models.ActivitySourceDashboard
		}
	}
	if len(source) > 32 {
		source = source[:32]
	}
	metadata := strings.TrimSpace(in.Metadata)
	if metadata == "" || len(metadata) > 16<<10 || !isJSONObject(metadata) {
		metadata = "{}"
	}

	q = `INSERT INTO activity_logs
		(user_id, username, role, category, action, target_id, target_label,
		 message, ip_address, user_agent, source, metadata)
		VALUES (`
	if in.UserID == nil {
		q += "NULL, "
	} else {
		q += "?, "
		args = append(args, *in.UserID)
	}
	q += "?, ?, ?, ?, " // username, role, category, action
	args = append(args, in.Username, in.Role, string(in.Category), in.Action)
	if in.TargetID == nil {
		q += "NULL, ?, ?, ?, ?, ?, ?)"
	} else {
		q += "?, ?, ?, ?, ?, ?, ?)"
		args = append(args, *in.TargetID)
	}
	args = append(args, in.TargetLabel, in.Message, in.IPAddress, in.UserAgent, source, metadata)

	if detectEngine(r.db) == "postgres" {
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

// isJSONObject reports whether raw is a JSON object. Audit metadata is a
// structured context map; arrays, scalars, and null are rejected and stored
// as "{}" so readers can render key/value pairs without type checks.
func isJSONObject(raw string) bool {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		return false
	}
	return obj != nil
}

// ListFilter scopes the List query. Default values (limit=0, empty category)
// mean "no constraint" so callers can pass a zero-value struct.
type ListFilter struct {
	Category string
	UserID   *int64
	Source   string
	// Limit caps the rows returned. 0 means "no explicit cap" but List
	// itself applies an internal max (200) to keep the page responsive.
	Limit int
}

// List returns the most recent activity rows matching the filter, newest
// first. Joins the users table for live usernames when the user_id is still
// present in the users table, falling back to the denormalised username.
func (r *ActivityRepository) List(f ListFilter) ([]models.ActivityLog, error) {
	// Build the WHERE clause incrementally so unused filters aren't bound.
	// Each append must also append a corresponding arg to `args` in the
	// same order.
	var (
		conds []string
		args  []interface{}
	)
	if f.Category != "" {
		conds = append(conds, "al.category = ?")
		args = append(args, f.Category)
	}
	if f.UserID != nil {
		conds = append(conds, "al.user_id = ?")
		args = append(args, *f.UserID)
	}
	if f.Source != "" {
		conds = append(conds, "al.source = ?")
		args = append(args, f.Source)
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	out := make([]models.ActivityLog, 0, limit)

	// COALESCE(u.username, al.username) keeps the row readable even when
	// the live users row is gone — the denormalised column takes over.
	query := `SELECT al.id, al.user_id, COALESCE(u.username, al.username), al.role,
		al.category, al.action, al.target_id, al.target_label, al.message,
		al.ip_address, al.user_agent, al.source, al.metadata, al.created_at
		FROM activity_logs al
		LEFT JOIN users u ON u.id = al.user_id` +
		where +
		` ORDER BY al.created_at DESC, al.id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := r.db.Query(r.rebind(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			l         models.ActivityLog
			uid       sql.NullInt64
			username  sql.NullString
			role      sql.NullString
			category  sql.NullString
			action    sql.NullString
			tid       sql.NullInt64
			label     sql.NullString
			message   sql.NullString
			ip        sql.NullString
			ua        sql.NullString
			source    sql.NullString
			metadata  sql.NullString
			createdAt any
		)
		if err := rows.Scan(&l.ID, &uid, &username, &role, &category, &action,
			&tid, &label, &message, &ip, &ua, &source, &metadata, &createdAt); err != nil {
			return nil, err
		}
		if uid.Valid {
			v := uid.Int64
			l.UserID = &v
		}
		if tid.Valid {
			v := tid.Int64
			l.TargetID = &v
		}
		l.Username = username.String
		l.Role = role.String
		l.Category = models.ActivityCategory(category.String)
		l.Action = action.String
		l.TargetLabel = label.String
		l.Message = message.String
		l.IPAddress = ip.String
		l.UserAgent = ua.String
		l.Source = source.String
		if metadata.Valid && json.Valid([]byte(metadata.String)) {
			l.Metadata = json.RawMessage(metadata.String)
		}
		l.CreatedAt = parseDBTimeValue(createdAt)
		out = append(out, l)
	}
	return out, rows.Err()
}

// CountByCategory returns totals per category in one query — useful for the
// Dashboard page so we don't make N round-trips. It queries the full set
// (no time filter) so the totals match the Activity page.
func (r *ActivityRepository) CountByCategory() (map[string]int64, error) {
	rows, err := r.db.Query(`SELECT category, COUNT(*) FROM activity_logs GROUP BY category`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var cat string
		var n int64
		if err := rows.Scan(&cat, &n); err != nil {
			return nil, err
		}
		out[cat] = n
	}
	return out, rows.Err()
}
