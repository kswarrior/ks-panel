# Register

**Route:** `/auth/register`  
**Source:** `panel/frontend/src/features/auth/pages/Register.tsx`  
**Gate:** Public — gated server-side by the `register_allow` setting; disabled returns 403.  
**API:** `POST /api/auth/register`, `POST /api/auth/send-verify`, `GET /api/auth/flags`, `GET /api/auth/device-id`

## Purpose
Self-service account creation. Each step consults the `register_allow` / `verify_required` settings itself, so a disabled toggle short-circuits without an auth round-trip.

## Features
- Registration form (username, email, password) submitted to `POST /api/auth/register`.
- Per-device account limit enforced via the device-id cookie from `GET /api/auth/device-id`.
- Email verification flow: `POST /api/auth/send-verify` then `POST /api/auth/verify-email`.
- Short-circuits when verification is not required.
- Reads `register_allow` / `verify_required` flags to decide whether to render the form.
