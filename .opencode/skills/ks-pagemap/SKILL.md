---
name: ks-pagemap
description: Use when you need a complete, current map of panel frontend routes/pages before editing or navigating the SPA - "where is page X", route inventory, permission gates, page component source, or unrouted page files. Runs tools/pagemap (fast zero-dependency Rust parser) instead of grepping router.tsx by hand.
---

# KS Panel — Page Map

`tools/pagemap` parses `panel/frontend/src/app/router.tsx` and prints every
route with its component, source file, permission gate and line number. It also
lists files under `features/*/pages/` that no route imports directly. Output is
milliseconds, no Node or Go needed.

## Use it first

From the repo root:

```bash
tools/pagemap/run.sh                 # Markdown table to stdout
tools/pagemap/run.sh --format json   # machine-readable
tools/pagemap/run.sh --format tsv    # flat rows
tools/pagemap/run.sh --out /tmp/pages.md
```

`run.sh` builds the release binary on first use. Useful flags:
`--root <repo>` and `--router <file>`.

## Read the output

- **Path** — final URL; `index` maps to the parent path, `*` is a wildcard.
- **Component** — innermost page component, wrappers ignored.
- **Source** — resolved repo-relative file (`@/` → `panel/frontend/src/`).
- **Gate** — `PermissionKey.*` required by the route.
- **Unrouted page files** — may be rendered dynamically by instance pages or
  imported by another page; check before assuming dead code.

## Rules

- Trust the router over memory or grep; re-run after adding/moving routes.
- Do not edit generated output (`release/`); this tool writes only to stdout or
  `--out`.
- If the router uses new syntax or wrappers, update
  `tools/pagemap/src/main.rs` and add a test; verify with
  `cargo test --manifest-path tools/pagemap/Cargo.toml`.
- This maps the SPA only. `map.md` remains the repo-wide map.
