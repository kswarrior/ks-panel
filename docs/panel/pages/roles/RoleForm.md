# RoleForm

**Route:** `/roles/new` and `/roles/:id/edit`  
**Source:** `panel/frontend/src/features/roles/pages/RoleForm.tsx`  
**Gate:** `MANAGE_ROLES`  
**API:** `POST /api/roles`, `PUT /api/roles/{id}`, `GET /api/permissions`, `GET /api/roles/providers`

## Purpose
Create or edit a role, including its permission key set and allowed authorities.

## Features
- New role form → `POST /api/roles` (`ActionCreate`).
- Edit role form → `PUT /api/roles/{id}` (`ActionEdit`).
- Permission picker backed by `GET /api/permissions`.
- Allowed-authorities picker backed by `GET /api/roles/providers`.
- Umbrella-or-action gate.
