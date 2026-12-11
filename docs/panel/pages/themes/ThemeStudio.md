# ThemeStudio

**Route:** `/themes/studio`  
**Source:** `panel/frontend/src/features/themes/pages/ThemeStudio.tsx`  
**Gate:** `MANAGE_THEMES`  
**API:** Theme CRUD + revisions + assignments

## Purpose
Theme Studio editor: visual theme customization with live preview.

## Features
- Theme controls: accent, background, button, card, typography, sidebar, etc.
- Active theme baked into YAML-page iframes as CSS vars.
- Tokens: `--ks-*` CSS variables.
- Revisions + rollback.
- Scope bindings / assignments.
