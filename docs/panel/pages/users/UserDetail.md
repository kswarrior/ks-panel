# UserDetail

**Route:** `/user/:id`  
**Source:** `panel/frontend/src/features/users/pages/UserDetail.tsx`  
**Gate:** `MANAGE_USERS`  
**API:** `GET /api/users/{id}` (via list/detail)

## Purpose
Read-only detail view for a single user account.

## Features
- View a single user's profile and role membership.
- Gated by `MANAGE_USERS` (umbrella or `USERS_VIEW`).
