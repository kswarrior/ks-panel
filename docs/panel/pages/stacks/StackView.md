# StackView

**Route:** `/stacks/:slug/*`  
**Source:** `panel/frontend/src/features/stacks/pages/StackView.tsx`  
**Gate:** `MANAGE_STACKS`  
**API:** Stack UI serving (`/api/stacks/v1/ui/{slug}/*`)

## Purpose
Render an activated stack's mounted UI (dashboard/tool) under its proxy root.

## Features
- Serve stack UI bundle/pages/SDK.
- Inactive stacks 404 inside handlers.
- Gated by `MANAGE_STACKS`.
