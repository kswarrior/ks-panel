# Applications — all pages

**Domain folder:** `applications/`  
**Routes:** `/applications`, `/applications/studio`, `/applications/new`, `/applications/:id/edit`, `/application/:id`, `/applications/:id/configure`, `/applications/stats`, `/applications/schedules`  
**Gate:** `MANAGE_APPLICATIONS` (umbrella implies all; `APPLICATIONS_*` narrow each route)

---

## Applications (catalog) — `/applications`

**Source:** `panel/frontend/src/features/applications/pages/Applications.tsx`  
**API:** `GET/POST /api/applications`, `POST /api/applications/url`, installs/runs/schedules/secrets/env, grants, activate/deactivate

**Features:**
- List applications (`GET /api/applications`) — `ActionView`.
- Create application (`POST /api/applications`) — `ActionCreate`.
- Install from URL (`POST /api/applications/url`) — SSRF-guarded manifest fetch.
- Installations list (`GET /api/applications/installations`) — `APPLICATIONS_INSTALLATIONS`.
- Application detail (`GET /api/applications/{id}`), edit, delete, restore, purge.
- Grants: per-capability approval (`PUT /api/applications/{id}/grants`); activation refuses until every requested cap granted.
- Activate / deactivate (`POST .../activate|deactivate`).
- Env (`POST .../env`), secrets (`GET/PUT/DELETE .../secrets`), schedules, runs, run logs, cancel run, one-shot run (`POST .../run`).
- Studio (`/applications/studio`), configure (`/:id/configure`).
- Grant lifecycle mirrors mods (`internal/repository/application_repo.go`).

---

## ApplicationStudio — `/applications/studio`

**Source:** `panel/frontend/src/features/applications/pages/ApplicationStudio.tsx`  
**API:** Application CRUD + presets

**Features:**
- Build application manifest (runtime, env, actions, capabilities).
- Presets for common bot/service types.
- Studio tab alongside catalog.

---

## ApplicationEdit — `/applications/new` and `/applications/:id/edit`

**Source:** `panel/frontend/src/features/applications/pages/ApplicationEdit.tsx`  
**API:** `POST /api/applications`, `PUT /api/applications/{id}`

**Features:**
- New application → `POST /api/applications` (`ActionCreate`).
- Edit application → `PUT /api/applications/{id}` (`ActionEdit`).
- Umbrella-or-action gate.

---

## ApplicationConfigure — `/applications/:id/configure`

**Source:** `panel/frontend/src/features/applications/pages/ApplicationConfigure.tsx`  
**API:** `POST /api/applications/{id}/env`, secrets

**Features:**
- Set application env (`POST /api/applications/{id}/env`).
- Manage secrets (`APPLICATIONS_SECRETS`).
- Gated by `APPLICATIONS_CONFIGURE` or `APPLICATIONS_EDIT`.

---

## ApplicationDetail — `/application/:id`

**Source:** `panel/frontend/src/features/applications/pages/ApplicationDetail.tsx`  
**API:** Application detail

**Features:**
- View application metadata and requested capabilities.
- Gated by `MANAGE_APPLICATIONS`.

---

## ApplicationStats — `/applications/stats`

**Source:** `panel/frontend/src/features/applications/pages/ApplicationStats.tsx`  
**API:** Applications list aggregated

**Features:**
- Aggregate application stats.
- Gated by `MANAGE_APPLICATIONS`.

---

## ApplicationSchedules — `/applications/schedules`

**Source:** `panel/frontend/src/features/applications/pages/ApplicationSchedules.tsx`  
**API:** Application schedule endpoints

**Features:**
- List/create/edit/delete application schedules.
- Gated by `MANAGE_APPLICATIONS`.
