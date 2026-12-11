# InstanceSchedules

**Route:** `/instances/schedules`  
**Source:** `panel/frontend/src/features/instances/pages/InstanceSchedules.tsx`  
**Gate:** `MANAGE_INSTANCES`  
**API:** Instance schedule endpoints

## Purpose
Manage scheduled jobs tied to instances (backups, automation, restarts).

## Features
- List/create/edit/delete instance schedules.
- Gated by `MANAGE_INSTANCES`.
