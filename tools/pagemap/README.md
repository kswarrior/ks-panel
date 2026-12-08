# pagemap

Small, dependency-free Rust CLI that produces a complete map of the KS Panel
frontend routes and page files. It is built for AI agents: one command prints a
clean route table with path, component, source file, permission gate and line
number.

It parses the router structurally (it does not run JavaScript), so it is fast:
typically a few milliseconds and a couple of MB of memory.

## Usage

```bash
tools/pagemap/run.sh              # Markdown to stdout
tools/pagemap/run.sh --format json
tools/pagemap/run.sh --format tsv --out /tmp/pages.tsv
tools/pagemap/run.sh --root /path/to/repo
tools/pagemap/run.sh --router panel/frontend/src/app/router.tsx
```

Options:

| Flag | Meaning |
|---|---|
| `--root <dir>` | Repo root (default: search parent directories for `panel/frontend/src/app/router.tsx`) |
| `--router <file>` | Router file (default: `panel/frontend/src/app/router.tsx`) |
| `--format <md\|json\|tsv>` | Output format (default: `md`) |
| `--out <file>` | Write to a file instead of stdout |

`run.sh` builds the release binary on first use and then executes it.

## What is in the output

* **Routes** — every `<Route>` with a page component, including nested paths,
  `index` routes and wildcard routes.
* **Component** — the innermost page component inside wrappers such as
  `RequireAuth` / `RequirePermission`.
* **Source** — resolved `@/...` import path, relative to the repo root.
* **Gate** — `PermissionKey.*` value when present.
* **Unrouted page files** — `.tsx`/`.ts` files under a `pages/` directory that
  no route imports directly. These are often rendered dynamically (instance
  pages) or imported by another page; the Markdown output says so.

The frontend router is the source of truth. `map.md` remains the repo-wide map;
this tool maps only the SPA surface.

## Develop

```bash
cd tools/pagemap
cargo test
cargo build --release
```

If the router syntax changes (for example a new import style or wrapper),
update the scanner and add a test case. The parser understands:

* static default imports (`import X from '...'`)
* `React.lazy(() => import('...'))`, including multiline calls and `.then(...)`
* `<Route>` nesting, self-closing tags, quoted/braced attributes and JSX
  comments
* `index` and `*` child routes
