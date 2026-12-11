# Roles — all pages

**Domain folder:** `roles/`  
**Routes:** `/roles`, `/roles/new`, `/roles/:id/edit`, `/role/:id`, `/roles/stats`, `/roles/schedules`  
**Gate:** `MANAGE_ROLES` (umbrella implies all; `ROLES_*` narrow each route)

---

## Roles (list) — `/roles`

**Source:** `panel/frontend/src/features/roles/pages/Roles.tsx`  
**API:** `GET/POST /api/roles`, `PUT/DELETE /api/roles/{id}`, `GET /api/permissions`, `GET /api/roles/providers`

**Features:**
- List roles (`GET /api/roles`) — `ActionView`.
- Create role (`POST /api/roles`) — `ActionCreate`.
- Edit role (`PUT /api/roles/{id}`) — `ActionEdit`.
- Delete role (`DELETE /api/roles/{id}`) — `ActionDelete`.
- Permissions listing for the role editor (`GET /api/permissions`) — umbrella-or-view gate.
- Authorized providers picker (`GET /api/roles/providers`) — returns admin-enabled provider ids + labels + kind.
- Umbrella-or-action gate per route.

---

## RoleForm — `/roles/new` and `/roles/:id/edit`

**Source:** `panel/frontend/src/features/roles/pages/RoleForm.tsx`  
**API:** `POST /api/roles`, `PUT /api/roles/{id}`, `GET /api/permissions`, `GET /api/roles/providers`

**Features:**
- New role form → `POST /api/roles` (`ActionCreate`).
- Edit role form → `PUT /api/roles/{id}` (`ActionEdit`).
- Permission picker backed by `GET /api/permissions`.
- Allowed-authorities picker backed by `GET /api/roles/providers`.
- Umbrella-or-action gate.

---

## RoleDetail — `/role/:id`

**Source:** `panel/frontend/src/features/roles/pages/RoleDetail.tsx`  
**API:** `GET /api/roles/{id}`

**Features:**
- View a role's permissions and authority grants.
- Gated by `MANAGE_ROLES`.

---

## RoleStats — `/roles/stats`

**Source:** `panel/frontend/src/features/roles/pages/RoleStats.tsx`  
**API:** `GET /api/roles` (aggregated)

**Features:**
- Aggregate role stats.
- Gated by `MANAGE_ROLES`.

---

## RoleSchedules — `/roles/schedules`

**Source:** `panel/frontend/src/features/roles/pages/RoleSchedules.tsx`  
**API:** Role schedule endpoints

**Features:**
- List/create/edit/delete role schedules.
- Gated by `MANAGE_ROLES`.
