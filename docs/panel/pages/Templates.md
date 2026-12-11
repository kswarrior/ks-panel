# Templates — all pages

**Domain folder:** `templates/`  
**Routes:** `/templates`, `/templates/new`, `/templates/:id/edit`, `/template/:id`, `/templates/stats`, `/templates/schedules`  
**Gate:** `MANAGE_TEMPLATES` (umbrella implies all; `TEMPLATES_*` narrow each route)

---

## Templates (list) — `/templates`

**Source:** `panel/frontend/src/features/templates/pages/Templates.tsx`  
**API:** `GET/POST /api/templates`, `POST /api/templates/url`, `PUT/DELETE /api/templates/{id}`, `GET /api/templates/{id}/download`

**Features:**
- List templates (`GET /api/templates`) — `ActionView`.
- Create template (`POST /api/templates`) — `ActionCreate`.
- Install from URL (`POST /api/templates/url`) — server-side fetch, SSRF-guarded.
- Edit template (`PUT /api/templates/{id}`) — `ActionEdit`.
- Delete template (`DELETE /api/templates/{id}`) — `ActionDelete`.
- Download template (`GET /api/templates/{id}/download`).
- TemplateForm sections: runtime, env, actions, healthcheck, labels, pages.
- Umbrella-or-action gate per route.

---

## TemplateForm — `/templates/new` and `/templates/:id/edit`

**Source:** `panel/frontend/src/features/templates/pages/TemplateForm.tsx`  
**API:** `POST /api/templates`, `PUT /api/templates/{id}`

**Features:**
- TemplateForm sections: runtime, env, actions, healthcheck, labels, pages.
- Pages section links Instance Pages library pages into `spec.pages[]`.
- New → `POST /api/templates` (`ActionCreate`); edit → `PUT /api/templates/{id}` (`ActionEdit`).
- Umbrella-or-action gate.

---

## TemplateDetail — `/template/:id`

**Source:** `panel/frontend/src/features/templates/pages/TemplateDetail.tsx`  
**API:** Template detail

**Features:**
- View a template's full deploy spec.
- Gated by `MANAGE_TEMPLATES`.

---

## TemplateStats — `/templates/stats`

**Source:** `panel/frontend/src/features/templates/pages/TemplateStats.tsx`  
**API:** `GET /api/templates` (aggregated)

**Features:**
- Aggregate template stats (usage count, by driver).
- Gated by `MANAGE_TEMPLATES`.

---

## TemplateSchedules — `/templates/schedules`

**Source:** `panel/frontend/src/features/templates/pages/TemplateSchedules.tsx`  
**API:** Template schedule endpoints

**Features:**
- List/create/edit/delete template schedules.
- Gated by `MANAGE_TEMPLATES`.
