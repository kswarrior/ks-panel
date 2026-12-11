# AdvanceOptionPage

**Route:** `/instances/new/advanced`  
**Source:** `panel/frontend/src/features/instances/pages/AdvanceOptionPage.tsx`  
**Gate:** `MANAGE_INSTANCES`  
**API:** Template/instance spec reads

## Purpose
Advanced deploy options for a new instance (startup terminal, control pages, resource limits, etc.).

## Features
- Startup terminal configuration (`advanced.startup_terminal_id`).
- Control page toggles (details/monitoring/manage/activity visibility + default tab).
- Files root / root lock / files policy for the built-in Files page.
- Resource limits and driver-specific options.
- Feeds into the deploy spec submitted to `POST /api/instances`.
