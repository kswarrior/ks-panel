# StackFiles

**Route:** `/stack/:id/files`  
**Source:** `panel/frontend/src/features/stacks/pages/StackFiles.tsx`  
**Gate:** `MANAGE_STACKS`  
**API:** `GET/POST /api/stacks/{id}/files`, `GET /api/stacks/{id}/files/read|download`, `POST /api/stacks/{id}/files/upload`

## Purpose
Stack workdir file manager (Studio Files tab + Detail Files section).

## Features
- List/read/download/mutate/upload files in the stack workdir.
- Gated by `MANAGE_STACKS` (view for reads, edit for writes).
