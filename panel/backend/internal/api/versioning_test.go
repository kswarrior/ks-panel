package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestAPIVersionAlias proves /api/v1/... and /api/... reach the same handler
// and that both carry X-API-Version, while non-API routes are untouched. This
// is the backward-compatibility contract for adding versioning.
func TestAPIVersionAlias(t *testing.T) {
	h := NewRouter()

	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	plain := get("/api/health")
	versioned := get("/api/v1/health")
	if plain.Code != http.StatusOK || versioned.Code != http.StatusOK {
		t.Fatalf("health status: /api/health=%d /api/v1/health=%d", plain.Code, versioned.Code)
	}
	pb, _ := io.ReadAll(plain.Body)
	vb, _ := io.ReadAll(versioned.Body)
	if string(pb) != string(vb) {
		t.Fatalf("alias response differs: %q vs %q", pb, vb)
	}
	if got := plain.Header().Get("X-API-Version"); got != APIVersion {
		t.Fatalf("/api/health X-API-Version = %q", got)
	}
	if got := versioned.Header().Get("X-API-Version"); got != APIVersion {
		t.Fatalf("/api/v1/health X-API-Version = %q", got)
	}

	// Non-API routes must not be stamped or rewritten.
	if hdr := get("/health").Header().Get("X-API-Version"); hdr != "" {
		t.Fatalf("/health unexpectedly carries X-API-Version=%q", hdr)
	}

	// A DB-backed route must dispatch through the alias (not 404/405). It may
	// fail inside the handler without a configured DB, which still proves the
	// version prefix itself is not treated as part of the route.
	me := get("/api/v1/me")
	if me.Code == http.StatusNotFound || me.Code == http.StatusMethodNotAllowed {
		t.Fatalf("/api/v1/me did not reach its handler: %d", me.Code)
	}

	// Authorization must run on the versioned path too: an unauthenticated
	// call cannot use the alias to slip past the auth middleware into an
	// admin-permission route.
	admin := get("/api/v1/security/sessions")
	if admin.Code != http.StatusUnauthorized {
		t.Fatalf("/api/v1/security/sessions unauthenticated = %d, want 401", admin.Code)
	}
}
