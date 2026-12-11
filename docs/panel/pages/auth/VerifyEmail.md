# Verify Email

**Route:** `/auth/verify-email`  
**Source:** `panel/frontend/src/features/auth/pages/VerifyEmail.tsx`  
**Gate:** Public — no session required.  
**API:** `POST /api/auth/verify-email`

## Purpose
Email verification step of the registration flow. Verifies the code sent via `POST /api/auth/send-verify`.

## Features
- Submit verification code to `POST /api/auth/verify-email`.
- Success redirects to login; failure shows the server error.
- Used only when `verify_required` is enabled.
