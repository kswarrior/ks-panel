# InstancePages

**Route:** `/instance-pages`  
**Source:** `panel/frontend/src/features/instance-pages/pages/InstancePages.tsx`  
**Gate:** `MANAGE_INSTANCE_PAGES`  
**API:** `GET/POST /api/instance-pages`, `POST /api/instance-pages/bulk`, `POST /api/instance-pages/execute-action|execute-module-action`, `GET/PUT/DELETE /api/instance-pages/kv`, import/local/marketplace, link, build, bundle

## Purpose
Admin instance-pages management: reusable page definitions (HTML/markdown/blocks/react) referenced by templates to provide custom sidebar pages on the instance panel.

## Features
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
