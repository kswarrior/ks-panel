# ApiKeyForm

**Route:** `/api-keys/new` and `/api-keys/:id/edit`  
**Source:** `panel/frontend/src/features/api-keys/pages/ApiKeyForm.tsx`  
**Gate:** `MANAGE_API_KEYS`  
**API:** `POST /api/api-keys`, `PUT /api/api-keys/{id}`

## Purpose
Create or edit an API key. Reused for new and edit.

## Features
- New API key → `POST /api/api-keys` (`ActionCreate`).
- Edit API key → `PUT /api/api-keys/{id}` (`ActionEdit`).
- Umbrella-or-action gate.
