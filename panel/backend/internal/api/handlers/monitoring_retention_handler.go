package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/example/kspanel/internal/permissions"
	"github.com/example/kspanel/internal/repository"
)

// MonitoringRetentionHandler reads/writes how many minutes of per-instance
// metrics history the panel keeps. 0 means keep forever. Admin-only; the
// scheduler reads the same setting and prunes in bounded batches.
func MonitoringRetentionHandler(w http.ResponseWriter, r *http.Request) {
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
	repo := repository.NewMetricsHistoryRepository(con)

	switch r.Method {
	case http.MethodGet:
		minutes, err := repo.RetentionMinutes()
		if err != nil {
			http.Error(w, "server error", http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]int{
			"monitoring_retention_minutes": minutes,
			"sample_seconds":               repository.MetricsSampleSeconds,
		})
	case http.MethodPut:
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		var body struct {
			MonitoringRetentionMinutes *int `json:"monitoring_retention_minutes"`
			Minutes                    *int `json:"minutes"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		minutes := 0
		provided := false
		if body.MonitoringRetentionMinutes != nil {
			minutes = *body.MonitoringRetentionMinutes
			provided = true
		} else if body.Minutes != nil {
			minutes = *body.Minutes
			provided = true
		} else if raw := strings.TrimSpace(r.URL.Query().Get("minutes")); raw != "" {
			if n, perr := strconv.Atoi(raw); perr == nil {
				minutes = n
				provided = true
			}
		}
		if !provided {
			http.Error(w, "monitoring_retention_minutes is required", http.StatusBadRequest)
			return
		}
		if minutes < 0 {
			minutes = 0
		}
		if err := repo.SetRetentionMinutes(minutes); err != nil {
			http.Error(w, "server error", http.StatusInternalServerError)
			return
		}
		stored, err := repo.RetentionMinutes()
		if err != nil {
			http.Error(w, "server error", http.StatusInternalServerError)
			return
		}
		writeJSON(w, map[string]int{
			"monitoring_retention_minutes": stored,
			"sample_seconds":               repository.MetricsSampleSeconds,
		})
	default:
		w.Header().Set("Allow", "GET, PUT")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
