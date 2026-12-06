# KS Panel Files Page — Implementation Audit

Status: implemented and verified against `VERSION` 1.0.372 (no version bump).
Scope: production Files experience in the built-in panel page plus the edge file API.
The legacy YAML page (`instance_pages/pages/files.yaml`) is intentionally untouched.

## 1. Two implementations

| Implementation | Type | Entry point | Role |
|---|---|---|---|
| `InstanceFiles.tsx` | Built-in React page | `/instances/:id/files` | Default, full-featured manager (this work) |
| `files.yaml` | Instance page (YAML) | marketplace page | Self-contained legacy manager + SFTP tab; frozen |

Only the built-in page and the shared panel/edge API were changed. The YAML page keeps
its existing behavior and can be replaced through the marketplace.

## 2. Request flow

```
Browser
  → panel  /api/instances/{id}/files[/read|/url]   (session auth, VIEW_INSTANCES)
  → edge   /api/edge/files                         (per-node token, constant-time compare)
      ├─ workload drivers (docker / lxd / multipass / kvm guest agent)
      ├─ host instance root  <instances_dir>/host-<name>
      └─ host_path fast path (template bind mounts, direct edge filesystem)
```

- Panel translates container paths to bind-mount host paths for `list/stat/read/usage`,
  and translates both source and destination for `rename/copy/archive/extract`.
- Tunnel modes multiplex JSON ops; binary read/write/upload/download use direct HTTP
  (dual modes) or return a structured 501 hint (pure `reverse_tunnel`).
- Mutations fire cancellable `pre:file.<op>` / `post:file.<op>` mod hooks.

## 3. API surface

All ops are on `/api/edge/files` and proxied by the panel:

| Op | Method | Notes |
|---|---|---|
| `list` | GET | entries + truncation signal (5000 cap) |
| `stat` | GET | size/mode/mtime |
| `read` | GET | raw bytes, attachment filename |
| `download` | GET | single file or monolithic folder `.tar.gz` stream |
| `usage` | GET | filesystem total/free/used, mount, reason when unavailable |
| `search` | GET | server-side recursive search (`q`, `limit` ≤ 200, 20k walk cap) |
| `write` / `upload` | POST | raw body; streamed; 30-min edge budget |
| `mkdir` / `rename` / `copy` / `delete` / `chmod` | POST/DELETE | jailed paths |
| `archive` / `extract` | POST | sync, or `async=1` → 202 + job id |
| `job` | GET | poll snapshot (state/progress/bytes/total/error/result) |
| `jobcancel` | POST | owner-scoped cancel |

Frontend API wrapper: `src/features/instances/api/instanceFiles.ts`.
Panel proxy: `internal/api/handlers/files_handler.go`.
Edge dispatch: `internal/files/handler.go`, `job_http.go`, `host_instance.go`.

## 4. Built-in feature set

### Browsing and search
- Breadcrumbs, up-one-level, dotfile toggle, refresh, 15s idle auto-refresh.
- Server-side recursive search with truncation notice; client-side instant filter.
- Sortable columns (name/size/modified), dirs-first, pagination (`limit += 200`).
- Hidden files, symlink-safe listing, empty/error/loading states.
- Disk usage bar with mount point and honest "unavailable" reason.

### Transfers
- Multi-file upload, folder upload (`webkitdirectory`), drag-drop files/folders.
- Upload queue with per-item byte progress, concurrency cap, abort per item,
  cancel-all, retry, clear-done, and byte totals.
- Single-file download, folder download (tar.gz via File System Access API with
  blob fallback), bulk download (zip on the edge for selected names).
- Upload from URL through the panel's SSRF-hardened fetcher.

### File operations
- Create file/folder, rename, recursive copy, move (rename), delete with confirm.
- Multi-select bulk: download, copy-to, move-to, archive, chmod, copy/cut, delete.
- Drag rows onto folders to move; drag files from OS onto folders to upload.
- Internal clipboard (copy/cut/paste) with self-nesting and same-path guards,
  partial-failure report, cut clipboard cleared only on full success.
- chmod UI (octal), archive/extract (zip/tar.gz), extract-to-current-or-folder.

### Editor
- Monaco, lazily loaded (offline workers, no CDN).
- Multiple tabs with per-model undo history and view state restored on switch.
- Dirty tracking, save, save-as, close guard, beforeunload guard.
- Ctrl/Cmd+S save, Shift+Ctrl/Cmd+S save-as, built-in find/replace.
- Language detection by extension (custom properties/TOML/nginx), manual override,
  line-ending and tab-size controls, word-wrap toggle, read-only toggle.
