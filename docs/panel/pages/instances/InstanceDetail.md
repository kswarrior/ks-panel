# InstanceDetail

**Route:** `/instances/:id/*` (shell)  
**Source:** `panel/frontend/src/features/instances/pages/InstanceDetail.tsx`  
**Gate:** `RequireAuth` + instance access (owner / `INSTANCES_ALL` / linked subuser)  
**API:** `GET /api/instances/{id}`, `GET /api/instances/{id}/access`

## Purpose
Instance panel shell + dynamic page resolver. Most instance sub-pages are CUSTOM pages (html/markdown/blocks) imported from the Instance Pages library into the instance's `spec.pages`. This module keeps the shell (`InstancePanel`) and the resolver (`InstanceDynamicPage`).

## Features
- `InstancePanel` shell: syncs the instance's own config snapshot into the global sidebar nav context; renders `<Outlet />` for the active sub-page.
- Mod Engine v2 slot injection (`instance.detail.tabs`) above the page content.
- `InstanceDynamicPage` resolves the URL slug against the instance's deploy-time `spec` and renders `CustomPageView`.
- Native built-ins (not custom `spec.pages`): Terminal, Files, Ports, Users, Databases, Automation, SFTP — each gated by its instance permission key and control-page flag.
- Control pages (details/monitoring/manage/activity) render sections of the former Overview as real pages.
- Custom slug allowed only when the instance's config lists it in `pages`; empty-by-default means no pages.
- Home uses slug `.` and renders at the index route when its page row was imported.
- SFTP card rendered before the whitelist check (masked dial params; Enable/Rotate/Disable gated behind `INSTANCES_EDIT`|`MANAGE_INSTANCES`).
- Custom-page view permission (migration 094): SPA-side mirror of backend row stripping for direct URL access.
- Instance context for the custom-page SDK: id, name, kind, status, template, node, owner, config, external_id, install state, display_name, icon, color.
