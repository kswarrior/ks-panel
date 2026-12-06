package repository

import (
	"database/sql"
	"fmt"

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

// AuditInput is the write payload. Actor may be "" (system).
type AuditInput struct {
	InstanceID int64
	Actor      string
	Action     string
	Detail     string
}

// Append inserts one audit row.
func (r *InstanceAuditRepository) Append(in AuditInput) (int64, error) {
	res, err := r.db.Exec(`INSERT INTO instance_audit (instance_id, actor, action, detail)
		VALUES (?, ?, ?, ?)`, in.InstanceID, in.Actor, in.Action, in.Detail)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// List returns the per-instance audit feed newest-first, capped to limit.
// The feed is the UNION of instance_audit (page actions: ports, automation,
// snapshots) and the global activity_logs rows scoped to this instance
// (lifecycle: deploy/start/stop/restart/rename/reinstall/destroy/...), so the
// Activity tab shows everything that happened to the instance, not just the
// page-action subset. auditInst() writes page actions to both tables, so the
// GROUP BY collapses those duplicate rows (same actor/action/detail/second).
// activity_logs ids are offset by 1e9 so a merged row keeps a unique React
// key even when both sources contributed an id.
func (r *InstanceAuditRepository) List(instanceID int64, limit int) ([]models.InstanceAuditRow, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := r.db.Query(`SELECT MAX(id) AS id, instance_id, actor, action, detail, created_at FROM (
			SELECT id, instance_id, actor, action, detail, created_at
				FROM instance_audit WHERE instance_id = ?
			UNION ALL
			SELECT al.id + 1000000000, al.target_id, al.username, al.action, al.message, al.created_at
				FROM activity_logs al
				WHERE al.category = ? AND al.target_id = ?
		) GROUP BY instance_id, actor, action, detail, created_at
		ORDER BY created_at DESC, MAX(id) DESC LIMIT ?`,
		instanceID, string(models.ActivityCategoryInstance), instanceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.InstanceAuditRow, 0, 64)
	for rows.Next() {
		var a models.InstanceAuditRow
		var created string
		if err := rows.Scan(&a.ID, &a.InstanceID, &a.Actor, &a.Action, &a.Detail, &created); err != nil {
			return nil, err
		}
		a.CreatedAt, _ = parseDBTime(created)
		out = append(out, a)
	}
	return out, rows.Err()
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
