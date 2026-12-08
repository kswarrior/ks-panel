//! apimap — a small, dependency-free API route mapper for the KS Panel backend.
//!
//! It parses `panel/backend/internal/api/server.go` with go/ast and emits every
//! chi route with its HTTP method, full path, handler, resolved handler source
//! file/line, authentication scope, permission gate and registration line.
//! It also reports review findings: auth-only routes, public mutating routes
//! and duplicate method+path registrations.

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type route struct {
	Method     string `json:"method"`
	Path       string `json:"path"`
	Handler    string `json:"handler"`
	Source     string `json:"source"`
	SourceLine int    `json:"source_line"`
	Scope      string `json:"scope"`
	Gate       string `json:"gate"`
	Line       int    `json:"line"`
}

type finding struct {
	Method  string `json:"method"`
	Path    string `json:"path"`
	Handler string `json:"handler"`
	Detail  string `json:"detail"`
	Line    int    `json:"line"`
}

type findings struct {
	AuthOnly       []finding `json:"auth_only"`
	PublicMutating []finding `json:"public_mutating"`
	Duplicates     []finding `json:"duplicates"`
}

func (f findings) total() int {
	return len(f.AuthOnly) + len(f.PublicMutating) + len(f.Duplicates)
}

type report struct {
	Source     string   `json:"source"`
	RouteCount int      `json:"route_count"`
	Public     int      `json:"public"`
	Auth       int      `json:"auth"`
	Routes     []route  `json:"routes"`
	Findings   findings `json:"findings"`
}

type options struct {
	root   string
	router string
	format string
	out    string
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "apimap:", err)
		os.Exit(1)
	}
}

func run() error {
	opts, err := parseFlags()
	if err != nil {
		return err
	}
	root, err := discoverRoot(opts.root)
	if err != nil {
		return err
	}
	module, err := readModule(root)
	if err != nil {
		return err
	}
	router := opts.router
	if router == "" {
		router = filepath.Join(root, "panel/backend/internal/api/server.go")
	} else if !filepath.IsAbs(router) {
		router = filepath.Join(root, router)
	}

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, router, nil, 0)
	if err != nil {
		return fmt.Errorf("parse %s: %w", router, err)
	}
	imports := importAliases(file)
	fn := findFunc(file, "NewRouter")
	if fn == nil {
		return fmt.Errorf("NewRouter not found in %s", router)
	}

	s := &scanner{
		fset:      fset,
		root:      root,
		module:    module,
		router:    router,
		imports:   imports,
		funcCache: map[string]map[string]funcPos{},
	}
	ctx := &routeCtx{vars: map[string]ast.Expr{}}
	s.walkBlock(fn.Body, ctx)

	if len(s.routes) == 0 {
		return fmt.Errorf("no routes found in NewRouter")
	}
	rep := buildReport(s)
	rel, err := filepath.Rel(root, router)
	if err != nil {
		rel = router
	}
	rep.Source = filepath.ToSlash(rel)
	for i := range rep.Routes {
		rep.Routes[i].Path = normalizePath(rep.Routes[i].Path)
	}

	output, err := render(rep, opts.format)
	if err != nil {
		return err
	}
	if opts.out != "" {
		if err := os.WriteFile(opts.out, []byte(output), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", opts.out, err)
		}
		return nil
	}
	fmt.Print(output)
	return nil
}

func parseFlags() (options, error) {
	var opts options
	fs := flag.NewFlagSet("apimap", flag.ContinueOnError)
	fs.StringVar(&opts.root, "root", "", "repo root (default: search parent directories)")
	fs.StringVar(&opts.router, "router", "", "router file (default: panel/backend/internal/api/server.go)")
	fs.StringVar(&opts.format, "format", "md", "output format: md | json | tsv")
	fs.StringVar(&opts.out, "out", "", "write output to a file instead of stdout")
	if err := fs.Parse(os.Args[1:]); err != nil {
		return opts, err
	}
	switch opts.format {
	case "md", "markdown", "json", "tsv":
	default:
		return opts, fmt.Errorf("unknown format %q (use md|json|tsv)", opts.format)
	}
	return opts, nil
}

