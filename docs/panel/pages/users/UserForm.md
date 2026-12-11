# UserForm

**Route:** `/users/new` and `/users/:id/edit`  
**Source:** `panel/frontend/src/features/users/pages/UserForm.tsx`  
**Gate:** `MANAGE_USERS`  
**API:** `POST /api/users`, `PUT /api/users/{id}`

## Purpose
Create or edit a user account. Same form reused for new and edit; the `id` segment decides create vs. update.

## Features
- New user form at `/users/new` → `POST /api/users` (`ActionCreate`).
- Edit user form at `/users/:id/edit` → `PUT /api/users/{id}` (`ActionEdit`).
- Shared with `UserDetail`/`UserStats`/`UserSchedules` navigation.
