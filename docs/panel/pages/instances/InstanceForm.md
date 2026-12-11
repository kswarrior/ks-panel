# InstanceForm

**Route:** `/instances/new` (index)  
**Source:** `panel/frontend/src/features/instances/pages/InstanceForm.tsx` (via `DeployFormShell`)  
**Gate:** `MANAGE_INSTANCES`  
**API:** `POST /api/instances` (deploy), template reads

## Purpose
Deploy a new instance from a template. Wraps `InstanceForm` inside `DeployFormShell` with the advanced options sub-route.

## Features
- Choose a template from the catalog.
- Configure deploy-time spec: runtime, env, actions, healthcheck, labels, pages (TemplateForm sections).
- Select the target edge node.
- Instance page selection: link pages from the Instance Pages library into `template.spec.pages[]`; snapshot into `instance.config` at deploy.
- Advanced options sub-route (`/instances/new/advanced`).
- Submit → `POST /api/instances` (deploy) which calls the edge lifecycle deploy RPC.
- Gated by `MANAGE_INSTANCES` (`ActionCreate`).
