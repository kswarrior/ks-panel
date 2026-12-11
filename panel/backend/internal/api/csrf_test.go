package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/example/kspanel/internal/auth"
)

func TestCSRFTokenBoundToSession(t *testing.T) {
	ctm := NewCSRFTokenManager()
	token := ctm.GenerateTokenFor("sess:alice")
	if !ctm.ValidateTokenFor(token, "sess:alice") {
		t.Fatal("token must validate for the session that minted it")
	}
	if ctm.ValidateTokenFor(token, "sess:bob") {
		t.Fatal("token minted for alice must not validate for bob")
	}
	if ctm.ValidateTokenFor(token, "") {
		t.Fatal("session-bound token must not validate unbound")
	}
	if ctm.ValidateToken(token) {
		t.Fatal("unbound validation must not accept a bound token")
	}
}

func TestCSRFBindingDerivation(t *testing.T) {
	mk := func(remote, cookie string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/api/themes", nil)
		r.RemoteAddr = remote
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: cookie})
		}
		return r
	}

	a := csrfBindingFor(mk("203.0.113.5:1111", "session-a"))
	b := csrfBindingFor(mk("203.0.113.5:2222", "session-a"))
	c := csrfBindingFor(mk("203.0.113.5:1111", "session-b"))
	if a != b {
		t.Fatal("same session token must produce the same binding regardless of port")
	}
	if a == c {
		t.Fatal("different session tokens must produce different bindings")
	}
	if strings.Contains(a, "session-a") {
		t.Fatal("binding must not embed the raw session token")
	}

	anon1 := csrfBindingFor(mk("198.51.100.7:1234", ""))
	anon2 := csrfBindingFor(mk("198.51.100.8:1234", ""))
	if anon1 == anon2 {
		t.Fatal("anonymous bindings must differ per client IP")
	}
}

func TestCSRFMiddlewareEnforcesBinding(t *testing.T) {
	ctm := NewCSRFTokenManager()
	handler := CSRFMiddleware(ctm)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/themes", strings.NewReader(`{}`))
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "session-a"})
	token := ctm.GenerateTokenFor(csrfBindingFor(req))

	req.Header.Set("X-CSRF-Token", token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("same-session token = %d, want 204 (%s)", rec.Code, rec.Body.String())
	}

	stolen := httptest.NewRequest(http.MethodPost, "/api/themes", strings.NewReader(`{}`))
	stolen.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "session-b"})
	stolen.Header.Set("X-CSRF-Token", token)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, stolen)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-session token = %d, want 403", rec.Code)
	}
}

func TestCSRFTokenStoreBounded(t *testing.T) {
	ctm := NewCSRFTokenManager()
	for i := 0; i < maxCSRFTokens+10; i++ {
		ctm.GenerateTokenFor(fmt.Sprintf("sess:%d", i))
	}
	ctm.mu.RLock()
	n := len(ctm.tokens)
	ctm.mu.RUnlock()
	if n > maxCSRFTokens {
		t.Fatalf("token store grew to %d, cap is %d", n, maxCSRFTokens)
	}
}
