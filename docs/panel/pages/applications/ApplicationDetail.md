# ApplicationDetail

**Route:** `/application/:id`  
**Source:** `panel/frontend/src/features/applications/pages/ApplicationDetail.tsx`  
**Gate:** `MANAGE_APPLICATIONS`  
**API:** Application detail

## Purpose
Read-only detail view for a single application: manifest, grants, installations, runs.

## Features
- View application metadata and requested capabilities.
- Gated by `MANAGE_APPLICATIONS`.
