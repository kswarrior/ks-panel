# InstanceStats

**Route:** `/instances/stats`  
**Source:** `panel/frontend/src/features/instances/pages/InstanceStats.tsx`  
**Gate:** `MANAGE_INSTANCES`  
**API:** `GET /api/instances` (aggregated)

## Purpose
Instance statistics dashboard for admins.

## Features
- Aggregate instance stats (count by status, by kind, by node).
- Gated by `MANAGE_INSTANCES`.
