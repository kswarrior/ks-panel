# ModDetail

**Route:** `/mod/:id`  
**Source:** `panel/frontend/src/features/mods/pages/ModDetail.tsx`  
**Gate:** `MANAGE_MODS`  
**API:** Mod detail

## Purpose
Read-only detail view for a single mod: manifest, granted capabilities, status, logs.

## Features
- View mod metadata, grants, and lifecycle state.
- Gated by `MANAGE_MODS`.
