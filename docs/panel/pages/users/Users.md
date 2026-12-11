# Users

**Route:** `/users`  
**Source:** `panel/frontend/src/features/users/pages/Users.tsx`  
**Gate:** `MANAGE_USERS`  
**API:** `GET/POST /api/users`, `PUT/DELETE /api/users/{id}`, `POST /api/users/{id}/suspend|unsuspend`

## Purpose
Admin user CRUD. `MANAGE_USERS` umbrella implies every action; granular `USERS_*` verbs narrow each route.

## Features
- List all users (`GET /api/users`) with create/view/edit/delete verbs.
- Create user (`POST /api/users`) — `ActionCreate`.
- Edit user (`PUT /api/users/{id}`) — `ActionEdit`.
- Delete user (`DELETE /api/users/{id}`) — `ActionDelete`.
- Suspend / unsuspend a user (`POST /api/users/{id}/suspend|unsuspend`).
- Umbrella-or-action gate: a role can be narrowed to just view or just create while the umbrella admin role keeps full access.
