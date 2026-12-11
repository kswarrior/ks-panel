# Templates

**Route:** `/templates`  
**Source:** `panel/frontend/src/features/templates/pages/Templates.tsx`  
**Gate:** `MANAGE_TEMPLATES`  
**API:** `GET/POST /api/templates`, `POST /api/templates/url`, `PUT/DELETE /api/templates/{id}`, `GET /api/templates/{id}/download`

## Purpose
Admin template catalog. Templates are JSON deploy specs interpreted by edge drivers (docker/lxd/kvm/multipass/host) at deploy time.

## Features
- List templates (`GET /api/templates`) — `ActionView`.
- Create template (`POST /api/templates`) — `ActionCreate`.
- Install from URL (`POST /api/templates/url`) — server-side fetch, SSRF-guarded.
- Edit template (`PUT /api/templates/{id}`) — `ActionEdit`.
- Delete template (`DELETE /api/templates/{id}`) — `ActionDelete`.
- Download template (`GET /api/templates/{id}/download`).
- TemplateForm sections: runtime, env, actions, healthcheck, labels, pages.
- Umbrella-or-action gate per route.
