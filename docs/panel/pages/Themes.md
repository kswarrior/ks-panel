# Themes — all pages

**Domain folder:** `themes/`  
**Routes:** `/themes`, `/themes/studio`, `/theme/:id`, `/themes/stats`, `/themes/schedules`  
**Gate:** `MANAGE_THEMES` (umbrella implies all; granular sub-caps narrow); public read `/api/themes` is open

---

## Themes (list) — `/themes`

**Source:** `panel/frontend/src/features/themes/pages/Themes.tsx`  
**API:** `GET /api/themes` (public read), `POST /api/themes|/themes/url`, `GET /api/themes/market`, `POST /api/themes/market/install`, `POST /api/themes/validate`, `PUT/DELETE /api/themes/{id}`, revisions, assignments, owners

**Features:**
- List global themes (`GET /api/themes`) — public (logged-out visitors resolve their route's theme).
- Create theme (`POST /api/themes`) — `CreateGlobalThemes` or `EditThemes`.
- Install from URL (`POST /api/themes/url`).
- Theme marketplace: browse (`GET /api/themes/market`), install (`POST /api/themes/market/install`), validate (`POST /api/themes/validate`).
- Edit/Delete theme (`PUT/DELETE /api/themes/{id}`).
- Download theme (`GET /api/themes/{id}/download`).
- Revisions (`GET /api/themes/{id}/revisions`), rollback (`POST /api/themes/{id}/rollback/{rev}`) — migration 067.
- Assignments (`PUT /api/themes/assignments`) — one scope → theme binding.
- Admin list with owners (`GET /api/themes/owners`).
- Granular sub-caps: `CREATE_GLOBAL_THEMES`, `EDIT_THEMES`, `ASSIGN_THEMES`, `USE_GLOBAL_THEMES`.
- Theme Studio (`/themes/studio`): accent, background, button, card, typography, sidebar, etc.

---

## ThemeStudio — `/themes/studio`

**Source:** `panel/frontend/src/features/themes/pages/ThemeStudio.tsx`  
**API:** Theme CRUD + revisions + assignments

**Features:**
- Theme controls: accent, background, button, card, typography, sidebar, etc.
- Active theme baked into YAML-page iframes as CSS vars.
- Tokens: `--ks-*` CSS variables.
- Revisions + rollback.
- Scope bindings / assignments.

---

## ThemeDetail — `/theme/:id`

**Source:** `panel/frontend/src/features/themes/pages/ThemeDetail.tsx`  
**API:** Theme detail

**Features:**
- View theme metadata and specs.
- Gated by `MANAGE_THEMES`.

---

## ThemeStats — `/themes/stats`

**Source:** `panel/frontend/src/features/themes/pages/ThemeStats.tsx`  
**API:** Themes list aggregated

**Features:**
- Aggregate theme stats.
- Gated by `MANAGE_THEMES`.

---

## ThemeSchedules — `/themes/schedules`

**Source:** `panel/frontend/src/features/themes/pages/ThemeSchedules.tsx`  
**API:** Theme schedule endpoints

**Features:**
- List/create/edit/delete theme schedules.
- Gated by `MANAGE_THEMES`.
