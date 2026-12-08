# apimap

Small, dependency-free Go CLI that produces a complete map of the KS Panel
backend HTTP API. It parses `panel/backend/internal/api/server.go` with
`go/ast` — no server, database or browser needed — and prints every chi route
with its method, full path, handler, resolved handler source, auth scope and
permission gate.

Typical runtime is a few milliseconds.

## Usage

```bash
tools/apimap/run.sh              # Markdown to stdout
tools/apimap/run.sh --format json
tools/apimap/run.sh --format tsv --out /tmp/api.tsv
tools/apimap/run.sh --root /path/to/repo
tools/apimap/run.sh --router panel/backend/internal/api/server.go
```

| Flag | Meaning |
|---|---|
| `--root <dir>` | Repo root (default: search parent directories for `panel/backend/internal/api/server.go`) |
| `--router <file>` | Router file (default: `panel/backend/internal/api/server.go`) |
| `--format <md\|json\|tsv>` | Output format (default: `md`) |
| `--out <file>` | Write to a file instead of stdout |

`run.sh` builds the release binary on first use.

## Output

* **Routes** — every `r.Get/Post/Put/Delete/...`, `r.Handle/Func` and
  `r.Route` registration, including nested route prefixes and `/*`.
* **Handler** — handler function; setter calls such as
  `CSRFTokenHandler(...)` resolve to the factory function, inline handlers are
  marked `inline`.
* **Source** — resolved handler file and definition line. Local `api` and
  `internal/api/handlers` packages are indexed automatically.
* **Scope** — `auth` when the route is inside the `AuthMiddleware` group,
  `public` otherwise.
* **Gate** — permission middleware rendered compactly, e.g.
  `requireUmbrellaOrAction(usersG, VIEW)`, `ACCESS_ADMIN_PANEL`,
  `RequireInstancePermission(InstPermControlStart)`. `gate := ...` locals are
  resolved.
* **Findings** — auth-only routes (no permission middleware), public mutating
  routes, and duplicate method+path registrations. These are review prompts,
  not automatic vulnerabilities: login/heartbeat routes are expected to be
  public and `/api/me*` routes are expected to be auth-only self-service.

JSON and TSV contain the same route data; findings are listed separately.

## Develop

```bash
cd tools/apimap
go test ./...
go vet ./...
```

The scanner understands the route style used by `server.go`: `r.Group`,
`r.Route`, `r.With(...).<Method>`, `r.Use(AuthMiddleware)`, string-literal
paths, and `gate :=` locals. If the backend adopts a new routing style, update
`main.go` and add a test case.
