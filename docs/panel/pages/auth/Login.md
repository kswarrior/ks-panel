# Login

**Route:** `/auth/login`  
**Source:** `panel/frontend/src/features/auth/pages/Login.tsx`  
**Gate:** Public — no session required (anonymous first paint).  
**API:** `POST /api/auth/login`, `GET /api/auth/flags`, `GET /api/csrf-token`, `GET /api/settings/panel-name`, `GET /api/themes`, `GET /api/settings/panel-logo`, `GET /api/settings/favicon`, `GET /api/authority/branding`, `GET /api/auth/oauth/providers`

## Purpose
Anonymous entry page. Renders before a session exists so the login page can paint the panel brand, theme, and available sign-in methods without an auth round-trip.

## Features
- Email/password login with "switch login" (adds a second account without clobbering the primary HttpOnly session cookie).
- "Create new account" link shown only when `register_allow` is enabled (read from `GET /api/auth/flags`).
- OAuth "Sign in with …" buttons rendered from `GET /api/auth/oauth/providers` (Google, Apple, etc.).
- CSRF token fetched from `GET /api/csrf-token` and sent as `X-CSRF-Token` on the mutating POST.
- Panel name / logo / favicon / authority branding read publicly so the page is themed on first paint.
- OAuth start/callback flows (`/api/auth/oauth/{provider}/start|callback`); Apple answers via POST callback.
- Device-id cookie minted via `GET /api/auth/device-id` for the per-device account limit.
- Email-verification nudge when `verify_required` is on.
