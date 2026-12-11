package api

import (
	"net/http"
	"strings"
)

// APIVersion is the current public API version. It is an alias, not a frozen
// snapshot: /api/v1/<path> is served by the same handler tree as /api/<path>,
// so every existing client keeps working unchanged. A future breaking change
// will introduce /api/v2 while keeping /api/v1 mapped to the compatible
// handler set (or an explicit adapter), so the unversioned routes can stay on
// the current behavior without a flag day.
const APIVersion = "1"

// APIVersionMiddleware stamps X-API-Version on every /api response and
// rewrites /api/v1/... to the canonical /api/... path before routing. The
// rewrite happens first in the chain so security telemetry, rate limiting and
// validation all observe the canonical path (no double quota, no bypass via
// the version prefix).
func APIVersionMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/api" || strings.HasPrefix(path, "/api/") {
			w.Header().Set("X-API-Version", APIVersion)
		}
		switch {
		case path == "/api/v1":
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/api"
			r2.URL.RawPath = ""
			next.ServeHTTP(w, r2)
			return
		case strings.HasPrefix(path, "/api/v1/"):
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/api" + strings.TrimPrefix(path, "/api/v1")
			r2.URL.RawPath = ""
			next.ServeHTTP(w, r2)
			return
		}
		next.ServeHTTP(w, r)
	})
}
