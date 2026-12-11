# Mods — all pages

**Domain folder:** `mods/`  
**Routes:** `/mods`, `/mods/studio`, `/mods/view/:slug/*`, `/mod/:id`, `/mods/stats`, `/mods/schedules`  
**Gate:** `MANAGE_MODS` (umbrella implies all; `MODS_*` narrow each route); `ACCESS_ADMIN_PANEL` for mod screens

---

## Mods (catalog) — `/mods`

**Source:** `panel/frontend/src/features/mods/pages/Mods.tsx`  
**API:** `GET/POST /api/mods`, `POST /api/mods/url`, samples, engine, grants, activate/deactivate, logs, settings, history, status, rollback, download

**Features:**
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

---

## ModStudio — `/mods/studio`

**Source:** `panel/frontend/src/features/mods/pages/ModStudio.tsx`  
**API:** Mod CRUD + presets

**Features:**
- Build mod manifest (capabilities, slots, settings schema).
- Presets for common mod types.
- Studio tab alongside catalog.

---

## ModScreen — `/mods/view/:slug/*`

**Source:** `panel/frontend/src/features/mods/pages/ModScreen.tsx`  
**API:** Mod slot assets

**Features:**
- Render mod screen at `/mods/view/<slug>/<path>`.
- Gated by `ACCESS_ADMIN_PANEL` (same gate the slots API enforces).

---

## ModDetail — `/mod/:id`

**Source:** `panel/frontend/src/features/mods/pages/ModDetail.tsx`  
**API:** Mod detail

**Features:**
- View mod metadata, grants, and lifecycle state.
- Gated by `MANAGE_MODS`.

---

## ModStats — `/mods/stats`

**Source:** `panel/frontend/src/features/mods/pages/ModStats.tsx`  
**API:** Mods list aggregated

**Features:**
- Aggregate mod stats (active/inactive count, by capability).
- Gated by `MANAGE_MODS`.

---

## ModSchedules — `/mods/schedules`

**Source:** `panel/frontend/src/features/mods/pages/ModSchedules.tsx`  
**API:** Mod schedule endpoints

**Features:**
- List/create/edit/delete mod schedules.
- Gated by `MANAGE_MODS`.
