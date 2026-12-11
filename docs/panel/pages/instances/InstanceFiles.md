# InstanceFiles

**Route:** `/instances/:id/files`  
**Source:** `panel/frontend/src/features/instances/pages/InstanceFiles.tsx`  
**Gate:** `InstPermFileRead` (read) / `InstPermFileCreate` (upload-from-URL)  
**API:** `GET/POST/DELETE /api/instances/{id}/files`, `GET /api/instances/{id}/files/read`, `POST /api/instances/{id}/files/url`

## Purpose
Native built-in file manager: read/write/list/stat/search, code editor with syntax highlighting, image preview, upload (drag/drop, folder, from-URL), archive/extract (cancellable async jobs), chmod, copy/move/delete, bulk operations.

## Features
- Directory listing with breadcrumbs, sort (name/size/mod_time), show-hidden toggle, limit (200).
- File kinds with glyphs: folder, image, code, text, archive, binary.
- Open text/code files in a lazy-loaded `FileCodeEditor` (Monaco-based) with syntax highlighting via `languageForFile`; multiple editor tabs; unsaved-change warnings; save with "file changed on disk" detection (mtime check) and overwrite confirm.
- Read file size cap (`MAX_EDITOR_BYTES`); larger files download instead.
- Image preview modal; copy file contents to clipboard.
- Create new file/folder (policy-gated: `allowWrite`/`allowMkdir`).
- Rename, copy-to, chmod (octal `[0-7]{3,4}` ≤ `0o777`), delete (single + bulk).
- Upload: drag/drop, folder upload, file input, multi-file concurrent (capacity 3), upload-from-URL (SSRF-hardened), progress + speed, retry/cancel/remove/cancel-all.
- Download single file or folder (tar.gz); bulk download selected.
- Archive current folder or selection (.zip/.tar.gz) — cancellable async job with archive bomb caps; extract archive — ZipSlip-guarded.
- Search files (debounced 320ms), truncation flag.
- Disk usage per directory.
- Clipboard copy/cut + paste between directories (move/cut is `renamePath`).
- Root lock / root policy: navigation confined to `filesRoot` when locked; per-action allow-list + blocked formats/names (`FilesPagePolicy`).
- Read-only mode disables write verbs and forces editor tabs read-only.
- Job polling (`getFileJob`) with exponential backoff.
