# TemplateForm

**Route:** `/templates/new` and `/templates/:id/edit`  
**Source:** `panel/frontend/src/features/templates/pages/TemplateForm.tsx`  
**Gate:** `MANAGE_TEMPLATES`  
**API:** `POST /api/templates`, `PUT /api/templates/{id}`

## Purpose
Create or edit a template deploy spec.

## Features
- TemplateForm sections: runtime, env, actions, healthcheck, labels, pages.
- Pages section links Instance Pages library pages into `spec.pages[]`.
- New → `POST /api/templates` (`ActionCreate`); edit → `PUT /api/templates/{id}` (`ActionEdit`).
- Umbrella-or-action gate.
