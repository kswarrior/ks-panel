# InstancePageStudio

**Route:** `/instance-pages/studio` and `/instance-pages/:id/studio`  
**Source:** `panel/frontend/src/features/instance-pages/pages/InstancePageStudio.tsx`  
**Gate:** `MANAGE_INSTANCE_PAGES`  
**API:** Instance pages CRUD + build + marketplace import

## Purpose
Instance Pages Studio: create/edit/test/preview/import/export instance pages. Sub-editors for Main page, Sub-pages, Components, Actions, Preview.

## Features
- Create/edit instance pages (html/markdown/blocks/react content types).
- Sub-pages editor, components editor, actions editor (allow-list checked), preview.
- KSPageSDK contract preview (`window.KSPageSDK`: runAction, fetchPanel, shell/readFile/writeFile/listFiles, navigate, toast/confirm/modal, chart, markdown, storage, kv, connectWS).
- Build React pages into executable bundle.
- Import from marketplace URL.
- Theme head (`ks_theme_head.html`) for sandboxed iframe HTML pages.
