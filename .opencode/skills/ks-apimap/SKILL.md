---
name: ks-apimap
description: Use when you need a complete, current map of the panel backend HTTP API before adding or changing endpoints - route inventory, handler source file/line, auth scope, permission gates, or route findings. Runs tools/apimap (fast zero-dependency Go AST parser) instead of grepping server.go by hand.
---

# KS Panel — API Map

`tools/apimap` parses `panel/backend/internal/api/server.go` and prints every
chi route with method, full path, handler, handler source file/line, auth scope,
permission gate and registration line. It also reports auth-only routes, public
mutating routes and duplicate registrations. Milliseconds, no server needed.

## Use it first

From the repo root:

```bash
tools/apimap/run.sh                 # Markdown table + findings
tools/apimap/run.sh --format json   # machine-readable
tools/apimap/run.sh --format tsv    # flat rows
tools/apimap/run.sh --out /tmp/api.md
```

`run.sh` builds the binary on first use. Useful flags: `--root <repo>`,
`--router <file>`.

## Read the output

- **Path** — full composed route, including nested `r.Route` prefixes.
- **Handler/Source** — jump directly to the handler definition.
- **Scope** — `auth` inside `AuthMiddleware`; `public` otherwise.
- **Gate** — permission middleware; `gate := ...` locals are resolved.
- **Findings** — review prompts, not automatic bugs:
  - auth-only = authenticated but no permission middleware (e.g. `/api/me*`
    self-service is expected);
  - public mutating = login/heartbeat families are expected;
  - duplicates = same method+path registered twice.

## Rules

- Trust the route table over memory or grep; re-run after changing routes.
- Do not edit generated output (`release/`); this tool writes only to stdout or
  `--out`.
- If the router uses a new style, update `tools/apimap/main.go` and add a test;
  verify with `go test ./...` in `tools/apimap`.
- This maps the panel backend only. Frontend pages use `tools/pagemap`
  (`ks-pagemap`); `map.md` remains the repo-wide map.
