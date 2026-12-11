# InstanceAutomation

**Route:** `/instances/:id/automation`  
**Source:** `panel/frontend/src/features/instances/pages/InstanceAutomation.tsx`  
**Gate:** `InstPermAutomationRead` (read) / `InstPermAutomationCreate|Update|Delete` (write)  
**API:** `GET/POST/PUT/DELETE /api/instances/{id}/automation/…`, runs, trigger/pause/resume/cancel, download, import file/URL

## Purpose
Automation jobs + runs: scheduled tasks (backups, restarts, commands) with cron schedules, run history, manual trigger, import/export YAML.

## Features
- Three tabs: Tasks, Upcoming, Run history.
- Job cards: name, summary (steps / power / action / backup / command), status dot (enabled/paused/disabled), schedule, next/last run, secrets, timeout, retries, overlap policy.
- Run a job now (`runAutomationNow`), toast result with exit code.
- Pause/resume a job (`pauseAutomation`/`resumeAutomation`).
- Edit job → navigates to `/instances/:id/automation/edit?id=N`.
- Delete job (confirm).
- Download job YAML.
- Import job from file (`.yaml/.yml/.json`) or URL.
- Run history table: job, status badge, trigger, attempt, duration, started; filters by job/status/trigger/search.
- Run detail modal: per-task expandable details (stdout/stderr, exit code, attempts, duration), overall output/errors, cancel run (for active statuses).
- Auto-refresh runs every 5s while any run is active.
- `resolveAutomationControls(config)` gates `allowEdit`; permission + template control both required.
