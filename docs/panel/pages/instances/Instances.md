# Instances

**Route:** `/instances`  
**Source:** `panel/frontend/src/features/instances/pages/Instances.tsx`  
**Gate:** `VIEW_INSTANCES` (any instance view permission)  
**API:** `GET /api/instances`, `GET /api/instances/cached-resources`, `GET /api/me/instances`

## Purpose
Instance list with permission-aware branching. The single `Instances` page branches by what the user can see: owners see their instances, admins see all, linked subusers see linked instances.

## Features
- List instances (`GET /api/instances`) — gated by any of `VIEW_INSTANCES`, `MANAGE_INSTANCES`, `INSTANCES_VIEW`, `INSTANCES_OWN`, `INSTANCES_ALL`.
- Bulk cached live-state resources for the InstanceCard (`GET /api/instances/cached-resources`).
- Self-serve linked instances (`GET /api/me/instances`).
- Deploy action (navigates to `/instances/new`) requires `MANAGE_INSTANCES`.
- Permission-aware: instance-scoped dot keys (`terminal.*`, `files.*`, `ports.*`, …) gate what each row renders.
