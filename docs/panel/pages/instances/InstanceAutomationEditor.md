# InstanceAutomationEditor

**Route:** `/instances/:id/automation/edit`  
**Source:** `panel/frontend/src/features/instances/pages/InstanceAutomationEditor.tsx`  
**Gate:** `InstPermAutomationUpdate`  
**API:** `POST/PUT /api/instances/{id}/automation/{job_id}`

## Purpose
Automation job editor (native sub-page). Shares the parent page's control gate.

## Features
- Create new job or edit existing (`?id=N`).
- Job definition: name, kind (shell/power/action/backup), command, steps (name/kind/if/timeout/retries), cron schedule, timezone.
- Steps editor with conditional `if` (default `success`).
- Secret refs, timeout seconds, max retries, overlap policy.
- Save → `PUT /api/instances/{id}/automation/{job_id}`.
- Gated by `InstPermAutomationUpdate` and `allowEdit` from `resolveAutomationControls`.
