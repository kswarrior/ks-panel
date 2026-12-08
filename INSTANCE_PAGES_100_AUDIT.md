# Instance Pages — 100% Implementation Audit

Date: 2026-12-08
Final gate: `bash rebuild.sh` — PASS (`kspanel` 1.0.408, commit `eca5422e2`)

## 1. Scope delivered

This audit covers the Instance Pages subsystem only:

- library YAML (`instance_pages/pages/*.yaml`, `marketplace.json`)
- panel backend (`panel/backend/internal/api/handlers/instance_page_*`,
  `internal/pagelib`, `internal/specyaml`, migrations/repository/models)
- panel frontend runtime (`InstanceDetail`, `InstanceNavContext`,
  `CustomPageView`, `customPageSdk.ts`, `panelApiPath.ts`)
- Page Studio (`InstancePageStudio` + Settings/Sub-pages/Actions sections)

Out of scope and untouched: Mod System, Theme Studio, unrelated APIs.

## 2. Access-control model (migration 094)

Persisted on `instance_pages` and in `template.spec.pages[]`:

- `permissions` — JSON array of instance permission keys allowed to **view**.
  Any one key grants access; empty/absent = any instance member.
- `navigation` — `{visible_if: string[], hidden: bool}`. `visible_if` requires
  **all** keys for the sidebar tab; `hidden` hides the tab only. Direct URLs
  remain governed by `permissions`.
- Sub-pages may override either field; absent/empty inherited from the parent.
- Saved actions may carry an explicit `permission`; blank derives from the
  action type (`read_file`/`list_files` → `files.read`,
  `write_file` → `files.update`, all others → `terminal.access`).

Enforcement points (server side, fail closed):

| Surface | Enforcement |
|---|---|
| `GET /api/instances/:id` | `filterInstanceConfigForAccess` strips forbidden pages, sub-pages and actions from `config` before it reaches the SPA (`instance_handler.go:400`) |
| Custom action execution | `ExecuteCustomPageActionHandler` resolves access, `specPageAllowed`, saved-action match, then `specActionAllowed`/explicit permission |
| Studio page action test | `ExecutePageActionHandler` applies the same page + action permission gates |
| Page KV | `instance_page_kv.go` requires resolved instance access and `specPageAllowed` |
| Direct page URL (SPA) | `isPageViewAllowed` mirrors the backend; backend already removed the row from `config`, so a denied direct URL degrades to the generic “not part of this template” state (no existence leak) |

Top-level and sub-page rules are canonicalized on every create/update/import:
`normalizePagePermissions` (`instance_page_handler.go:1116`),
`normalizePageNavigation` (`:1180`), `normalizeSubPagesAccess` (`:1446`).
Unknown keys, duplicates, malformed JSON and oversized rules are rejected.

### Important deployment note

Rules live in the instance's deploy-time `config` snapshot. Existing deployed
instances keep their previous snapshot (which has no rules = unrestricted)
until the template is re-linked/redeployed. This is intentional and avoids a
lockout on upgrade; it is not a bypass of saved rules.

## 3. Runtime and SDK hardening

- `resolvePanelApiPath` (`panelApiPath.ts:22`) binds every `fetchPanel` path to
  `/api/instances/<own-id>`, URL-normalizes before the prefix test, and rejects:
  `..`, `%2e/%2f/%5c`, backslashes, fragments, control chars, protocol-relative
  URLs, foreign `/api/...` roots, invalid ids and >2048-char paths.
- `CustomPageView` bridge now uses a per-mount 128-bit capability channel
  embedded in the sandboxed document. Both directions validate the channel on
  top of `event.source`; messages are capped at 8 MiB; RPC ids are bounded and
  method arguments capped at 32. `HtmlBlockFrame` resize traffic uses the same
  channel. This matters because the frame is opaque-origin and cannot be
  authenticated by origin alone.
- Saved actions exposed to a page are filtered by effective action permission
  in `getPageContent`, in addition to server-side execution checks.

## 4. Data model and migrations

- `094_instance_page_permissions_navigation.sql` added `permissions` and
  `navigation` in **all three** engines (mysql, postgres, sqlite).
