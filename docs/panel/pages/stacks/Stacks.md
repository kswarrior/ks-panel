# Stacks

**Route:** `/stacks`  
**Source:** `panel/frontend/src/features/stacks/pages/Stacks.tsx`  
**Gate:** `MANAGE_STACKS`  
**API:** `GET/POST /api/stacks`, `POST /api/stacks/url`, nav, engine, grants, activate/deactivate, install/reinstall, probe/rotate-token/pairing, op console, files

## Purpose
Admin stacks: isolated full-stack apps (dashboards, tools, trackers). Phase-0 serves the catalog lifecycle; sidecar supervisor + UI/api proxy land in Phase-2.

## Features
- List stacks (`GET /api/stacks`) — `ActionView`.
- Create stack (`POST /api/stacks`) — `ActionCreate`.
- Install from URL (`POST /api/stacks/url`).
- Nav (`GET /api/stacks/nav`) — `ACCESS_ADMIN_PANEL`.
- Engine status (`GET /api/stacks/engine`), enable/disable (`PUT /api/stacks/engine`).
- Grants (`PUT /api/stacks/{id}/grants`), activate/deactivate, install/reinstall.
- Remote pairing: probe (`POST .../probe`), rotate-token (`POST .../rotate-token`), pairing (`GET .../pairing`).
- Async op console: start/poll/stop (`POST/GET/POST .../op/{op|job|stop}`).
- Workdir file manager: list/read/download/mutate/upload (`/{id}/files`).
- UI/page/SDK serving: `/api/stacks/v1/ui/{slug}/*`, `/api/stacks/v1/pages/{slug}`, `/api/stacks/v1/ks-stack-sdk.js`.
- Stack detail, files (`/stack/:id/files`), view (`/stacks/:slug/*`).
