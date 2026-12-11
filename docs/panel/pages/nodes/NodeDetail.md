# NodeDetail

**Route:** `/node/:id`  
**Source:** `panel/frontend/src/features/nodes/pages/NodeDetail.tsx`  
**Gate:** `MANAGE_NODES`  
**API:** Node detail + update-info/update-check/apply/reinstall + files browser

## Purpose
Node detail view: status, telemetry, update/reinstall, and instance-files browser.

## Features
- View node detail and health.
- Edge self-update: update-info, update-check, update-apply, reinstall, reinstall-background.
- Node instance-files browser — reads view-level, writes edit-level; paths jailed to the edge `instances_dir`.
- Fleet rolling update primitives (canary-first, check→apply→poll, stop on first failure).
- Fleet update windows (cron + maintenance-window guard).
