# Activity — all pages

**Domain folder:** `activity/`  
**Route:** `/activity`  
**Gate:** `ACCESS_ADMIN_PANEL`

---

## Activity — `/activity`

**Source:** `panel/frontend/src/features/activity/pages/Activity.tsx`  
**API:** `GET /api/activity`, `GET|PUT /api/activity/retention`, `GET|PUT /api/monitoring/retention`

**Features:**
- Activity feed (admin-only, `ACCESS_ADMIN_PANEL` gated).
- Retention config for activity logs and monitoring data.
- Was previously open to any authenticated user; now strictly permission-gated.