- Migration runner registers 094 with `guardedAddColumns` so the bare
  SQLite/MySQL ALTERs converge on every launch (`internal/db/db.go`).
- Model/repository/DTO/import/link paths persist both columns; repository
  INSERT placeholder counts were corrected (owner + non-owner branches).
- Test schemas that mirror `instance_pages` were updated with the new columns.

## 5. Page Studio

- Settings: view permission key editor + `visible_if` editor + hidden toggle.
- Sub-pages: per-sub-page permissions, `visible_if`, hidden override.
- Actions: explicit `permission` field with derived-key placeholder.
- Row types (`ActionRow`, `SubPageRow`) and JSON serializers round-trip the new
  fields; empty values remain inherited/absent.

## 6. Verification evidence (real output)

| Check | Command | Result |
|---|---|---|
| Page library lint | `python3 tools/pages_lint.py --strict` | `pages_lint: OK (6 pages, 6 slugs)` |
| Backend tests | `cd panel/backend && go test ./...` | all packages `ok` |
| New backend unit tests | `go test ./internal/api/handlers -run 'TestNormalize|TestSpec|TestFilterInstanceConfig'` | `ok` |
| Frontend types | `cd panel/frontend && npm run typecheck` | exit 0, no errors |
| Frontend lint | `npm run lint` | exit 0, no errors |
| Frontend unit tests | `npm test` | 8/8 pass |
| Frontend production build | `npm run build` | `✓ built` |
| Final repository gate | `bash rebuild.sh` | PASS, version `1.0.408` |

Added tests:

- Go: canonicalization of page/sub-page rules; any-of page access; all-of
  `visible_if`; hidden vs direct access; inherited/overridden sub-page rules;
  explicit vs derived action permission; config filtering.
- Node: `tests/panelApiPath.test.mjs` (8 cases: binding, traversal, encoded
  traversal, foreign roots, protocol-relative, control chars, size/id limits).

## 7. Files of record

Backend:

- `panel/backend/internal/api/handlers/instance_page_handler.go`
- `panel/backend/internal/api/handlers/instance_page_permissions.go`
- `panel/backend/internal/api/handlers/instance_page_permissions_test.go`
- `panel/backend/internal/api/handlers/instance_page_guard.go`
- `panel/backend/internal/api/handlers/instance_page_kv.go`
- `panel/backend/internal/api/handlers/instance_handler.go`
- `panel/backend/internal/api/handlers/instance_native_access.go`
- `panel/backend/internal/db/migrations/{mysql,postgres,sqlite}/094_instance_page_permissions_navigation.sql`
- `panel/backend/internal/db/db.go`
- `panel/backend/internal/repository/instance_page_repo.go`
- `panel/backend/internal/models/instance.go`

Frontend:

- `panel/frontend/src/shared/lib/panelApiPath.ts`
- `panel/frontend/src/shared/lib/customPageSdk.ts`
- `panel/frontend/src/shared/utils/instancePages.ts`
- `panel/frontend/src/shared/components/ui/CustomPageView.tsx`
- `panel/frontend/src/shared/components/layout/InstanceNavContext.tsx`
- `panel/frontend/src/features/instances/pages/InstanceDetail.tsx`
- `panel/frontend/src/features/instance-pages/types/instancePage.ts`
- `panel/frontend/src/features/instance-pages/types/pageStudio.ts`
- `panel/frontend/src/features/instance-pages/utils/pageStudioUtils.ts`
- `panel/frontend/src/features/instance-pages/pages/InstancePageStudio.tsx`
- `panel/frontend/src/features/instance-pages/components/PageStudio/PageStudioSettingsSection.tsx`
- `.../PageStudioActionsSection.tsx`, `.../PageStudioSubPagesSection.tsx`
- `panel/frontend/tests/panelApiPath.test.mjs`, `panel/frontend/package.json`

Docs:

- `instance_pages/GUIDE.md` (field reference + access-control section)
- `instance_pages/skill.md` (authoring hard rule)

## 8. Residual notes

- Browser-side blocking is defense in depth only; every restricted read/action
  is re-checked by the backend.
- No browser E2E run was performed in this environment; verification is unit,
  type, build and full-repository gate based.
- `release/` and embedded `dist` are generated by `rebuild.sh` and must not be
  hand-edited.