func discoverRoot(explicit string) (string, error) {
	check := func(p string) bool {
		_, err := os.Stat(filepath.Join(p, "panel/backend/internal/api/server.go"))
		return err == nil
	}
	if explicit != "" {
		if check(explicit) {
			return filepath.Abs(explicit)
		}
		return "", fmt.Errorf("%s does not contain panel/backend/internal/api/server.go", explicit)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for dir := cwd; ; dir = filepath.Dir(dir) {
		if check(dir) {
			return dir, nil
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	return "", fmt.Errorf("could not find repo root (pass --root <repo>)")
}

func readModule(root string) (string, error) {
	path := filepath.Join(root, "panel/backend/go.mod")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module ")), nil
		}
	}
	return "", fmt.Errorf("no module line in %s", path)
}

func findFunc(file *ast.File, name string) *ast.FuncDecl {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Name.Name == name && fn.Body != nil {
			return fn
		}
	}
	return nil
}

func importAliases(file *ast.File) map[string]string {
	out := make(map[string]string, len(file.Imports))
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		alias := filepath.Base(path)
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		if alias == "_" || alias == "." {
			continue
		}
		out[alias] = path
	}
	return out
}

// ---------------------------------------------------------------------------
// Route scanning
// ---------------------------------------------------------------------------

type routeCtx struct {
	prefix string
	auth   bool
	gate   []string
	vars   map[string]ast.Expr
}

type funcPos struct {
	file string
	line int
}

type scanner struct {
	fset      *token.FileSet
	root      string
	module    string
	router    string
	imports   map[string]string
	funcCache map[string]map[string]funcPos
	routes    []route
}

func (s *scanner) walkBlock(block *ast.BlockStmt, ctx *routeCtx) {
	for _, stmt := range block.List {
		switch st := stmt.(type) {
		case *ast.AssignStmt:
			if st.Tok != token.DEFINE || len(st.Lhs) != len(st.Rhs) {
				continue
			}
			for i, lhs := range st.Lhs {
				if id, ok := lhs.(*ast.Ident); ok && isGateExpr(st.Rhs[i]) {
					ctx.vars[id.Name] = st.Rhs[i]
				}
			}
		case *ast.DeclStmt:
			gen, ok := st.Decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.VAR {
				continue
			}
			for _, spec := range gen.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range vs.Names {
					if i < len(vs.Values) && isGateExpr(vs.Values[i]) {
						ctx.vars[name.Name] = vs.Values[i]
					}
				}
			}
		case *ast.ExprStmt:
			s.walkCall(st.X, ctx)
		case *ast.LabeledStmt:
			if es, ok := st.Stmt.(*ast.ExprStmt); ok {
				s.walkCall(es.X, ctx)
			}
		}
	}
}

func (s *scanner) walkCall(expr ast.Expr, ctx *routeCtx) {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	method := sel.Sel.Name
	base, withArgs := unwrapWith(sel.X)
	if _, ok := base.(*ast.Ident); !ok {
		return
	}
	line := s.line(sel.Sel.Pos())

	switch method {
	case "Group":
		if len(call.Args) < 1 {
			return
		}
		body, ok := call.Args[0].(*ast.FuncLit)
		if !ok {
			return
		}
		s.walkBlock(body.Body, cloneCtx(ctx, ctx.prefix))
	case "Route":
		if len(call.Args) < 2 {
			return
		}
		path, ok := stringLit(call.Args[0])
		if !ok {
			return
		}
		body, ok := call.Args[1].(*ast.FuncLit)
		if !ok {
			return
		}
		child := cloneCtx(ctx, joinPath(ctx.prefix, path))
		s.walkBlock(body.Body, child)
	case "Use":
		for _, arg := range call.Args {
			if isAuthMiddleware(arg) {
				ctx.auth = true
			}
		}
	case "Get", "Post", "Put", "Delete", "Patch", "Head", "Options", "Trace", "Connect":
		s.recordRoute(strings.ToUpper(method), call, base, withArgs, ctx, line)
	case "Handle", "HandleFunc", "Mount":
		s.recordRoute("ANY", call, base, withArgs, ctx, line)
	case "Method":
		if len(call.Args) < 3 {
			return
		}
		verb, ok := stringLit(call.Args[0])
		if !ok {
			return
		}
		rest := &ast.CallExpr{Fun: sel, Args: call.Args[1:]}
		s.recordRoute(strings.ToUpper(verb), rest, base, withArgs, ctx, line)
	}
}

