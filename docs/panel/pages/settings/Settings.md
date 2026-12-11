# Settings — all pages

**Domain folder:** `settings/`  
**Routes:** `/settings`, `/settings/frontend-packages`, `/pages/:slug`  
**Gate:** `VIEW_SETTINGS` / `SETTINGS_EDIT` (settings); `MANAGE_FRONTEND_PACKAGES` (frontend packages); auth-only for panel pages (visibility enforced per-page server-side)

---

## Settings — `/settings`

**Source:** `panel/frontend/src/features/settings/pages/Settings.tsx`  
**API:** `GET|PUT /api/settings`, `POST|DELETE /api/settings/logo`, `POST|DELETE /api/settings/favicon`, `GET|PUT /api/authority`, `POST /api/authority/app/regenerate-secret`

**Features:**
- Panel settings (name, branding) — `VIEW_SETTINGS` (read) / `SETTINGS_EDIT` (write).
- Logo upload/delete — `SETTINGS_EDIT`.
- Favicon upload/delete — `SETTINGS_EDIT`.
- Authority page: SMTP, OAuth, OTP/SMS, TOTP, registration policy — same gates as Settings.
- TOTP app secret regeneration (edit-gated, returns secret once for QR code).

---

## FrontendPackages — `/settings/frontend-packages`

**Source:** `panel/frontend/src/features/settings/pages/FrontendPackages.tsx`  
**API:** `GET /api/frontend-packages`, `POST /api/frontend-packages/install-url|/upload`, `POST /api/frontend-packages/{id}/activate|/default`, `DELETE /api/frontend-packages/{id}`

**Features:**
- Install custom frontend packages from URL or upload.
- Activate/deactivate/remove packages.
- Gated by `MANAGE_FRONTEND_PACKAGES`.

---

## PanelPageView — `/pages/:slug`

**Source:** `panel/frontend/src/features/settings/pages/PanelPageView.tsx`  
**API:** `GET /api/panel-pages/nav`, `GET /api/panel-pages/slug/{slug}`, `GET|PUT|DELETE /api/panel-pages/{id}`

**Features:**
- Custom panel pages (About, Docs, …) from Settings > Pages.
- Auth-only gate on purpose: visibility enforced per page server-side (enabled + role allow-list), so any signed-in user may hold the route while the API 404s pages they must not see.
