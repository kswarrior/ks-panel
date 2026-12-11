# System — all pages

**Domain folder:** `system/`  
**Route:** `/system`  
**Gate:** `ACCESS_ADMIN_PANEL`

---

## System — `/system`

**Source:** `panel/frontend/src/features/system/pages/System.tsx`  
**API:** `GET /api/system` (single fetch for all tiles), update windows, panel update endpoints

**Features:**
- System snapshot: single fetch carries every tile the System page renders (panel telemetry, host info, DB status, versions).
- Update windows: cron schedules + maintenance-window guard, scheduler-driven.
- Panel self-update: update-info, update-check, update-apply, reinstall, reinstall-script, reinstall-background, stop, auto-update toggle.
- Charts for host CPU/RAM/disk/network.
- Panel version / commit / build date display.
