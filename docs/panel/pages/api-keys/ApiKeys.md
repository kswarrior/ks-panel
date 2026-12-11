# ApiKeys

**Route:** `/api-keys`  
**Source:** `panel/frontend/src/features/api-keys/pages/ApiKeys.tsx`  
**Gate:** `MANAGE_API_KEYS`  
**API:** `GET/POST /api/api-keys`, `PUT/DELETE /api/api-keys/{id}` (admin cross-user); self-serve via `GET/POST/PUT/DELETE /api/me/api-keys`

## Purpose
Admin API key management across all users. `MANAGE_API_KEYS` umbrella implies every action; `API_KEYS_*` narrow each route. Unlike self-serve `/api/me/api-keys`, these operate on any user's keys.

## Features
- List all API keys (`GET /api/api-keys`) — `ActionView`.
- Create admin key (`POST /api/api-keys`) — `ActionCreate`.
- Update key (`PUT /api/api-keys/{id}`) — `ActionEdit`.
- Delete key (`DELETE /api/api-keys/{id}`) — `ActionDelete`.
- Admin can mint/revoke keys on anyone's behalf.
