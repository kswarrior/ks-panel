# Nodes

**Route:** `/nodes`  
**Source:** `panel/frontend/src/features/nodes/pages/Nodes.tsx`  
**Gate:** `MANAGE_NODES`  
**API:** `GET/POST /api/nodes`, `PUT/DELETE /api/nodes/{id}`, `POST /api/nodes/{id}/rotate-token|setup-local|purge-local`, `GET /api/nodes/{id}/heartbeats`, `POST /api/nodes/{id}/probe`, `GET /api/nodes/{id}/ping`, `POST /api/nodes/probe`

## Purpose
Admin edge-node management: list/detail/form/stats. Nodes run `ksedge`; the panel proxies RPC to them over HTTP/WSS.

## Features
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
