# RoleDetail

**Route:** `/role/:id`  
**Source:** `panel/frontend/src/features/roles/pages/RoleDetail.tsx`  
**Gate:** `MANAGE_ROLES`  
**API:** Role detail via `GET /api/roles/{id}`

## Purpose
Read-only detail view for a single role: its permission keys and allowed authorities.

## Features
- View a role's permissions and authority grants.
- Gated by `MANAGE_ROLES`.
