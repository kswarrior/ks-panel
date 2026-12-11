# ModScreen

**Route:** `/mods/view/:slug/*`  
**Source:** `panel/frontend/src/features/mods/pages/ModScreen.tsx`  
**Gate:** `ACCESS_ADMIN_PANEL`  
**API:** Mod slot assets

## Purpose
Mod-provided full-screen pages (M15). An active mod declaring a `mod.screen` slot renders here; the Sidebar "Mods" section links to it.

## Features
- Render mod screen at `/mods/view/<slug>/<path>`.
- Gated by `ACCESS_ADMIN_PANEL` (same gate the slots API enforces).
