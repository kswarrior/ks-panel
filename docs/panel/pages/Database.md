# Database — all pages

**Domain folder:** `database/`  
**Routes:** `/database`, `/database/hosts`  
**Gate:** `ACCESS_ADMIN_PANEL`

---

## Database — `/database`

**Source:** `panel/frontend/src/features/database/pages/Database.tsx`  
**API:** `GET /api/database`, `GET /api/database/engines`, `POST /api/database/engine`, `GET|PUT /api/database/verify/config`, `GET|POST /api/database/verify`, `GET|POST /api/database/backups`, `POST /api/database/backups/upload|/upload/url`, `GET|POST|PUT|DELETE /api/database/backups/schedules`, `POST /api/database/backups/prune`, `GET|PUT /api/database/backups/s3`, `POST /api/database/backups/s3/pull|push`, `GET/POST/DELETE /api/database/backups/{id}`

**Features:**
- Read-only SQLite-flavoured inspector (`GET /api/database`).
- Engine switch: list switchable backends (`GET /api/database/engines`), switch engine (`POST /api/database/engine`) — running pool keeps until launch restart.
- Scheduled integrity verification: daily cron (`GET|PUT /api/database/verify/config`), run now (`GET|POST /api/database/verify`) — `PRAGMA quick_check` on SQLite + connection probe + table-count sanity; failures write `activity_logs` + notify admins.
- Backups: VACUUM INTO (SQLite) / `pg_dump` / `mysqldump` with gzip/zstd; upload multipart or remote URL (SSRF-hardened); restore (destructive, needs panel restart); schedules; S3 remote push/pull (SigV4, secret never logged).

---

## DatabaseHosts — `/database/hosts`

**Source:** `panel/frontend/src/features/database/pages/DatabaseHosts.tsx`  
**API:** `GET/POST /api/database-hosts`, `GET /api/database-hosts/engines`, `PUT/DELETE /api/database-hosts/{host_id}`, `POST /api/database-hosts/{host_id}/test`, `GET /api/database-hosts/{host_id}/allocations`

**Features:**
- Managed database host manager: external managed DB servers with encrypted admin credentials.
- List/create/test/update/delete hosts.
- Engine capabilities (`GET /api/database-hosts/engines`).
- Host allocations view.
- Only `ACCESS_ADMIN_PANEL` holders may see or edit (records carry encrypted credentials).
