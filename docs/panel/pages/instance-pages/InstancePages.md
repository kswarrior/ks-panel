# Instance Pages — all pages

**Domain folder:** `instance-pages/`  
**Routes:** `/instance-pages`, `/instance-pages/studio`, `/instance-pages/:id/studio`, `/instance-pages/:id`, `/instance-pages/stats`, `/instance-pages/schedules`  
**Gate:** `MANAGE_INSTANCE_PAGES` (umbrella implies all; `INSTANCE_PAGES_*` narrow each route)

---

## InstancePages (library) — `/instance-pages`

**Source:** `panel/frontend/src/features/instance-pages/pages/InstancePages.tsx`  
**API:** `GET/POST /api/instance-pages`, `POST /api/instance-pages/bulk`, `POST /api/instance-pages/execute-action|execute-module-action`, `GET/PUT/DELETE /api/instance-pages/kv`, import/local/marketplace, link, build, bundle

**Features:**
- List instance pages (`GET /api/instance-pages`) — `ActionView`.
- Bulk create (`POST /api/instance-pages/bulk`) — fast-path for "Select all visible → Import".
- Execute custom page action (`POST /api/instance-pages/execute-action`) — access resolved from body's `instance_id`.
- Execute module action (`POST /api/instance-pages/execute-module-action`).
- Per-page server KV store (`GET/PUT/DELETE /api/instance-pages/kv`) — migration 078.
- Import: file/URL/marketplace/local; resync marketplace (`POST /api/instance-pages/import/marketplace/resync`).
- Marketplace (`GET /api/instance-pages/marketplace`), local (`GET /api/instance-pages/local`).
- Link page into templates (`POST /api/instance-pages/{id}/link`).
- Execute page action against instance (`POST /api/instance-pages/{id}/actions`) — proxies to edge page-action endpoint.
- Build React page (`POST /api/instance-pages/{id}/build`); serve bundle (`GET .../bundle.js|bundle.css`).
- Umbrella-or-action gate per route; `MANAGE_INSTANCE_PAGES` implies all.

---

## InstancePageDetail — `/instance-pages/:id`

**Source:** `panel/frontend/src/features/instance-pages/pages/InstancePageDetail.tsx`  
**API:** `GET /api/instance-pages/{id}`

**Features:**
- View an instance page's full definition.
- Gated by `MANAGE_INSTANCE_PAGES`.

---

## InstancePageStudio — `/instance-pages/studio` and `/instance-pages/:id/studio`

**Source:** `panel/frontend/src/features/instance-pages/pages/InstancePageStudio.tsx`  
**API:** Instance pages CRUD + build + marketplace import

**Features:**
- Create/edit instance pages (html/markdown/blocks/react content types).
- Sub-pages editor, components editor, actions editor (allow-list checked), preview.
- KSPageSDK contract preview (`window.KSPageSDK`: runAction, fetchPanel, shell/readFile/writeFile/listFiles, navigate, toast/confirm/modal, chart, markdown, storage, kv, connectWS).
- Build React pages into executable bundle.
- Import from marketplace URL.
- Theme head (`ks_theme_head.html`) for sandboxed iframe HTML pages.

---

## InstancePageStats — `/instance-pages/stats`

**Source:** `panel/frontend/src/features/instance-pages/pages/InstancePageStats.tsx`  
**API:** Instance pages list aggregated

**Features:**
- Aggregate instance page stats.
- Gated by `MANAGE_INSTANCE_PAGES`.

---

## InstancePageSchedules — `/instance-pages/schedules`

**Source:** `panel/frontend/src/features/instance-pages/pages/InstancePageSchedules.tsx`  
**API:** Instance page schedule endpoints

**Features:**
- List/create/edit/delete instance page schedules.
- Gated by `MANAGE_INSTANCE_PAGES`.
