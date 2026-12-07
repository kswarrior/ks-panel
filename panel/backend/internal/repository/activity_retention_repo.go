package repository

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Audit retention is owned by ActivityRepository because it reads/writes the
// same canonical activity_logs table it prunes. The value lives in the
// settings KV under a dedicated key so it survives restarts and is editable
// by admins without a new schema.
const auditRetentionKey = "audit_retention_days"

// AuditRetentionDefault keeps history forever unless an admin explicitly
// opts into pruning. Destructive defaults are never a good surprise.
const AuditRetentionDefault = 0

// MaxAuditRetentionDays bounds the setting (10 years) so a typo cannot turn
// into an accidental full-history delete.
const MaxAuditRetentionDays = 3650

func clampAuditRetentionDays(days int) int {
	if days < 0 {
		return 0
	}
	if days > MaxAuditRetentionDays {
		return MaxAuditRetentionDays
	}
	return days
}

// RetentionDays returns the configured audit retention in days. Missing or
// invalid settings fall back to 0 (keep forever).
func (r *ActivityRepository) RetentionDays() (int, error) {
	var raw string
	err := r.db.QueryRow(r.rebind(`SELECT value FROM settings WHERE key = ?`), auditRetentionKey).Scan(&raw)
	if err == sql.ErrNoRows {
		return AuditRetentionDefault, nil
	}
	if err != nil {
		return AuditRetentionDefault, err
	}
	days, convErr := strconv.Atoi(strings.TrimSpace(raw))
	if convErr != nil {
		return AuditRetentionDefault, nil
	}
	return clampAuditRetentionDays(days), nil
}

// SetRetentionDays persists the clamped retention setting.
func (r *ActivityRepository) SetRetentionDays(days int) error {
	days = clampAuditRetentionDays(days)
	raw := strconv.Itoa(days)
	res, err := r.db.Exec(r.rebind(`UPDATE settings SET value = ? WHERE key = ?`), raw, auditRetentionKey)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	if _, err := r.db.Exec(r.rebind(`INSERT INTO settings (key, value) VALUES (?, ?)`), auditRetentionKey, raw); err != nil {
		// Another connection may have inserted between UPDATE and INSERT.
		_, updateErr := r.db.Exec(r.rebind(`UPDATE settings SET value = ? WHERE key = ?`), raw, auditRetentionKey)
		if updateErr != nil {
			return err
		}
	}
	return nil
}

// PruneAudit deletes activity rows older than cutoff in bounded batches so a
// large history never holds one giant write lock. It returns the number of
// rows removed. batch <= 0 uses 5000; the cap prevents accidental unbounded
// memory use from a caller bug.
func (r *ActivityRepository) PruneAudit(cutoff time.Time, batch int) (int64, error) {
	if cutoff.IsZero() {
		return 0, nil
	}
	if batch <= 0 || batch > 20000 {
		batch = 5000
	}
	var cutoffArg any = dbTimeArg(cutoff.UTC())
	if detectEngine(r.db) == "postgres" {
		cutoffArg = cutoff.UTC()
	}

	var total int64
	for {
		ids := make([]any, 0, batch)
		rows, err := r.db.Query(r.rebind(`SELECT id FROM activity_logs WHERE created_at < ? ORDER BY created_at ASC, id ASC LIMIT ?`), cutoffArg, batch)
		if err != nil {
			return total, err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return total, err
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return total, err
		}
		rows.Close()
		if len(ids) == 0 {
			return total, nil
		}

		placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(ids)), ", ")
		res, err := r.db.Exec(r.rebind(fmt.Sprintf(`DELETE FROM activity_logs WHERE id IN (%s)`, placeholders)), ids...)
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
		if n == 0 || len(ids) < batch {
			return total, nil
		}
	}
}
