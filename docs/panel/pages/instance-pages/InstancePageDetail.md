# InstancePageDetail

**Route:** `/instance-pages/:id`  
**Source:** `panel/frontend/src/features/instance-pages/pages/InstancePageDetail.tsx`  
**Gate:** `MANAGE_INSTANCE_PAGES`  
**API:** `GET /api/instance-pages/{id}`

## Purpose
Read-only detail view for a single instance page: content type, actions, components, sub-pages, template links.

## Features
- View an instance page's full definition.
- Gated by `MANAGE_INSTANCE_PAGES`.
