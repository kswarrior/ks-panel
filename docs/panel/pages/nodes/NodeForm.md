# NodeForm

**Route:** `/nodes/new` and `/nodes/:id/edit`  
**Source:** `panel/frontend/src/features/nodes/pages/NodeForm.tsx`  
**Gate:** `MANAGE_NODES`  
**API:** `POST /api/nodes`, `PUT /api/nodes/{id}`, `POST /api/nodes/{id}/rotate-token|setup-local|purge-local`

## Purpose
Create or edit an edge node. Includes the WSS channel box (name/task/transport/fallback) per node (migration 062).

## Features
- New node form → `POST /api/nodes` (`ActionCreate`).
- Edit node form → `PUT /api/nodes/{id}` (`ActionEdit`).
- Named WSS channels per node: create/update/delete (`/{id}/wss-channels`).
- Rotate token / setup-local / purge-local (edit-level).
- Umbrella-or-action gate.