func (s *scanner) recordRoute(method string, call *ast.CallExpr, base ast.Expr, withArgs []ast.Expr, ctx *routeCtx, line int) {
	_ = base
	if len(call.Args) < 2 {
		return
	}
	path, ok := stringLit(call.Args[0])
	if !ok {
		return
	}
	handler := call.Args[1]
	full := joinPath(ctx.prefix, path)

	gates := append([]string{}, ctx.gate...)
	for _, g := range withArgs {
		gates = append(gates, formatGate(g, ctx.vars, 0))
	}
	gate := strings.Join(gates, " + ")

	ref := describeHandler(handler)
	handlerName := ref.String()
	source, sourceLine := s.resolveHandler(ref, line)
	if source == "" {
		handlerName = "inline"
		source = s.relPath(s.router)
		sourceLine = line
	}

	s.routes = append(s.routes, route{
		Method:     method,
		Path:       full,
		Handler:    handlerName,
		Source:     source,
		SourceLine: sourceLine,
		Scope:      scopeName(ctx.auth),
		Gate:       gate,
		Line:       line,
	})
}

func scopeName(auth bool) string {
	if auth {
		return "auth"
	}
	return "public"
}

func cloneCtx(ctx *routeCtx, prefix string) *routeCtx {
	vars := make(map[string]ast.Expr, len(ctx.vars))
	for k, v := range ctx.vars {
		vars[k] = v
	}
	gate := append([]string{}, ctx.gate...)
	return &routeCtx{prefix: prefix, auth: ctx.auth, gate: gate, vars: vars}
}

func unwrapWith(expr ast.Expr) (ast.Expr, []ast.Expr) {
	var args []ast.Expr
	for {
		call, ok := expr.(*ast.CallExpr)
		if !ok {
			return expr, args
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "With" {
			return expr, args
		}
		args = append(append([]ast.Expr{}, call.Args...), args...)
		expr = sel.X
	}
}

func isGateExpr(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.CallExpr:
		return true
	case *ast.ParenExpr:
		return isGateExpr(e.X)
	case *ast.Ident:
		return true
	}
	return false
}

func isAuthMiddleware(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name == "AuthMiddleware"
	case *ast.SelectorExpr:
		return e.Sel.Name == "AuthMiddleware"
	}
	return false
}

func stringLit(expr ast.Expr) (string, bool) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	return value, true
}

// ---------------------------------------------------------------------------
// Handlers
// ---------------------------------------------------------------------------

type handlerRef struct {
	display string
	alias   string
	name    string
	inline  bool
}

func (r handlerRef) String() string {
	if r.inline {
		return "inline"
	}
	if r.display != "" {
		return r.display
	}
	return r.name
}

func describeHandler(expr ast.Expr) handlerRef {
	switch e := expr.(type) {
	case *ast.FuncLit:
		return handlerRef{inline: true}
	case *ast.Ident:
		return handlerRef{display: e.Name, name: e.Name}
	case *ast.SelectorExpr:
		alias, ok := e.X.(*ast.Ident)
		if !ok {
			return handlerRef{inline: true}
		}
		display := e.Sel.Name
		if alias.Name != "handlers" {
			display = alias.Name + "." + e.Sel.Name
		}
		return handlerRef{display: display, alias: alias.Name, name: e.Sel.Name}
	case *ast.CallExpr:
		inner := describeHandler(e.Fun)
		if inner.inline {
			return inner
		}
		if inner.display != "" && !strings.Contains(inner.display, ".") {
			inner.display = inner.display
		}
		return inner
	}
	return handlerRef{inline: true}
}

