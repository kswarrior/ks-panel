# Edge — Files & SFTP

**Source:** `edge/backend/internal/files/` (`handler.go`, `archive_ops.go`, `atomic_write.go`, `download.go`, `jobs.go`, `hostfiles.go`, `usage_linux.go`, `usage_other.go`, `job_http.go`), `internal/sftp/`

## Files handler
Read/write/list/stat/search, tar.gz download, disk usage, atomic staged writes, host-path fast path, SFTP.

### Operations
- `listFiles(instanceId, target)` → `FileEntry[]`
- `readFile(instanceId, path)` → text/blob (size cap `MAX_EDITOR_BYTES`)
- `writeFile(instanceId, path, content)` — atomic staged write
- `statPath(instanceId, path)` → `FileEntry`
- `deletePath(instanceId, path)`
- `renamePath(instanceId, from, to)`
- `copyPath(instanceId, from, to)`
- `chmodPath(instanceId, path, mode)` — octal `[0-7]{3,4}` ≤ `0o777`
- `makeDir(instanceId, path)`
- `downloadPath(instanceId, path, isDir)` — tar.gz stream
- `uploadFile(instanceId, path, file, progress)` — concurrent (capacity 3)
- `uploadFromUrl(instanceId, dir, url)` — SSRF-hardened
- `searchFiles(instanceId, dir, query)` → `SearchHit[]` (debounced 320ms)
- `fetchDiskUsage(instanceId, dir)` → `DiskUsage`

### Archive jobs (cancellable async)
- `startArchiveJob(instanceId, dir, names, dest)` → job ID
- `startExtractJob(instanceId, path)` → job ID
- `getFileJob(instanceId, jobId)` → status/result
- Archive bomb caps: 10k entries, 1000 names, 4 GiB unpacked
- ZipSlip guards: no absolute/`..` entries, fails closed

### Policy
`FilesPagePolicy` per-action allow-list + blocked formats/names (instance_controls.shortcuts.files). Root lock confines navigation to `filesRoot`.

## SFTP
`internal/sftp/` — SFTP server for file access over SSH protocol.
