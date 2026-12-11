# Account

**Route:** `/account`  
**Source:** `panel/frontend/src/features/account/pages/Account.tsx`  
**Gate:** `VIEW_ACCOUNT`  
**API:** `GET/PUT /api/me/profile`, `POST/DELETE /api/me/avatar`, `POST/DELETE /api/me/banner`, `GET/PUT/DELETE /api/me/theme-settings`, `GET /api/me`

## Purpose
Self-service Discord-like profile page. Scalar fields + social links via PUT (JSON); avatar/banner uploads via multipart on dedicated endpoints so the JSON path stays lean.

## Features
- Edit profile scalar fields (about, social links, accent color) via `PUT /api/me/profile`.
- Permission model: `VIEW_ACCOUNT` umbrella implies every customization sub-cap; narrowed roles can hold `ACCOUNT_EDIT_BANNER` / `ACCOUNT_EDIT_ABOUT` / `ACCOUNT_EDIT_ACCENT` / `ACCOUNT_USE_AVATAR_SYMBOL` / `ACCOUNT_UPLOAD_AVATAR` instead.
- Field-level enforcement: a role with only `ACCOUNT_EDIT_BANNER` cannot ship a bio change on the same PUT (handler rejects with 403).
- Avatar upload/delete via multipart: `POST /api/me/avatar`, `DELETE /api/me/avatar` (gate: `VIEW_ACCOUNT` OR `ACCOUNT_UPLOAD_AVATAR`).
- Banner upload/delete via multipart: `POST /api/me/banner`, `DELETE /api/me/banner` (gate: `VIEW_ACCOUNT` OR `ACCOUNT_EDIT_BANNER`).
- Theme settings per theme: `GET/PUT/DELETE /api/me/theme-settings/{themeId}`.
