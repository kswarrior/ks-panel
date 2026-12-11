# KS Panel — Documentation

Comprehensive documentation for KS Panel (the management panel) and KS Edge
(the per-node agent). Covers architecture, features, API surface, security,
database, performance tuning, and the future roadmap.

## Repository parts

| Part | Path | Role |
|------|------|------|
| Panel backend | `panel/backend/` | Go API server + embedded frontend + edge RPC client |
| Panel frontend | `panel/frontend/` | React + TS + Vite SPA served by the panel |
| Edge backend | `edge/backend/` | Go agent running on each node |
| Instance pages | `instance_pages/` | YAML-authored custom instance tabs |
| Themes | `themes_market/` | Theme JSON library |
| Stats | `stats/` | Public-overview fleet dashboard (`release/ks-stats`) |

## Table of contents

- [`architecture.md`](architecture.md) — Panel ↔ Edge architecture and request flows
- [`api.md`](api.md) — Panel HTTP API contract: versioning, auth, pagination, errors, events, extensions
- [`features.md`](features.md) — Full feature inventory for panel and edge
- [`performance.md`](performance.md) — Performance characteristics and tuning
- [`futures.md`](futures.md) — Roadmap and planned future work
- [`panel/README.md`](panel/README.md) — Panel entry point
- [`edge/README.md`](edge/README.md) — Edge entry point

## Version

The shared semver lives in `VERSION` and is auto-bumped by `rebuild.sh`; the
built artifact version is stamped into `release/version.json`. The panel binary
is `release/kspanel`; the edge binary is `release/ksedge`.
