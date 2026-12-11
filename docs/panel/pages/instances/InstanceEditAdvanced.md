# InstanceEditAdvanced

**Route:** `/instance/:id/edit`  
**Source:** `panel/frontend/src/features/instances/pages/InstanceEditAdvanced.tsx`  
**Gate:** `MANAGE_INSTANCES`  
**API:** `PUT /api/instances/{id}` (update spec)

## Purpose
Edit an existing instance's advanced config spec. Recreates the workload on the edge only when a create-time-only field changed.

## Features
- Edit instance identity (rename) → requires `InstPermManageRename`.
- Update spec → requires `InstPermManageUpdate`.
- Recreate workload on edge when create-time-only fields change.
- Gated by `MANAGE_INSTANCES` + instance-scoped permission keys.
