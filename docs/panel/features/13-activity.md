# Activity

Backend: `activity_handler.go`, `activity_helper.go`, `instance_audit_handler.go`,
`activity_retention_handler.go`, `client_ip.go`. Repos: `activity_repo.go`,
`activity_retention_repo.go`, `instance_advanced_repo.go`. Models: `activity.go`,
`instance_advanced.go`. Migrations: 012 (base), 086 (source/metadata + indexes).

## Storage
`activity_logs` is the canonical audit store. `instance_audit` is legacy, read-only history;
086 copies it once (`audit_legacy_backfill_done` marker) and future writes only go to
`activity_logs`. Rows carry `source` (`dashboard`, `api`, `system`, `automation`) and an optional
JSON `metadata` object. Writes validate JSON and reject non-object payloads.

## Capture
`RecordActivity` records the authenticated actor, request path/method metadata, client IP, and
user agent. Scheduler jobs use `source=automation`; panel lifecycle/security internals use
`source=system`; no API-key auth path currently emits `api` writes. Client IP parsing trusts
`X-Forwarded-For` only from `KSPANEL_TRUSTED_PROXIES` (comma-separated IP/CIDR; default loopback;
`none` disables). Invalid/malformed proxy chains fail closed to `RemoteAddr`.

## Per-instance audit feed
`GET /api/instances/{id}/audit` requires instance view/manage access. Legacy callers receive a bare
`InstanceAuditRow[]` (default limit 100, max 500). Passing `format=page` or any new filter returns
`{rows,next_cursor,has_more,total,facets,can_view_metadata}` with keyset pagination
(`created_at DESC, id DESC`), default 25/max 100 rows. The cursor is base64url of the RFC3339Nano
`created_at` plus the row id.

Filters: `action`, `actor`, `source`, `from`, `to`, `ip`, `cursor`, `limit`. Dates accept
`YYYY-MM-DD` or RFC3339; a date-only `to` is the next midnight exclusive. `facets` lists available
actions, actors, and sources for the current instance/date/IP scope. IP/user-agent/metadata are
redacted unless the caller has `AUDIT_VIEW_METADATA`. The native UI (`InstanceActivityTab`) uses
page mode and only shows filters supported by the facets.

## Global activity and retention
`GET /api/activity` (admin panel) supports `category`, `source`, and `limit`, and applies the same
metadata redaction. `GET/PUT /api/activity/retention` stores `audit_retention_days` in settings:
`0` keeps forever; values are clamped to `0..3650`. The scheduler runs an hourly batched prune of
all `activity_logs` older than the cutoff (batches of 5000, bounded to ~20 batches per sweep); the
086 backfill marker prevents pruned legacy rows from being re-imported.

Frontend: `features/activity/` (global page, cards, retention control) and
`features/instances/components/InstanceActivityTab.tsx` (lazy instance Activity tab).
