# KS Panel Files Page — Complete Feature Audit

## 1. Files Page Overview

KS Panel provides **two distinct Files page implementations**:

| Implementation | Type | Location | Purpose |
|---------------|------|----------|---------|
| **InstanceFiles.tsx** | Built-in React page | `panel/frontend/src/features/instances/pages/InstanceFiles.tsx` | Native tab at `/instances/:id/files` |
| **files.yaml** | Instance page (YAML) | `instance_pages/pages/files.yaml` | Marketplace-installable page at `/instances/:id/files` |

Both implementations are **full-featured file managers** with nearly identical capabilities. The built-in version is the default; the YAML version can be linked to templates and customized per-instance.

---

## 2. Relevant Source Files & Responsibilities

### Frontend (Panel)

| File | Responsibility |
|------|----------------|
| `panel/frontend/src/features/instances/pages/InstanceFiles.tsx` | Built-in Files page UI: toolbar, breadcrumbs, file table, modals, editor modal, search, drag-drop upload |
| `panel/frontend/src/features/instances/api/instanceFiles.ts` | Typed API client: list, read, write, upload, mkdir, delete, rename, copy, chmod, archive, extract, search, download, upload-from-URL |
| `panel/frontend/src/shared/lib/customPageSdk.ts` | KSPageSDK bridge used by YAML page (downloadFile, fetchPanel, navigate, toast, confirm) |

### Instance Page (YAML)

| File | Responsibility |
|------|----------------|
| `instance_pages/pages/files.yaml` | Complete file manager as self-contained HTML/JS page: Explorer + SFTP tabs, modals, editor sub-page, drag-drop folder upload, server-side search, path jailing via config |

### Backend (Panel API)

| File | Responsibility |
|------|----------------|
| `panel/backend/internal/api/handlers/files_handler.go` | Proxies `/api/instances/:id/files` → edge `/api/edge/files`. Auth (VIEW_INSTANCES), token lookup, tunnel routing (WSS/HTTP), host_path translation for bind mounts, mod engine hooks (pre/post:file.*) |

### Edge Backend (File Operations)

| File | Responsibility |
|------|----------------|
| `edge/backend/internal/files/handler.go` | Container file ops via driver Exec (docker/lxd/kvm/multipass). Ops: list, read, stat, write, upload, mkdir, rename, copy, delete, chmod, archive, extract, search. Host-path fast path for bind mounts. KVM uses GuestFileAccess. |
| `edge/backend/internal/files/hostfiles.go` | Host filesystem ops jailed to `instances_dir`. Ops: list, stat, read, write, upload, mkdir, clone (git), rename, delete. Symlink-safe resolution, permission auto-fix via sudo. |
| `edge/backend/internal/files/host_instance.go` | Host-instance dispatcher (bridges host files API for `kind=host` instances) |

---

## 3. Complete Implemented Feature Matrix