func (s *scanner) resolveHandler(ref handlerRef, routeLine int) (string, int) {
	if ref.inline || ref.name == "" {
		return s.relPath(s.router), routeLine
	}
	var dir string
	if ref.alias == "" {
		dir = filepath.Dir(s.router)
	} else {
		dir = s.packageDir(ref.alias)
	}
	if dir == "" {
		return "", 0
	}
	pos, ok := s.lookupFunc(dir, ref.name)
	if !ok {
		if ref.alias == "" {
			return s.relPath(s.router), routeLine
		}
		return "", 0
	}
	return s.relPath(pos.file), pos.line
}

func (s *scanner) packageDir(alias string) string {
	importPath, ok := s.imports[alias]
	if !ok {
		return ""
	}
	if importPath == s.module {
		return filepath.Join(s.root, "panel/backend")
	}
	prefix := s.module + "/"
	if strings.HasPrefix(importPath, prefix) {
		return filepath.Join(s.root, "panel/backend", strings.TrimPrefix(importPath, prefix))
	}
	return ""
}

func (s *scanner) lookupFunc(dir, name string) (funcPos, bool) {
	cache, ok := s.funcCache[dir]
	if !ok {
		cache = make(map[string]funcPos)
		entries, err := os.ReadDir(dir)
		if err == nil {
			for _, entry := range entries {
				if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") ||
					strings.HasSuffix(entry.Name(), "_test.go") {
					continue
				}
				path := filepath.Join(dir, entry.Name())
				file, err := parser.ParseFile(s.fset, path, nil, 0)
				if err != nil {
					continue
				}
				for _, decl := range file.Decls {
					fn, ok := decl.(*ast.FuncDecl)
					if !ok || fn.Recv != nil || fn.Name == nil {
						continue
					}
					pos := s.fset.Position(fn.Name.Pos())
					cache[fn.Name.Name] = funcPos{file: path, line: pos.Line}
				}
			}
		}
		s.funcCache[dir] = cache
	}
	pos, ok := cache[name]
	return pos, ok
}

func (s *scanner) relPath(path string) string {
	rel, err := filepath.Rel(s.root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}

func (s *scanner) line(pos token.Pos) int {
	return s.fset.Position(pos).Line
}

// ---------------------------------------------------------------------------
// Gates
// ---------------------------------------------------------------------------

func formatGate(expr ast.Expr, vars map[string]ast.Expr, depth int) string {
	if depth > 6 {
		return "<expr>"
	}
	switch e := expr.(type) {
	case *ast.Ident:
		if resolved, ok := vars[e.Name]; ok {
			return formatGate(resolved, vars, depth+1)
		}
		return e.Name
	case *ast.SelectorExpr:
		if pkg, ok := e.X.(*ast.Ident); ok {
			if pkg.Name == "permissions" || pkg.Name == "handlers" {
				name := e.Sel.Name
				if strings.HasPrefix(name, "Action") && len(name) > len("Action") {
					return strings.ToUpper(name[len("Action"):])
				}
				return name
			}
		}
		return formatGate(e.X, vars, depth+1) + "." + e.Sel.Name
	case *ast.CallExpr:
		name := gateCallName(e.Fun)
		args := make([]string, 0, len(e.Args))
		for _, arg := range e.Args {
			args = append(args, formatGate(arg, vars, depth+1))
		}
		if e.Ellipsis.IsValid() && len(args) > 0 {
			args[len(args)-1] += "..."
		}
		if name == "requirePermission" && len(args) == 1 {
			return args[0]
		}
		return name + "(" + strings.Join(args, ", ") + ")"
	case *ast.BasicLit:
		if e.Kind == token.STRING {
			if value, err := strconv.Unquote(e.Value); err == nil {
				return value
			}
		}
		return e.Value
	case *ast.ParenExpr:
		return formatGate(e.X, vars, depth+1)
	case *ast.UnaryExpr:
		return e.Op.String() + formatGate(e.X, vars, depth+1)
	case *ast.BinaryExpr:
		return formatGate(e.X, vars, depth+1) + " " + e.Op.String() + " " + formatGate(e.Y, vars, depth+1)
	case *ast.IndexExpr:
		return formatGate(e.X, vars, depth+1) + "[" + formatGate(e.Index, vars, depth+1) + "]"
	case *ast.StarExpr:
		return "*" + formatGate(e.X, vars, depth+1)
	}
	return "<expr>"
}

func gateCallName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.ParenExpr:
		return gateCallName(e.X)
	}
	return "<fn>"
}

