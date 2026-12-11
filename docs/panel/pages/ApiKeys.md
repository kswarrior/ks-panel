# API Keys — all pages

**Domain folder:** `api-keys/`  
**Routes:** `/api-keys`, `/api-keys/new`, `/api-keys/:id/edit`, `/api-key/:id`, `/api-keys/stats`, `/api-keys/schedules`  
**Gate:** `MANAGE_API_KEYS` (admin cross-user); self-serve via `/api/me/api-keys` with `VIEW_ACCOUNT`

---

## ApiKeys (admin list) — `/api-keys`

**Source:** `panel/frontend/src/features/api-keys/pages/ApiKeys.tsx`  
**API:** `GET/POST /api/api-keys`, `PUT/DELETE /api/api-keys/{id}` (admin); self-serve `GET/POST/PUT/DELETE /api/me/api-keys`

**Features:**
- List all API keys (`GET /api/api-keys`) — `ActionView`.
- Create admin key (`POST /api/api-keys`) — `ActionCreate`.
- Update key (`PUT /api/api-keys/{id}`) — `ActionEdit`.
- Delete key (`DELETE /api/api-keys/{id}`) — `ActionDelete`.
- Admin can mint/revoke keys on anyone's behalf.
- Self-serve keys at `/api/me/api-keys` (account umbrella).

---

## ApiKeyForm — `/api-keys/new` and `/api-keys/:id/edit`

**Source:** `panel/frontend/src/features/api-keys/pages/ApiKeyForm.tsx`  
**API:** `POST /api/api-keys`, `PUT /api/api-keys/{id}`

**Features:**
- New API key → `POST /api/api-keys` (`ActionCreate`).
- Edit API key → `PUT /api/api-keys/{id}` (`ActionEdit`).
- Umbrella-or-action gate.

---

## ApiKeyDetail — `/api-key/:id`

**Source:** `panel/frontend/src/features/api-keys/pages/ApiKeyDetail.tsx`  
**API:** Key detail

**Features:**
- View an API key's metadata and granted capabilities.
- Gated by `MANAGE_API_KEYS`.

---

## ApiKeyStats — `/api-keys/stats`

**Source:** `panel/frontend/src/features/api-keys/pages/ApiKeyStats.tsx`  
**API:** `GET /api/api-keys` (aggregated)

**Features:**
- Aggregate API key stats.
- Gated by `MANAGE_API_KEYS`.

---

## ApiKeySchedules — `/api-keys/schedules`

**Source:** `panel/frontend/src/features/api-keys/pages/ApiKeySchedules.tsx`  
**API:** API key schedule endpoints

**Features:**
- List/create/edit/delete API key schedules.
- Gated by `MANAGE_API_KEYS`.