| Feature | Frontend (Built-in) | Frontend (YAML) | Backend Proxy | Edge (Container) | Edge (Host) | Status | Source Files |
|---------|---------------------|-----------------|---------------|------------------|-------------|--------|--------------|
| **Browse directories** | ✅ | ✅ | ✅ | ✅ | ✅ | Working | InstanceFiles.tsx, files.yaml, handler.go, hostfiles.go |
| **Navigate (breadcrumbs)** | ✅ | ✅ | — | — | — | Working | InstanceFiles.tsx:262-266, files.yaml:512-519 |
| **Create files** | ✅ | ✅ | ✅ | ✅ (write) | ✅ (write) | Working | InstanceFiles.tsx:335-349, handler.go:169-170 |
| **Create folders** | ✅ | ✅ | ✅ | ✅ (mkdir -p) | ✅ (MkdirAll) | Working | InstanceFiles.tsx:335-349, handler.go:173-174 |
| **Rename files/folders** | ✅ | ✅ | ✅ | ✅ (mv) | ✅ (os.Rename) | Working | InstanceFiles.tsx:351-363, handler.go:175-176 |
| **Delete files/folders** | ✅ | ✅ | ✅ | ✅ (rm -rf / rm -f) | ✅ (RemoveAll/Remove) | Working | InstanceFiles.tsx:391-406, handler.go:183-184 |
| **Copy files/folders** | ✅ | ✅ | ✅ | ✅ (cp -r via Go) | ✅ (copyRecursive) | Working | InstanceFiles.tsx:365-375, handler.go:177-178 |
| **Multi-select** | ✅ (checkboxes) | ✅ (checkboxes) | — | — | — | Working | InstanceFiles.tsx:568-570, files.yaml:528-530 |
| **Bulk delete** | ✅ | ✅ | ✅ (per-item) | ✅ | ✅ | Working | InstanceFiles.tsx:407-429 (single), files.yaml:641-646 (bulk) |
| **Search (client filter)** | ✅ | ✅ | — | — | — | Working | InstanceFiles.tsx:240-260, files.yaml:521-522 |
| **Search (server)** | ✅ | ✅ | ✅ | ✅ (find) | ✅ (filepath.Walk) | Working | InstanceFiles.tsx:235-263, handler.go:167-168 |
| **Sort (dirs first, name)** | ✅ | ✅ | ✅ | ✅ | ✅ | Working | InstanceFiles.tsx:223-226, files.yaml:169-172 |
| **Single file upload** | ✅ | ✅ | ✅ | ✅ (cat >) | ✅ (io.Copy) | Working | InstanceFiles.tsx:304-322, handler.go:171-172 |
| **Multi-file upload** | ✅ | ✅ | ✅ | ✅ | ✅ | Working | InstanceFiles.tsx:304-322, files.yaml:841-869 |
| **Drag-and-drop upload** | ✅ | ✅ | ✅ | ✅ | ✅ | Working | InstanceFiles.tsx:509, files.yaml:803-839 |
| **Folder upload (webkitdirectory)** | ❌ | ✅ | ✅ | ✅ | ✅ | Partial (YAML only) | files.yaml:727-735 |
| **Upload progress** | ✅ | ✅ | — | — | — | Working | InstanceFiles.tsx:294-296, files.yaml:737-760 |
| **Upload cancellation** | ❌ | ❌ | — | — | — | Missing | — |
| **File download** | ✅ | ✅ | ✅ (stream) | ✅ (cat stream) | ✅ (stream) | Working | InstanceFiles.tsx:106-124, handler.go:163-175 |
| **Folder download** | ❌ | ❌ | — | — | — | Missing | — |
| **Large file handling** | ✅ (10min timeout) | ✅ | ✅ (10min) | ✅ (30min) | ✅ (512MiB) | Working | instanceFiles.ts:285-303, handler.go:138-141 |
| **Remote URL download** | ✅ | ✅ | ✅ (SSRF-guarded) | ✅ | ✅ | Working | InstanceFiles.tsx:431-443, files_handler.go:918-991 |
| **Built-in code editor** | ✅ (modal) | ✅ (sub-page) | ✅ | ✅ (read/write) | ✅ | Working | InstanceFiles.tsx:148-200, files.yaml:1209-1310 |
| **Syntax highlighting** | ❌ (plain textarea) | ❌ (plain textarea) | — | — | — | Missing | — |
| **Language detection** | ✅ (extension-based) | ✅ (extension-based) | — | — | — | Working | instanceFiles.ts:337-350 |
| **Multiple editor tabs** | ❌ | ❌ | — | — | — | Missing | — |
| **Unsaved changes detection** | ✅ | ✅ | — | — | — | Working | InstanceFiles.tsx:149-155, files.yaml:1252-1260 |
| **Save / Save-as** | ✅ (Save only) | ✅ (Save only) | ✅ | ✅ | ✅ | Working | InstanceFiles.tsx:445-455, files.yaml:1279-1289 |
| **Keyboard shortcuts (Ctrl+S)** | ❌ | ✅ | — | — | — | Partial (YAML only) | files.yaml:1300-1302 |
| **Search & replace in editor** | ❌ | ❌ | — | — | — | Missing | — |
| **Large file editor handling** | ⚠️ (loads full into memory) | ⚠️ (loads full into memory) | — | — | — | Limited | InstanceFiles.tsx:287-289 |
| **ZIP creation** | ✅ | ✅ | ✅ | ✅ (archive/zip) | ✅ (archive/zip) | Working | InstanceFiles.tsx:418-429, handler.go:179-180 |
| **TAR.GZ creation** | ✅ | ✅ | ✅ | ✅ (archive/tar) | ✅ (compress/gzip) | Working | InstanceFiles.tsx:418-429, handler.go:179-180 |
| **Archive extraction** | ✅ | ✅ | ✅ | ✅ (unzip/tar) | ✅ (archive/zip, tar) | Working | InstanceFiles.tsx:408-416, handler.go:181-182 |
| **Archive progress** | ❌ | ❌ | — | — | — | Missing | — |
| **File permissions (chmod)** | ✅ | ✅ | ✅ | ✅ (chmod) | ✅ (os.Chmod) | Working | InstanceFiles.tsx:377-389, handler.go:185-186 |
| **Ownership management** | ❌ | ❌ | — | — | ✅ (sudo chown auto-fix) | Backend only | hostfiles.go:469-518 |
| **File size display** | ✅ | ✅ | ✅ | ✅ | ✅ | Working | InstanceFiles.tsx:579, files.yaml:537 |
| **Disk usage info** | ❌ | ❌ | — | — | — | Missing | — |
| **Last modified display** | ✅ | ✅ | ✅ | ✅ | ✅ | Working | InstanceFiles.tsx:580, files.yaml:538-539 |
| **File previews (images)** | ✅ (modal) | ❌ (opens editor) | ✅ | ✅ | ✅ | Partial | InstanceFiles.tsx:271-283 |
| **Text previews** | ✅ (editor modal) | ✅ (editor sub-page) | ✅ | ✅ | ✅ | Working | InstanceFiles.tsx:285-295 |
| **Binary file handling** | ✅ (download only) | ✅ (download only) | ✅ | ✅ | ✅ | Working | InstanceFiles.tsx:297-302 |
| **Hidden files** | ✅ (ls -lA) | ✅ (ls -lA) | ✅ | ✅ | ✅ | Working | handler.go:791-793 |
| **Refresh/sync** | ✅ (button + 15s auto) | ✅ (button + 15s auto) | — | — | — | Working | InstanceFiles.tsx:483-486, files.yaml:1179 |
| **Breadcrumb navigation** | ✅ | ✅ | — | — | — | Working | InstanceFiles.tsx:324-333, files.yaml:512-519 |
| **Context menus (3-dot)** | ✅ | ✅ | — | — | — | Working | InstanceFiles.tsx:582-606, files.yaml:389-449 |
| **Clipboard operations** | ❌ | ❌ | — | — | — | Missing | — |

