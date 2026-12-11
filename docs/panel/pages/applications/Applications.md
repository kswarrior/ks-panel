# Applications

**Route:** `/applications`  
**Source:** `panel/frontend/src/features/applications/pages/Applications.tsx`  
**Gate:** `MANAGE_APPLICATIONS`  
**API:** `GET/POST /api/applications`, `POST /api/applications/url`, installs/runs/schedules/secrets/env, grants, activate/deactivate

## Purpose
Admin application catalog: bot/service templates (Discord, WhatsApp, Telegram, Slack, custom) installed under user accounts. Install INACTIVE, activate after admin approves every requested capability.

## Features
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