- Binary guard + 5 MiB editor cap; larger files download instead.
- Image preview modal with object-URL cleanup.

### Long-running work
- Archive/extract run as async edge jobs when `async=1`; the UI shows live
  progress, result summary, dismiss, and cancel.
- Job registry: random 128-bit IDs, owner scope (`kind + NUL + name`), max 4
  concurrent, 60-minute runtime cap, 30-minute retention, coalesced snapshots.

## 5. Edge hardening and limits

- Token auth on every request; empty token rejected; constant-time comparison.
- Container paths normalized; host paths resolved lexically and after symlink
  resolution; escapes refused. Host root is `<instances_dir>/host-<name>`.
- Dangerous host prefixes denied; rename destinations additionally deny
  `/var`, `/opt`, `/srv`, `/home`, `/run`; chmod rejects modes above `0777`.
- Writes are staged to a temp file and atomically renamed. Existing symlink
  targets are followed only when they stay in jail.
- Host directory deletes stage to `.kspanel-trash-*` before background removal;
  temp uploads use `.ksupload-*`; both are filtered from listings, search,
  archives, and folder downloads.
- Extraction limits: 10,000 entries, 512 MiB per file, symlink/special entries
  skipped, resolved-parent jail check, atomic per-file writes, cancellable copies.
- Host folder download pre-walks with a 200,000-entry cap; symlinks and internal
  names are skipped; names are sanitized for `Content-Disposition`.
- KVM/guest writes use `GuestFileAccess` (no Exec); other drivers use staged
  temp+mv. A consumed-body flag prevents fallback after a torn upload.

## 6. Security review

- AuthZ: panel `VIEW_INSTANCES` gate on all routes; edge shared-token gate.
- IDOR: instance ID is resolved server-side, then only that instance's edge is dialed.
- Path traversal: lexical + symlink-safe jails on workload and host paths.
- SSRF: HTTP(S) only, public IPs only, DNS-pinned dial, 512 MiB cap, 10-min timeout.
- Injection: shell paths quoted with `--` terminators; no interpolation of raw input.
- Secrets: edge token redacted from panel error strings; never logged.
- DoS: body caps, list/search/archive/extract caps, job concurrency/runtime caps.
- No `setuid`/`setgid` via chmod; host system directories denied.

## 7. Verification

Commands run from the repo root (real output read):

```
edge/backend:    go build ./... && go test ./...             PASS
panel/backend:   go build ./... && go test -count=1 ./...    PASS
panel/frontend:  npm run build && npm run typecheck && npm run lint  PASS
final gate:      VERSION=<current> bash rebuild.sh           PASS
```

`rebuild.sh` rebuilt the Vite bundle, embedded it into the panel, built
`release/kspanel` and `release/ksedge`, and regenerated checksums/version.json.
The panel on `:8080` was left running; it predates these binaries, so a restart
is required before manual browser verification of the new UI.

Added coverage in `edge/backend/internal/files/files_extra_test.go`:
- job lifecycle, ownership, cancellation, concurrency cap;
- zip-slip/symlink rejection and tar.gz link skipping;
- host folder download internal-name filtering;
- real filesystem usage;
- staged host writes (atomicity, size limit, symlink follow);
- archive pick traversal rejection;
- host search filtering of upload/trash temp names.

Frontend has no test framework; `tsc --noEmit` and `vite build` are the gates.

## 8. Known constraints / deliberate trade-offs

- Pure `reverse_tunnel` cannot stream binary downloads; the panel returns a
  structured 501 with a direct/local_port hint (tunnel message cap).
- Editor is capped at 5 MiB; larger text files must be downloaded.
- Jobs are in-memory: an edge restart aborts active jobs and clears history.
- Uploads resume only at file granularity (retry), not byte ranges.
- Built-in page has no SFTP tab; the legacy YAML page still owns that workflow.
- Folder download keeps the archive root as the folder basename; it is a stream,
  not a resumable download.
- `startup_timeout` remains an instance-form round-trip only; the template
  serializer does not emit it because the Go backend has no support yet.

## 9. Key files

- Panel frontend: `InstanceFiles.tsx`, `FileCodeEditor.tsx`,
  `lib/fileLanguages.ts`, `api/instanceFiles.ts`.
- Panel backend: `api/handlers/files_handler.go`, `api/server.go` (routes).
- Edge: `internal/files/{handler,jobs,job_http,archive_ops,atomic_write,download,usage*,hostfiles,host_instance}.go`.
- Tests: `edge/backend/internal/files/files_extra_test.go` plus existing
  `hostfiles_test.go` / `workload_test.go`.
