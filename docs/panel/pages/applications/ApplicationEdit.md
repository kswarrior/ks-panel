# ApplicationEdit

**Route:** `/applications/new` and `/applications/:id/edit`  
**Source:** `panel/frontend/src/features/applications/pages/ApplicationEdit.tsx`  
**Gate:** `MANAGE_APPLICATIONS`  
**API:** `POST /api/applications`, `PUT /api/applications/{id}`

## Purpose
Create or edit an application definition.

## Features
- New application → `POST /api/applications` (`ActionCreate`).
- Edit application → `PUT /api/applications/{id}` (`ActionEdit`).
- Umbrella-or-action gate.
