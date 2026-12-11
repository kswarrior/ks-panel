# ApplicationConfigure

**Route:** `/applications/:id/configure`  
**Source:** `panel/frontend/src/features/applications/pages/ApplicationConfigure.tsx`  
**Gate:** `MANAGE_APPLICATIONS` (`APPLICATIONS_CONFIGURE`)  
**API:** `POST /api/applications/{id}/env`, secrets

## Purpose
Configure an application installation: env vars and secrets.

## Features
- Set application env (`POST /api/applications/{id}/env`).
- Manage secrets (`APPLICATIONS_SECRETS`).
- Gated by `APPLICATIONS_CONFIGURE` or `APPLICATIONS_EDIT`.
