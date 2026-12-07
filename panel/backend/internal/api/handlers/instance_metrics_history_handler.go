package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/example/kspanel/internal/repository"
)

// MetricsHistoryHandler serves the bounded time series behind the Monitoring
// tab. It is a pure DB read (no edge dial) so a refresh paints immediately,
// and it uses the same ownership scope as the live metrics endpoint.
func MetricsHistoryHandler(w http.ResponseWriter, r *http.Request) {
	con, inst, ok := fetchGuardInstance(w, r)
	if !ok {
		return
	}
	defer con.Close()
	if !allowGuardScope(w, r, con, inst) {
		return
	}

	minutes, ok := historyWindowMinutes(r)
	if !ok {
		writeJSONStatus(w, http.StatusBadRequest, map[string]any{"error": "minutes must be a positive integer or a window like 15m, 1h, 6h, 24h"})
		return
	}
	limit := 500
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > 1000 {
		limit = 1000
	}

	repo := repository.NewMetricsHistoryRepository(con)
	retention, _ := repo.RetentionMinutes()
	since := time.Now().UTC().Add(-time.Duration(minutes) * time.Minute)
	rows, err := repo.List(inst.ID, since, limit)
	if err != nil {
		writeJSONStatus(w, http.StatusInternalServerError, map[string]any{"error": "could not read metrics history"})
		return
	}

	points := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if row.At.IsZero() {
			continue
		}
		var metrics map[string]any
		if json.Unmarshal([]byte(row.Metrics), &metrics) != nil || metrics == nil {
			continue
		}
		metrics["t"] = row.At.UnixMilli()
		points = append(points, metrics)
	}
	writeJSON(w, map[string]any{
		"points":            points,
		"window_minutes":    minutes,
		"retention_minutes": retention,
		"sample_seconds":    repository.MetricsSampleSeconds,
	})
}

func historyWindowMinutes(r *http.Request) (int, bool) {
	if raw := strings.TrimSpace(r.URL.Query().Get("minutes")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			return 0, false
		}
		return clampHistoryMinutes(n), true
	}
	if raw := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("window"))); raw != "" {
		switch raw {
		case "5m":
			return 5, true
		case "15m":
			return 15, true
		case "1h":
			return 60, true
		case "6h":
			return 360, true
		case "24h":
			return 1440, true
		case "7d":
			return 10080, true
		default:
			if strings.HasSuffix(raw, "m") {
				if n, err := strconv.Atoi(strings.TrimSuffix(raw, "m")); err == nil && n > 0 {
					return clampHistoryMinutes(n), true
				}
			}
			if strings.HasSuffix(raw, "h") {
				if n, err := strconv.Atoi(strings.TrimSuffix(raw, "h")); err == nil && n > 0 {
					return clampHistoryMinutes(n * 60), true
				}
			}
			return 0, false
		}
	}
	return 15, true
}

func clampHistoryMinutes(minutes int) int {
	if minutes < 1 {
		return 1
	}
	if minutes > 10080 {
		return 10080
	}
	return minutes
}