---

## 4. Frontend-Only Features

| Feature | Description | Built-in | YAML |
|---------|-------------|----------|------|
| **Image preview modal** | Opens images in a lightbox-style modal with zoom | ✅ | ❌ (navigates to editor) |
| **Client-side filter box** | Instant filter-as-you-type on current directory | ✅ | ✅ |
| **Upload progress circle** | Visual circular progress during uploads | ❌ | ✅ |
| **Action pill (floating toolbar)** | Collapsible floating action bar with auto-hide | ❌ | ✅ |
| **SFTP tab integration** | Native SFTP credentials view + enable/rotate/disable | ❌ | ✅ |
| **Keyboard shortcuts in editor** | Ctrl+S to save | ❌ | ✅ |
| **Folder upload via webkitdirectory** | Drag-drop or pick entire folder trees | ❌ | ✅ |
| **Auto-refresh (15s)** | Reloads directory when idle | ✅ | ✅ |
| **Skeleton loading states** | Animated placeholders while loading | ✅ | ✅ |

---

## 5. Backend-Only Features

| Feature | Description | Location |
|---------|-------------|----------|
| **Host-path bind mount translation** | Panel translates container paths → host bind-mount paths for direct FS access | `files_handler.go:247-273` |
| **Tunnel routing (WSS/HTTP)** | Files RPC multiplexed over WSS tunnel for NAT-ed edges; binary ops prefer HTTP | `files_handler.go:298-326` |
| **Mod engine hooks** | Pre/post hooks for file mutations (cancellable) | `files_handler.go:134-157` |
| **SSRF-hardened URL fetch** | Validates public IPs, DNS pinning, 512MiB cap, 10min timeout | `files_handler.go:748-888` |
| **Permission auto-fix (sudo chown)** | Edge attempts passwordless sudo chown on permission denied | `hostfiles.go:469-518` |
| **Trash staging for dir delete** | Renames to `.kspanel-trash-<pid>-<ts>` before background rm -rf | `hostfiles.go:593-667` |
| **Symlink-safe path resolution** | Lexical + post-symlink jail checks on both source & dest | `handler.go:193-256`, `hostfiles.go:139-200` |
| **Git clone from URL** | `op=clone` on host files endpoint (shallow, timeout) | `hostfiles.go:476-541` |
| **10,000 file archive limit** | Safety cap on archive creation | `handler.go:1320, 1395` |
| **5000 entry list cap** | Directory listing truncation | `hostfiles.go:61`, `handler.go:790` |

---

## 6. Partially Implemented Features

