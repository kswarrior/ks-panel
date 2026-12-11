# Mods

**Route:** `/mods`  
**Source:** `panel/frontend/src/features/mods/pages/Mods.tsx`  
**Gate:** `MANAGE_MODS`  
**API:** `GET/POST /api/mods`, `POST /api/mods/url`, samples, engine, grants, activate/deactivate, logs, settings, history, status, rollback, download

## Purpose
Admin mod catalog: `.kspm` add-on packages extending the panel. Install INACTIVE, activate only after admin approves every requested capability (database read/write, terminal, container/VM control, …).

## Features
- List mods (`GET /api/mods`) — `ActionView`.
- Create mod (`POST /api/mods`) — `ActionCreate`.
- Install from URL (`POST /api/mods/url`) — SSRF-guarded `.kspm` fetch.
- Samples (`GET /api/mods/samples`), install sample (`POST /api/mods/samples/{key}`).
- Engine status (`GET /api/mods/engine`), enable/disable (`PUT /api/mods/engine`).
- Storage root (`GET/PUT /api/mods/storage`).
- Slots registry (`GET /api/mods/slots`) — `ACCESS_ADMIN_PANEL` + mods view.
- Mod asset streaming (`GET /api/mods/assets/{slug}/*`).
- Grants (`PUT /api/mods/{id}/grants`), activate/deactivate.
- Logs (`GET /api/mods/{id}/logs`), history, status, rollback, download.
- Typed settings (`GET/PUT /api/mods/{id}/settings`); secrets write-only (GET masks to `is_set`).
- Mod Studio (`/mods/studio`), mod-provided full-screen pages at `/mods/view/<slug>/<path>` (`ACCESS_ADMIN_PANEL`).
