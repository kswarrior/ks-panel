# InstanceAdvancedOptionsFullScreen

**Route:** (advanced options, rendered inside deploy/instance edit)  
**Source:** `panel/frontend/src/features/instances/pages/InstanceAdvancedOptionsFullScreen.tsx`  
**Gate:** `MANAGE_INSTANCES`  
**API:** Template/instance spec reads

## Purpose
Full-screen advanced options panel for instance deploy/edit: control pages, startup terminal, files policy, resource limits.

## Features
- Control page toggles (details/monitoring/manage/activity) + default tab.
- Startup terminal (`advanced.startup_terminal_id`).
- Files root / root lock / files policy.
- Resource limits and driver-specific deploy options.
- Feeds into `template.spec` / `instance.config`.
