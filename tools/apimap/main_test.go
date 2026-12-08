package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"
)

const testRouter = `package api

func NewRouter() {
	r := chi.NewRouter()
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {})
	r.Group(func(r chi.Router) {
		r.Use(AuthMiddleware)
		r.Get("/api/me", handlers.MeHandler)
		r.Route("/api/users", func(r chi.Router) {
			r.With(requireUmbrellaOrAction(usersG, permissions.ActionView)).Get("/", handlers.ListUsersHandler)
			gate := requirePermission("ACCESS_ADMIN_PANEL")
			r.With(gate).Delete("/{id}", handlers.DeleteUserHandler)
		})
	})
	r.Post("/api/auth/login", handlers.LoginHandler)
}
`

func scanTestRouter(t *testing.T) ([]route, findings) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "server.go", testRouter, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	fn := findFunc(file, "NewRouter")
	if fn == nil {
		t.Fatal("NewRouter not found")
	}
	root := t.TempDir()
	s := &scanner{
		fset:      fset,
		root:      root,
		module:    "example.com/test",
		router:    filepath.Join(root, "server.go"),
		imports:   map[string]string{},
		funcCache: map[string]map[string]funcPos{},
	}
	s.walkBlock(fn.Body, &routeCtx{vars: map[string]ast.Expr{}})
	rep := buildReport(s)
	return rep.Routes, rep.Findings
}

func TestParseRoutes(t *testing.T) {
	routes, findings := scanTestRouter(t)
	if len(routes) != 5 {
		t.Fatalf("got %d routes, want 5: %+v", len(routes), routes)
	}
	want := []struct {
		method, path, scope, gate string
	}{
		{"GET", "/health", "public", ""},
		{"GET", "/api/me", "auth", ""},
		{"GET", "/api/users", "auth", "requireUmbrellaOrAction(usersG, VIEW)"},
		{"DELETE", "/api/users/{id}", "auth", "ACCESS_ADMIN_PANEL"},
		{"POST", "/api/auth/login", "public", ""},
	}
	for i, w := range want {
		r := routes[i]
		if r.Method != w.method || r.Path != w.path || r.Scope != w.scope || r.Gate != w.gate {
			t.Errorf("route %d = %+v, want method=%s path=%s scope=%s gate=%s", i, r, w.method, w.path, w.scope, w.gate)
		}
	}
	if len(findings.AuthOnly) != 1 || findings.AuthOnly[0].Path != "/api/me" {
		t.Errorf("auth-only findings = %+v", findings.AuthOnly)
	}
	if len(findings.PublicMutating) != 1 || findings.PublicMutating[0].Path != "/api/auth/login" {
		t.Errorf("public-mutating findings = %+v", findings.PublicMutating)
	}
	if len(findings.Duplicates) != 0 {
		t.Errorf("unexpected duplicates: %+v", findings.Duplicates)
	}
}

func TestNestedRoutePath(t *testing.T) {
	src := `package api
func NewRouter() {
	r.Route("/api/instances/{id}/databases", func(r chi.Router) {
		r.Route("/{db_id}/backups", func(r chi.Router) {
			r.Get("/", handlers.ListBackupsHandler)
		})
	})
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "server.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	s := &scanner{
		fset:      fset,
		root:      t.TempDir(),
		module:    "example.com/test",
		router:    filepath.Join(t.TempDir(), "server.go"),
		imports:   map[string]string{},
		funcCache: map[string]map[string]funcPos{},
	}
	s.walkBlock(findFunc(file, "NewRouter").Body, &routeCtx{vars: map[string]ast.Expr{}})
	if len(s.routes) != 1 {
		t.Fatalf("got %d routes", len(s.routes))
	}
	if got, want := s.routes[0].Path, "/api/instances/{id}/databases/{db_id}/backups"; got != want {
		t.Fatalf("path = %q, want %q", got, want)
	}
}

func TestJoinPath(t *testing.T) {
	cases := []struct{ prefix, path, want string }{
		{"/", "/health", "/health"},
		{"/api/users", "/", "/api/users"},
		{"/api/instances/{id}/databases", "/{db_id}/backups", "/api/instances/{id}/databases/{db_id}/backups"},
		{"/", "/*", "/*"},
	}
	for _, c := range cases {
		if got := joinPath(c.prefix, c.path); got != c.want {
			t.Errorf("joinPath(%q, %q) = %q, want %q", c.prefix, c.path, got, c.want)
		}
	}
}

func TestFormatGate(t *testing.T) {
	vars := map[string]ast.Expr{}
	expr, err := parser.ParseExpr(`requirePermission("ACCESS_ADMIN_PANEL")`)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := formatGate(expr, vars, 0), "ACCESS_ADMIN_PANEL"; got != want {
		t.Fatalf("gate = %q, want %q", got, want)
	}
	expr, err = parser.ParseExpr(`requireUmbrellaOrAction(usersG, permissions.ActionView)`)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := formatGate(expr, vars, 0), "requireUmbrellaOrAction(usersG, VIEW)"; got != want {
		t.Fatalf("gate = %q, want %q", got, want)
	}
}
