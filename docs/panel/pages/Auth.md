# Auth — all pages

**Domain folder:** `auth/`  
**Routes:** `/auth/login`, `/auth/register`, `/auth/verify-email`  
**Gate:** Public — no session required (anonymous first paint). Server-side gating by settings (`register_allow`, `verify_required`).

---

## Login — `/auth/login`

**Source:** `panel/frontend/src/features/auth/pages/Login.tsx`  
**API:** `POST /api/auth/login`, `POST /api/auth/switch-login`, `POST /api/auth/logout`, `GET /api/auth/flags`, `GET /api/csrf-token`, `GET /api/settings/panel-name`, `GET /api/themes`, `GET /api/settings/panel-logo`, `GET /api/settings/favicon`, `GET /api/authority/branding`, `GET /api/auth/oauth/providers`, `GET /api/auth/oauth/{provider}/start`, `GET|POST /api/auth/oauth/{provider}/callback`, `GET /api/auth/device-id`

**Features:**
- Email/password login with "switch login" (adds a second account without clobbering the primary HttpOnly session cookie).
- "Create new account" link shown only when `register_allow` is enabled (read from `GET /api/auth/flags`).
- OAuth "Sign in with …" buttons rendered from `GET /api/auth/oauth/providers` (Google, Apple, etc.).
- CSRF token fetched from `GET /api/csrf-token` and sent as `X-CSRF-Token` on the mutating POST.
- Panel name / logo / favicon / authority branding read publicly so the page is themed on first paint.
- OAuth start/callback flows (`/api/auth/oauth/{provider}/start|callback`); Apple answers via POST callback.
- Device-id cookie minted via `GET /api/auth/device-id` for the per-device account limit.
- Email-verification nudge when `verify_required` is on.

---

## Register — `/auth/register`

**Source:** `panel/frontend/src/features/auth/pages/Register.tsx`  
**API:** `POST /api/auth/register`, `POST /api/auth/send-verify`, `GET /api/auth/flags`, `GET /api/auth/device-id`

**Features:**
- Registration form (username, email, password) submitted to `POST /api/auth/register`.
- Per-device account limit enforced via the device-id cookie from `GET /api/auth/device-id`.
- Email verification flow: `POST /api/auth/send-verify` then `POST /api/auth/verify-email`.
- Short-circuits when verification is not required.
- Reads `register_allow` / `verify_required` flags to decide whether to render the form.

---

## Verify Email — `/auth/verify-email`

**Source:** `panel/frontend/src/features/auth/pages/VerifyEmail.tsx`  
**API:** `POST /api/auth/verify-email`

**Features:**
- Submit verification code to `POST /api/auth/verify-email`.
- Success redirects to login; failure shows the server error.
- Used only when `verify_required` is enabled.
