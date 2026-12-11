# StackDetail

**Route:** `/stack/:id`  
**Source:** `panel/frontend/src/features/stacks/pages/StackDetail.tsx`  
**Gate:** `MANAGE_STACKS`  
**API:** Stack detail

## Purpose
Read-only detail view for a single stack: catalog entry, grants, activation state.

## Features
- View stack metadata and granted capabilities.
- Gated by `MANAGE_STACKS`.
