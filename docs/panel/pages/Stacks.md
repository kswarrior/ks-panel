# Stacks — all pages

**Domain folder:** `stacks/`  
**Routes:** `/stacks`, `/stacks/new`, `/stack/:id`, `/stack/:id/files`, `/stacks/:slug/*`, `/stacks/stats`, `/stacks/schedules`  
**Gate:** `MANAGE_STACKS` (umbrella implies all; `STACKS_*` narrow each route); `ACCESS_ADMIN_PANEL` for nav/assets

---

## Stacks (catalog) — `/stacks`

**Source:** `panel/frontend/src/features/stacks/pages/Stacks.tsx`  
**API:** `GET/POST /api/stacks`, `POST /api/stacks/url`, nav, engine, grants, activate/deactivate, install/reinstall, probe/rotate-token/pairing, op console, files

**Features:**
- List stacks (`GET /api/stacks`) — `ActionView`.
- Create stack (`POST /api/stacks`) — `ActionCreate`.
- Install from URL (`POST /api/stacks/url`).
- Nav (`GET /api/stacks/nav`) — `ACCESS_ADMIN_PANEL`.
- Engine status (`GET /api/stacks/engine`), enable/disable (`PUT /api/stacks/engine`).
- Grants (`PUT /api/stacks/{id}/grants`), activate/deactivate, install/reinstall.
- Remote pairing: probe (`POST .../probe`), rotate-token (`POST .../rotate-token`), pairing (`GET .../pairing`).
- Async op console: start/poll/stop (`POST/GET/POST .../op/{op|job|stop}`).
- Workdir file manager: list/read/download/mutate/upload (`/{id}/files`).
- UI/page/SDK serving: `/api/stacks/v1/ui/{slug}/*`, `/api/stacks/v1/pages/{slug}`, `/api/stacks/v1/ks-stack-sdk.js`.
- Stack detail, files (`/stack/:id/files`), view (`/stacks/:slug/*`).
- Phase-0 serves catalog lifecycle; sidecar supervisor + UI/api proxy in Phase-2.

---

## StackForm — `/stacks/new`

**Source:** `panel/frontend/src/features/stacks/pages/StackForm.tsx`  
**API:** `POST /api/stacks`, `POST /api/stacks/url`

**Features:**
- New stack → `POST /api/stacks` (`ActionCreate`).
- Install from URL → `POST /api/stacks/url`.
- Umbrella-or-action gate.

---

## StackDetail — `/stack/:id`

**Source:** `panel/frontend/src/features/stacks/pages/StackDetail.tsx`  
**API:** Stack detail

**Features:**
- View stack metadata and granted capabilities.
- Gated by `MANAGE_STACKS`.

---

## StackFiles — `/stack/:id/files`

**Source:** `panel/frontend/src/features/stacks/pages/StackFiles.tsx`  
**API:** `GET/POST /api/stacks/{id}/files`, `GET /api/stacks/{id}/files/read|download`, `POST /api/stacks/{id}/files/upload`

**Features:**
- List/read/download/mutate/upload files in the stack workdir.
- Gated by `MANAGE_STACKS` (view for reads, edit for writes).

---

## StackView — `/stacks/:slug/*`

**Source:** `panel/frontend/src/features/stacks/pages/StackView.tsx`  
**API:** Stack UI serving (`/api/stacks/v1/ui/{slug}/*`)

**Features:**
- Serve stack UI bundle/pages/SDK.
- Inactive stacks 404 inside handlers.
- Gated by `MANAGE_STACKS`.

---

## StackStats — `/stacks/stats`

**Source:** `panel/frontend/src/features/stacks/pages/StackStats.tsx`  
**API:** Stacks list aggregated

**Features:**
- Aggregate stack stats.
- Gated by `MANAGE_STACKS`.

---

## StackSchedules — `/stacks/schedules`

**Source:** `panel/frontend/src/features/stacks/pages/StackSchedules.tsx`  
**API:** Stack schedule endpoints

**Features:**
- List/create/edit/delete stack schedules.
- Gated by `MANAGE_STACKS`.
