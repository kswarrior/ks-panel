# Users — all pages

**Domain folder:** `users/`  
**Routes:** `/users`, `/users/new`, `/users/:id/edit`, `/user/:id`, `/users/stats`, `/users/schedules`  
**Gate:** `MANAGE_USERS` (umbrella implies all; `USERS_*` narrow each route)

---

## Users (list) — `/users`

**Source:** `panel/frontend/src/features/users/pages/Users.tsx`  
**API:** `GET/POST /api/users`, `PUT/DELETE /api/users/{id}`, `POST /api/users/{id}/suspend|unsuspend`

**Features:**
- List all users (`GET /api/users`) with create/view/edit/delete verbs.
- Create user (`POST /api/users`) — `ActionCreate`.
- Edit user (`PUT /api/users/{id}`) — `ActionEdit`.
- Delete user (`DELETE /api/users/{id}`) — `ActionDelete`.
- Suspend / unsuspend a user (`POST /api/users/{id}/suspend|unsuspend`).
- Umbrella-or-action gate: a role can be narrowed to just view or just create while the umbrella admin role keeps full access.

---

## UserForm — `/users/new` and `/users/:id/edit`

**Source:** `panel/frontend/src/features/users/pages/UserForm.tsx`  
**API:** `POST /api/users`, `PUT /api/users/{id}`

**Features:**
- New user form at `/users/new` → `POST /api/users` (`ActionCreate`).
- Edit user form at `/users/:id/edit` → `PUT /api/users/{id}` (`ActionEdit`).
- Shared with `UserDetail`/`UserStats`/`UserSchedules` navigation.

---

## UserDetail — `/user/:id`

**Source:** `panel/frontend/src/features/users/pages/UserDetail.tsx`  
**API:** `GET /api/users/{id}` (via list/detail)

**Features:**
- View a single user's profile and role membership.
- Gated by `MANAGE_USERS` (umbrella or `USERS_VIEW`).

---

## UserStats — `/users/stats`

**Source:** `panel/frontend/src/features/users/pages/UserStats.tsx`  
**API:** `GET /api/users` (aggregated)

**Features:**
- Aggregate user stats rendered from the users list.
- Gated by `MANAGE_USERS`.

---

## UserSchedules — `/users/schedules`

**Source:** `panel/frontend/src/features/users/pages/UserSchedules.tsx`  
**API:** User schedule endpoints

**Features:**
- List/create/edit/delete user schedules.
- Gated by `MANAGE_USERS`.
