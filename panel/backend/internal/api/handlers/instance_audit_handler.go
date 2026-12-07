package handlers

import (
	"encoding/base64"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/example/kspanel/internal/models"
	"github.com/example/kspanel/internal/permissions"
	"github.com/example/kspanel/internal/repository"
	"github.com/go-chi/chi/v5"
)

// ListInstanceAuditHandler serves the per-instance Activity tab and the
// custom Home/Audit instance pages. The legacy bare-array response is kept
// for custom pages; the native UI opts into the paginated envelope with
// format=page (or by sending any new filter).
func ListInstanceAuditHandler(w http.ResponseWriter, r *http.Request) {
	// The audit feed backs the native Activity tab (gated by
	// instance_controls.show_activity_tab, allow-all default) and is also
	// used by custom Home/Audit pages (slugs ".", "home", "audit").
	if !guardActivityPage(w, r) {
		return
	}
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "invalid instance id", http.StatusBadRequest)
		return
	}

	q := r.URL.Query()
	pageMode := q.Get("format") == "page" || q.Get("cursor") != "" ||
		q.Get("action") != "" || q.Get("actor") != "" || q.Get("source") != "" ||
		q.Get("from") != "" || q.Get("to") != "" || q.Get("ip") != ""

	limit := 25
	if !pageMode {
		limit = 100
	}
	legacyLimit := 100
	if v := q.Get("limit"); v != "" {
		if n, perr := strconv.Atoi(v); perr == nil && n > 0 {
			legacyLimit = n
			if legacyLimit > 500 {
				legacyLimit = 500
			}
			limit = legacyLimit
			if pageMode && limit > 100 {
				limit = 100
			}
		}
	}

	filter := repository.InstanceAuditFilter{InstanceID: id, Limit: limit}
	filter.Action = strings.TrimSpace(q.Get("action"))
	filter.Actor = strings.TrimSpace(q.Get("actor"))
	filter.Source = strings.TrimSpace(q.Get("source"))
	filter.IP = strings.TrimSpace(q.Get("ip"))

	if v := q.Get("from"); v != "" {
		t, perr := parseAuditBound(v, false)
		if perr != nil {
			http.Error(w, "invalid from date", http.StatusBadRequest)
			return
		}
		filter.From = t
	}
	if v := q.Get("to"); v != "" {
		t, perr := parseAuditBound(v, true)
		if perr != nil {
			http.Error(w, "invalid to date", http.StatusBadRequest)
			return
		}
		filter.To = t
	}
	if !filter.From.IsZero() && !filter.To.IsZero() && !filter.From.Before(filter.To) {
		http.Error(w, "from must be before to", http.StatusBadRequest)
		return
	}
	if filter.IP != "" {
		ip := net.ParseIP(filter.IP)
		if ip == nil {
			http.Error(w, "invalid ip filter", http.StatusBadRequest)
			return
		}
		filter.IP = ip.String()
	}
	if v := q.Get("cursor"); v != "" {
		created, cursorID, perr := decodeAuditCursor(v)
		if perr != nil {
			http.Error(w, "invalid cursor", http.StatusBadRequest)
			return
		}
		filter.CursorCreatedAt = created
		filter.CursorID = cursorID
		filter.HasCursor = true
	}

	con, err := repository.OpenDB()
	if err != nil {
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	defer con.Close()

	canViewMetadata := hasPermissionKey(con, r, permissions.AuditViewMetadataKey)
	filter.IncludeMetadata = canViewMetadata
	filter.IncludeFacets = pageMode
	repo := repository.NewInstanceAuditRepository(con)
	page, err := repo.ListPage(filter)
	if err != nil {
		log.Println("ListInstanceAudit error:", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}
	if !pageMode {
		writeJSON(w, page.Rows)
		return
	}
	page.CanViewMetadata = canViewMetadata
	next := ""
	if page.HasMore {
		next = encodeAuditCursor(page.NextCreatedAt, page.NextID)
	}
	writeJSON(w, struct {
		Rows            []models.InstanceAuditRow      `json:"rows"`
		NextCursor      string                         `json:"next_cursor,omitempty"`
		HasMore         bool                           `json:"has_more"`
		Total           int64                          `json:"total"`
		Facets          repository.InstanceAuditFacets `json:"facets"`
		CanViewMetadata bool                           `json:"can_view_metadata"`
	}{
		Rows: page.Rows, NextCursor: next, HasMore: page.HasMore,
		Total: page.Total, Facets: page.Facets, CanViewMetadata: canViewMetadata,
	})
}

// parseAuditBound accepts YYYY-MM-DD (calendar date) or RFC3339. Date-only
// "to" bounds are made exclusive at the next midnight so the whole day is
// included; RFC3339 to-bounds are inclusive to the second.
func parseAuditBound(v string, end bool) (time.Time, error) {
	v = strings.TrimSpace(v)
	if len(v) == len("2006-01-02") {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			return time.Time{}, err
		}
		if end {
			t = t.Add(24 * time.Hour)
		}
		return t.UTC(), nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, err
	}
	t = t.UTC()
	if end {
		t = t.Add(time.Nanosecond)
	}
	return t, nil
}

func encodeAuditCursor(created time.Time, id int64) string {
	raw := created.UTC().Format(time.RFC3339Nano) + "|" + strconv.FormatInt(id, 10)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeAuditCursor(v string) (time.Time, int64, error) {
	raw, err := base64.RawURLEncoding.DecodeString(v)
	if err != nil {
		return time.Time{}, 0, err
	}
	parts := strings.SplitN(string(raw), "|", 2)
	if len(parts) != 2 {
		return time.Time{}, 0, strconv.ErrSyntax
	}
	t, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return time.Time{}, 0, err
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || id < 0 {
		return time.Time{}, 0, strconv.ErrSyntax
	}
	return t.UTC(), id, nil
}