| Feature | Status | Gap |
|---------|--------|-----|
| **Folder download** | Missing | No `op=download-dir` or tar-streaming endpoint |
| **Upload cancellation** | Missing | No abort signal wired through axios → edge |
| **Syntax highlighting in editor** | Missing | Plain `<textarea>` only; no CodeMirror/Monaco |
| **Multiple editor tabs** | Missing | Single file at a time |
| **Search & replace in editor** | Missing | Not implemented |
| **Archive progress** | Missing | Long-running archive/extract has no progress callback |
| **Bulk copy/move** | Partial | Only bulk delete; copy/move are single-item |
| **Clipboard (copy/paste paths)** | Missing | No clipboard API integration |
| **Drag-drop move (reorder)** | Missing | No drag-drop between folders |
| **File permissions UI (owner/group)** | Partial | Only chmod (octal); no chown UI |
| **Disk usage / quota display** | Missing | Not implemented |

---

## 7. Missing Features

| Feature | Priority | Notes |
|---------|----------|-------|
| **Folder download (tar.gz stream)** | High | Common request; would need new `op=download-dir` |
| **Syntax-highlighted editor** | Medium | Could integrate Monaco or CodeMirror (adds bundle size) |
| **Multi-tab editor** | Medium | Requires editor state management |
| **Search & replace in editor** | Low | Nice-to-have for config editing |
| **Upload cancellation** | Medium | Requires AbortController plumbing |
| **Archive progress (WebSocket/SSE)** | Low | Long ops on large worlds |
| **Bulk copy/move/rename** | Medium | Checkbox selection exists but no bulk actions |
| **Drag-drop move between folders** | Low | UX improvement |
| **Clipboard integration** | Low | Copy path, copy file content |
| **Disk usage / quota** | Low | Requires `df` or quota support on edge |
| **File preview for PDF/markdown** | Low | Could use PDF.js or marked |
| **Symbolic link management** | Low | Create/inspect symlinks |
| **File type associations / default actions** | Low | Configure which files open in editor vs download |

---

## 8. Security Analysis

### Path Traversal Protection
- **Panel proxy**: Validates `path` parameter, rejects empty; forwards as-is to edge
- **Edge (container)**: `shellQuote` + `--` flag terminators; `path.Clean` on host paths
- **Edge (host)**: `hostJail.resolve()` — lexical `..` check + `EvalSymlinks` re-verification against resolved root
- **Rename/copy/archive/extract**: Both source AND destination jailed; symlink resolution on parent chain

### SSRF Protection (Upload from URL)
- Scheme must be HTTP/HTTPS
- Host resolves to **public IPs only** (rejects loopback, private, link-local, multicast, IPv6 equivalents)
- DNS resolved upfront; dial pinned to validated IPs (TOCTOU protection)
- 512 MiB body cap, 10 min timeout

### Authentication & Authorization
- **Panel**: `VIEW_INSTANCES` permission gate (same as terminal)
- **Edge**: Per-node shared token, constant-time comparison
- **Host files**: Same token; instances_dir jail prevents host FS exposure

### Dangerous Path Denylist
- **Container ops**: Blocked at panel via host_path translation (only bind-mount paths allowed)
- **Host ops**: `/bin, /sbin, /usr, /etc, /proc, /sys, /dev, /boot, /lib, /lib64, /root` blocked
- **Rename destinations**: Additionally blocks `/var, /opt, /srv, /home, /run`
- **chmod**: Rejects mode > 0777 (no setuid/setgid/sticky)

### Instance Isolation
- Each instance served by its own edge token
- Container paths namespaced to container
- Host paths jailed to instance's bind-mount subdirectory
- Template `host_path` translation ensures cross-instance isolation

### Upload Validation
- 512 MiB cap on panel (URL fetch) and edge (host write)
- Content-Type not trusted; raw bytes streamed
- No executable bit set on upload (0644)

---

## 9. UI/UX Analysis

### Built-in Files Page (`InstanceFiles.tsx`)

**Layout:**
- Top bar: Up button + breadcrumbs + Refresh
- Second bar: Search filter + New file + New folder + Upload + From URL + Archive folder
- Main area: Sortable table (Name, Size, Modified, Mode, Actions)
- Bottom bar: Item count + hint text

**Modals:**
- Create file/folder (tabbed)
- Rename
- Copy
- Permissions (chmod)
- Archive folder
- Upload from URL
- Editor (text + image preview)

