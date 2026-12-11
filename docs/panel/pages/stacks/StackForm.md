# StackForm

**Route:** `/stacks/new`  
**Source:** `panel/frontend/src/features/stacks/pages/StackForm.tsx`  
**Gate:** `MANAGE_STACKS`  
**API:** `POST /api/stacks`, `POST /api/stacks/url`

## Purpose
Create a stack from the catalog or from a URL manifest.

## Features
- New stack → `POST /api/stacks` (`ActionCreate`).
- Install from URL → `POST /api/stacks/url`.
- Umbrella-or-action gate.
