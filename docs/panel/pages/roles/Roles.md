# Roles

**Route:** `/roles`  
**Source:** `panel/frontend/src/features/roles/pages/Roles.tsx`  
**Gate:** `MANAGE_ROLES`  
**API:** `GET/POST /api/roles`, `PUT/DELETE /api/roles/{id}`, `GET /api/permissions`, `GET /api/roles/providers`

## Purpose
Admin role CRUD. Each role carries a set of permission keys (umbrella + granular). The roles form renders its "allowed authorities" picker from the authority provider inventory.

## Features
- List roles (`GET /api/roles`) — `ActionView`.
- Create role (`POST /api/roles`) — `ActionCreate`.
- Edit role (`PUT /api/roles/{id}`) — `ActionEdit`.
- Delete role (`DELETE /api/roles/{id}`) — `ActionDelete`.
- Permissions listing for the role editor (`GET /api/permissions`) — umbrella-or-view gate.
- Authorized providers picker (`GET /api/roles/providers`) — returns admin-enabled provider ids + labels + kind.
- Umbrella-or-action gate per route.
