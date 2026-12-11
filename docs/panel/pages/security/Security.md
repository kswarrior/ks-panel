# Security — all pages

**Domain folder:** `security/`  
**Route:** `/security`  
**Gate:** `ACCESS_ADMIN_PANEL`

---

## Security — `/security`

**Source:** `panel/frontend/src/features/security/pages/Security.tsx`  
**API:** `GET /api/security`, `POST /api/security/attack`, `GET|PUT /api/security/config`, `POST /api/security/ddos/reset|stop`, `GET /api/security/ddos/script`, `POST /api/security/ddos/background`, `GET|POST /api/security/sessions`, `DELETE /api/security/sessions/{id}`, `POST /api/security/sessions/revoke-all`, `GET /api/security/status`, `GET /api/security/authentication/lockout`, `POST /api/security/authentication/unlock`, `GET|POST /api/security/authentication/recovery-codes`

**Features:**
- Per-request security telemetry aggregated into headline counters + top-N lists (RPS, top IPs, blocked, errors, bandwidth, login attempts).
- Attack-status toggle (`POST /api/security/attack`) flips the persisted Attack Status flag.
- DDoS emergency: reset/stop, generate/download emergency port-switch script (`ddos.sh`), run in background.
- Sessions list + revoke single/all (revocation enforced by `AuthMiddleware`'s `TrackedSessionValid` check).
- Authentication tab: lockout status/unlock, recovery codes generate/consume.
- Config: GET/PUT security config.
- All endpoints `ACCESS_ADMIN_PANEL` gated.
