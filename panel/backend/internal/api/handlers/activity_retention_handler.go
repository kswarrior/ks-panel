package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/example/kspanel/internal/permissions"
	"github.com/example/kspanel/internal/repository"
)

// ActivityRetentionHandler reads/writes how many days of audit history the
// panel keeps. 0 means keep forever. Admin-only; the scheduler reads the same
// setting and prunes in bounded batches.
func ActivityRetentionHandler(w http.ResponseWriter, r *http.Request) {
	con, err := repository.OpenDB()
	if err != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer con.Close()
	if !hasPermissionKey(con, r, permissions.AccessAdminPanelKey) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	repo := repository.NewActivityRepository(con)

	switch r.Method {
	case http.MethodGet:
		days, err := repo.RetentionDays()
		if err != nil {
			http.Error(w, "server error", http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]int{"audit_retention_days": days})
	case http.MethodPut:
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		var body struct {
			AuditRetentionDays *int `json:"audit_retention_days"`
			Days               *int `json:"days"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		days := 0
		provided := false
		if body.AuditRetentionDays != nil {
			days = *body.AuditRetentionDays
			provided = true
		} else if body.Days != nil {
			days = *body.Days
			provided = true
		} else if raw := strings.TrimSpace(r.URL.Query().Get("days")); raw != "" {
			if n, perr := strconv.Atoi(raw); perr == nil {
				days = n
				provided = true
			}
		}
		if !provided {
			http.Error(w, "audit_retention_days is required", http.StatusBadRequest)
			return
		}
		if days < 0 {
			days = 0
		}
		if err := repo.SetRetentionDays(days); err != nil {
			http.Error(w, "server error", http.StatusInternalServerError)
			return
		}
		stored, err := repo.RetentionDays()
		if err != nil {
			http.Error(w, "server error", http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]int{"audit_retention_days": stored})
	default:
		w.Header().Set("Allow", "GET, PUT")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