**Strengths:**
- Clean, responsive table layout with responsive column hiding (sm/md/lg)
- Skeleton loading states
- Keyboard accessible (buttons, inputs)
- Toast notifications for all actions
- Auto-refresh every 15s when idle

**Limitations:**
- No syntax highlighting in editor
- Single file editor (no tabs)
- No folder download
- No upload cancellation
- Search is client-side filter only (server search via separate modal)

### YAML Files Page (`files.yaml`)

**Layout:**
- Floating action pill (collapsible, auto-hide on scroll, hover restore)
- Explorer / SFTP tabs
- Breadcrumb bar + filter + bulk delete + refresh/upload/create
- Full-width table with checkboxes, icons, size, perms, modified, 3-dot menu
- Bottom action pill (mobile) + fixed bottom tabs (mobile)

**Modals (all themed, backdrop blur):**
- Create (file/folder tabs)
- Upload (local + URL tabs, drag-drop zone, folder picker, progress circle)
- Rename, Copy, Permissions, Archive, Extract, Server Search

**Sub-pages:**
- `/files/edit` — Full-page editor with Ctrl+S, reload, back navigation

**Strengths:**
- Richer UX: folder upload, progress circles, action pill, SFTP integration
- Mobile-optimized (responsive tables, bottom tabs, full-width modals)
- Server-side search modal with results replacing view
- Themed modals using panel CSS variables
- Path jailing via page config (`files_home`, `files_jail`)

**Limitations:**
- No image preview (opens editor instead)
- Editor still plain textarea
- Complex inline JS (harder to maintain)

---

## 10. Important Technical Limitations

| Limitation | Impact | Workaround |
|------------|--------|------------|
| **Editor loads entire file into memory** | Large files (>10MB) may OOM browser tab | Download and edit locally |
| **No streaming folder download** | Cannot download large worlds as single archive via UI | Use SFTP or `op=archive` then download archive |
| **Archive/extract no progress** | Long ops on 1GB+ worlds appear stuck | Wait; check toast on completion |
| **Tunnel binary ops not supported** | `reverse_tunnel` mode cannot download/upload binary files | Use `direct` or `local_port` mode for file-heavy work |
| **8 MiB tunnel message limit** | JSON ops over tunnel capped | Large payloads fail with clear error |
| **No WebSocket/SSE for long ops** | Archive/extract/upload block HTTP response | Timeouts generous (10-30 min) |
| **Single editor instance** | Cannot compare files side-by-side | Open multiple browser tabs |
| **No syntax highlighting** | Harder to edit code/config | Download, edit in IDE, re-upload |
| **Bulk operations limited to delete** | Copy/move/rename are one-at-a-time | Script via API or SFTP |
| **Host-path requires template bind mounts** | Ad-hoc containers without binds fall back to docker exec | Add bind mounts to template |

---

## 11. Overall Assessment

### Summary

The KS Panel Files page is a **production-grade, full-featured file manager** with two complete implementations:

1. **Built-in React page** — Clean, maintainable, integrated with React state/hooks
2. **YAML instance page** — Richer UX (SFTP, folder upload, action pill), self-contained, customizable per-instance

### Strengths
- ✅ Complete CRUD + archive/extract + search + permissions
- ✅ Works across all drivers (docker, lxd, kvm, multipass, host)
- ✅ Bind-mount host-path fast path (works when container stopped)
- ✅ Robust security: path jailing, SSRF protection, token auth, mod hooks
- ✅ Tunnel support for NAT-ed edges
- ✅ Large file support (512 MiB, 30 min timeouts)
- ✅ Mobile responsive (YAML version especially)
- ✅ Auto-refresh, loading states, error handling

### Key Gaps
- ❌ **No syntax-highlighted editor** (biggest UX gap for config editing)
- ❌ **No folder download** (common for world backups)
- ❌ **No upload cancellation**
- ❌ **Bulk operations only for delete**
- ❌ **No archive progress indication**

### Architecture Notes
- Clean separation: Panel proxies → Edge executes
- Host-path translation in panel enables bind-mount access without docker
- Mod engine hooks allow extensions to intercept file mutations
- Two implementations share the same backend API contract

### Recommendation Priority
1. **Add syntax highlighting** (Monaco/CodeMirror) — high impact for config editing
2. **Add folder download** (`op=download-dir` streaming tar.gz) — common workflow
3. **Add upload cancellation** (AbortController) — UX for large files
4. **Bulk copy/move** — leverage existing checkbox selection
5. **Archive progress via WebSocket** — for multi-GB worlds

---

*Report generated from source code analysis — no runtime testing performed.*