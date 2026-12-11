# Nodes — all pages

**Domain folder:** `nodes/`  
**Routes:** `/nodes`, `/nodes/new`, `/nodes/:id/edit`, `/node/:id`, `/nodes/stats`, `/nodes/schedules`  
**Gate:** `MANAGE_NODES` (umbrella implies all; `NODES_*` narrow each route)

---

## Nodes (list) — `/nodes`

**Source:** `panel/frontend/src/features/nodes/pages/Nodes.tsx`  
**API:** `GET/POST /api/nodes`, `PUT/DELETE /api/nodes/{id}`, `POST /api/nodes/{id}/rotate-token|setup-local|purge-local`, `GET /api/nodes/{id}/heartbeats`, `POST /api/nodes/{id}/probe`, `GET /api/nodes/{id}/ping`, `POST /api/nodes/probe`

**Features:**
- List nodes (`GET /api/nodes`) — `ActionView`.
- Create node (`POST /api/nodes`) — `ActionCreate` (pairs a node, mints the single-use config token).
- Edit node (`PUT /api/nodes/{id}`) — `ActionEdit`.
- Delete node (`DELETE /api/nodes/{id}`) — `ActionDelete`.
- Rotate node token (`POST /api/nodes/{id}/rotate-token`).
- Setup local / purge local node (`POST /api/nodes/{id}/setup-local|purge-local`).
- Node heartbeats (`GET /api/nodes/{id}/heartbeats`).
- Probe node (`/health` dial) — `POST /api/nodes/{id}/probe` (view-level).
- Ping node — lightweight dial, no DB write, no audit, for the live ms badge (`GET /api/nodes/{id}/ping`).
- Probe all nodes (`POST /api/nodes/probe`).
- Umbrella-or-action gate per route; `MANAGE_NODES` implies all.

---

## NodeForm — `/nodes/new` and `/nodes/:id/edit`

**Source:** `panel/frontend/src/features/nodes/pages/NodeForm.tsx`  
**API:** `POST /api/nodes`, `PUT /api/nodes/{id}`, `POST /api/nodes/{id}/rotate-token|setup-local|purge-local`

**Features:**
- New node form → `POST /api/nodes` (`ActionCreate`).
- Edit node form → `PUT /api/nodes/{id}` (`ActionEdit`).
- Named WSS channels per node: create/update/delete (`/{id}/wss-channels`).
- Rotate token / setup-local / purge-local (edit-level).
- Umbrella-or-action gate.

---

## NodeDetail — `/node/:id`

**Source:** `panel/frontend/src/features/nodes/pages/NodeDetail.tsx`  
**API:** Node detail + update-info/update-check/apply/reinstall + files browser

**Features:**
- View node detail and health.
- Edge self-update: update-info, update-check, update-apply, reinstall, reinstall-background.
- Node instance-files browser — reads view-level, writes edit-level; paths jailed to the edge `instances_dir`.
- Fleet rolling update primitives (canary-first, check→apply→poll, stop on first failure).
- Fleet update windows (cron + maintenance-window guard).

---

## NodeStats — `/nodes/stats`

**Source:** `panel/frontend/src/features/nodes/pages/NodeStats.tsx`  
**API:** `GET /api/nodes` (aggregated)

**Features:**
- Aggregate node stats (up/down count, driver availability, telemetry).
- Gated by `MANAGE_NODES`.

---

## NodeSchedules — `/nodes/schedules`

**Source:** `panel/frontend/src/features/nodes/pages/NodeSchedules.tsx`  
**API:** Node schedule endpoints

**Features:**
- List/create/edit/delete node schedules.
- Gated by `MANAGE_NODES`.
