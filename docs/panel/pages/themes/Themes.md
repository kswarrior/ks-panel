# Themes

**Route:** `/themes`  
**Source:** `panel/frontend/src/features/themes/pages/Themes.tsx`  
**Gate:** `MANAGE_THEMES`  
**API:** `GET /api/themes` (public read), `POST /api/themes|/themes/url`, `GET /api/themes/market`, `POST /api/themes/market/install`, `POST /api/themes/validate`, `PUT/DELETE /api/themes/{id}`, revisions, assignments, owners

## Purpose
Admin theme management: global themes, scope bindings, theme studio, marketplace install, revisions + rollback. Public read `/api/themes` is open (logged-out visitors resolve their route's theme).

## Features
- List global themes (`GET /api/themes`) — public.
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
