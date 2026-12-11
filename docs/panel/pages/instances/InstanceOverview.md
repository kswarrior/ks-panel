# InstanceOverview

**Route:** `/instances/:id/{details|monitoring|manage|activity}` (control pages)  
**Source:** `panel/frontend/src/features/instances/pages/InstanceOverview.tsx`  
**Gate:** Instance-scoped permission keys (`details.*`/`manage.*` etc.)  
**API:** `GET /api/instances/{id}` (instance row), live metrics hook

## Purpose
Full instance page behind the floating menu's "More" link (route slug `overview`). Gathers Details, Monitoring, Manage, Activity sections with a section selector dropdown.

## Features
- **Details tab:** one tile per fact + Controls card (uptime + Start/Stop/Restart/Kill). External ID tile click-to-copy.
- **Monitoring tab:** live CPU/RAM/disk graphs (System-page style), AreaChart/DonutChart/Sparkline, network RX/TX charts, thresholds (`cpuWarn`, `memWarn`, `diskWarn`, `diskDanger`).
- **Manage tab:** rename + reinstall + destroy.
- **Activity tab:** audit trail (`InstanceActivityTab`).
- Section selector (`OverviewSectionSelect`) in the top-right: compact select-style dropdown with search field and per-section hue + live markers.
- Identity card (name/status/type/node·template) intentionally lives in the floating Instance controls menu, not here.
- Power buttons state-aware: stopped/errored → Start only; running → Stop+Restart+Kill; transitional → none. Kill confirms first (forceful SIGKILL).
- Template allow-list for controls (`resolveInstanceControls`): `show_details_tab`, `show_monitoring_tab`, `show_manage_tab`, `show_activity_tab`, `default_tab`.
- Per-verb gates: `details.start`/`stop`/`restart`/`kill`, `manage.rename`, `manage.update`, `details.reinstall`.
- Destroy is fleet-wide (not exposed to instance sub-users).
- Live metrics via `useLiveMetrics` (15 min history, 240 samples), network rate derivation with 0.5s–2min sanity window.
- Uptime: live container uptime when metrics fresh, else DB `started_at` while running.
- External ID copy-to-clipboard (`allow_external_id_copy`).
- Node / template links clickable when the user holds `MANAGE_NODES`/`MANAGE_TEMPLATES` and the control allows it.
- `fromMore` redirect: when opened via the floating menu's More link, forwards to the template's configured `more_page` (default overview).