// ---------------------------------------------------------------------------
// Findings
// ---------------------------------------------------------------------------

func buildReport(s *scanner) report {
	sort.SliceStable(s.routes, func(i, j int) bool { return s.routes[i].Line < s.routes[j].Line })
	rep := report{
		Routes:     s.routes,
		RouteCount: len(s.routes),
		Findings: findings{
			AuthOnly:       []finding{},
			PublicMutating: []finding{},
			Duplicates:     []finding{},
		},
	}
	for i, r := range s.routes {
		if r.Scope == "auth" {
			rep.Auth++
		} else {
			rep.Public++
		}
		if r.Scope == "auth" && r.Gate == "" {
			rep.Findings.AuthOnly = append(rep.Findings.AuthOnly, finding{
				Method: r.Method, Path: r.Path, Handler: r.Handler,
				Detail: "authenticated but no permission middleware; verify this is intentional self-service",
				Line:   r.Line,
			})
		}
		if r.Scope == "public" && isMutating(r.Method) {
			rep.Findings.PublicMutating = append(rep.Findings.PublicMutating, finding{
				Method: r.Method, Path: r.Path, Handler: r.Handler,
				Detail: "public group + mutating method; expected only for login/register/webhook/tunnel families",
				Line:   r.Line,
			})
		}
		key := r.Method + " " + normalizePath(r.Path)
		for j := 0; j < i; j++ {
			prev := s.routes[j]
			if key == prev.Method+" "+normalizePath(prev.Path) {
				rep.Findings.Duplicates = append(rep.Findings.Duplicates, finding{
					Method: r.Method, Path: r.Path, Handler: r.Handler,
					Detail: fmt.Sprintf("duplicate of %s %s at line %d", prev.Method, normalizePath(prev.Path), prev.Line),
					Line:   r.Line,
				})
				break
			}
		}
	}
	return rep
}

func isMutating(method string) bool {
	switch method {
	case "POST", "PUT", "PATCH", "DELETE":
		return true
	}
	return false
}

func normalizePath(path string) string {
	if path == "" {
		return "/"
	}
	if len(path) > 1 {
		path = strings.TrimSuffix(path, "/")
	}
	return path
}

func joinPath(prefix, path string) string {
	if prefix == "" {
		prefix = "/"
	}
	if path == "" {
		path = "/"
	}
	full := prefix
	if !strings.HasSuffix(full, "/") && !strings.HasPrefix(path, "/") {
		full += "/"
	}
	full += path
	for strings.Contains(full, "//") {
		full = strings.ReplaceAll(full, "//", "/")
	}
	return normalizePath(full)
}

// ---------------------------------------------------------------------------
// Rendering
// ---------------------------------------------------------------------------

func render(rep report, format string) (string, error) {
	switch format {
	case "json":
		data, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			return "", err
		}
		return string(data) + "\n", nil
	case "tsv":
		return renderTSV(rep), nil
	default:
		return renderMarkdown(rep), nil
	}
}

func renderMarkdown(rep report) string {
	var b strings.Builder
	b.WriteString("# KS Panel API Map\n\n")
	fmt.Fprintf(&b, "Source: `%s`\n\n", rep.Source)
	fmt.Fprintf(&b, "Routes: **%d** · Public: **%d** · Auth: **%d** · Findings: **%d**\n\n",
		rep.RouteCount, rep.Public, rep.Auth, rep.Findings.total())
	b.WriteString("Generated by `tools/apimap` from the chi route table. `Scope` is `auth` when the route sits inside the `AuthMiddleware` group.\n\n")
	b.WriteString("## Routes\n\n")
	b.WriteString("| # | Method | Path | Handler | Source | Scope | Gate | Line |\n")
	b.WriteString("|---:|---|---|---|---|---|---|---:|\n")
	for i, r := range rep.Routes {
		source := "—"
		if r.Source != "" {
			source = fmt.Sprintf("`%s:%d`", mdCell(r.Source), r.SourceLine)
		}
		gate := r.Gate
		if gate == "" {
			gate = "—"
		}
		fmt.Fprintf(&b, "| %d | %s | %s | `%s` | %s | %s | %s | %d |\n",
			i+1, mdCell(r.Method), mdCell(r.Path), mdCell(r.Handler), source,
			r.Scope, mdCell(gate), r.Line)
	}

	b.WriteString("\n## Findings\n\n")
	writeFindingSection(&b, "Auth-only routes (no permission middleware)", rep.Findings.AuthOnly)
	writeFindingSection(&b, "Public mutating routes", rep.Findings.PublicMutating)
	writeFindingSection(&b, "Duplicate method + path", rep.Findings.Duplicates)
	if rep.Findings.total() == 0 {
		b.WriteString("No findings.\n")
	}
	return b.String()
}

func writeFindingSection(b *strings.Builder, title string, items []finding) {
	fmt.Fprintf(b, "### %s (%d)\n\n", title, len(items))
	if len(items) == 0 {
		b.WriteString("None.\n\n")
		return
	}
	for _, f := range items {
		fmt.Fprintf(b, "- `%s %s` — `%s` (line %d): %s\n", f.Method, f.Path, f.Handler, f.Line, f.Detail)
	}
	b.WriteString("\n")
}

func renderTSV(rep report) string {
	var b strings.Builder
	b.WriteString("method\tpath\thandler\tsource\tsource_line\tscope\tgate\tline\n")
	for _, r := range rep.Routes {
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%d\t%s\t%s\t%d\n",
			tsvCell(r.Method), tsvCell(r.Path), tsvCell(r.Handler), tsvCell(r.Source),
			r.SourceLine, r.Scope, tsvCell(r.Gate), r.Line)
	}
	for _, f := range rep.Findings.AuthOnly {
		fmt.Fprintf(&b, "FINDING_AUTH_ONLY\t%s\t%s\t%s\t0\tfinding\t\t%d\n", tsvCell(f.Method), tsvCell(f.Path), tsvCell(f.Detail), f.Line)
	}
	for _, f := range rep.Findings.PublicMutating {
		fmt.Fprintf(&b, "FINDING_PUBLIC_MUTATING\t%s\t%s\t%s\t0\tfinding\t\t%d\n", tsvCell(f.Method), tsvCell(f.Path), tsvCell(f.Detail), f.Line)
	}
	for _, f := range rep.Findings.Duplicates {
		fmt.Fprintf(&b, "FINDING_DUPLICATE\t%s\t%s\t%s\t0\tfinding\t\t%d\n", tsvCell(f.Method), tsvCell(f.Path), tsvCell(f.Detail), f.Line)
	}
	return b.String()
}

func mdCell(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "|", "\\|"), "\n", " ")
}

func tsvCell(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "\t", " "), "\n", " ")
}
