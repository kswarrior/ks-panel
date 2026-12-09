# Mod System — Final Audit

Date: 2026-12-09
Scope: unified `.kspm` mod packages, folder-per-mod storage and relocation,
unified manifest schema, backup-and-swap upgrades, slot registry, typed
settings, lifecycle/status, scheduler, and the mod frontend.

## Verdict

**PASS** for the scoped verification below. Every gate ended with a real
build/test/typecheck run, and the final gate (`bash rebuild.sh`) completed at
version **1.0.410**.

Caveats are recorded under *Residual gaps*: no live panel was started against a
real DB with an active Goja mod in this environment, and this checkout's
`rebuild.sh` is the fast "unsafe" variant (no garble/hardened verification).

## Verification evidence

| Check | Command | Result |
|---|---|---|
| Backend build (default Goja tags) | `cd panel/backend && go build ./...` | PASS |
| Backend build (explicit Goja tags) | `cd panel/backend && go build -tags modengine_goja ./...` | PASS |
| Backend tests (all packages) | `cd panel/backend && go test ./...` | PASS — all packages ok, incl. `modengine` 0.293s, `api/handlers` 4.361s, `repository` 2.613s |
| Goja-tagged tests | `go test -tags modengine_goja ./internal/modengine/ ./internal/models/ ./internal/api/handlers/` | PASS — 1.132s / 0.006s / 3.752s |
| gofmt (touched Go files) | `gofmt -l internal/api/handlers/mod_handler.go internal/api/server.go internal/repository/mod_repo.go` | PASS (empty) |
| Frontend build | `cd panel/frontend && npm run build` | PASS — 1427 modules, built in 31.10s |
| Frontend typecheck | `cd panel/frontend && npm run typecheck` | PASS (`tsc --noEmit`) |
| Frontend lint | `cd panel/frontend && npm run lint` | PASS (`tsc --noEmit`) |
| Frontend tests | `cd panel/frontend && npm test` | PASS — 23/23 (`tests/*.test.mjs`) |
| Final gate | `bash rebuild.sh` | PASS — frontend + `kspanel` 63M + `ksedge` 16M, checksums stamped, `version.json` = 1.0.410 |
| Final hashes | `release/version.json` | `kspanel` `1dad61a818f8…3364a`, `ksedge` `23a1d8c8312b…2a4f` |

## Feature checklist

| Item | Status | Evidence |
|---|---|---|
| One package format | PASS | `.kspm` ZIP with root `manifest.json`; `modengine.ReadManifestFromZip` rejects nested/renamed manifests |
| Folder-per-mod storage | PASS | Installs extract to `<mods-root>/<slug>/`; no retained ZIP copy; `pkgstore.go` |
| Storage root relocation | PASS | `GET/PUT /api/mods/storage` validate-only/migrate; old root preserved; `mod_storage_handler.go` |
| Unified manifest | PASS | Single strict schema in `models/modmanifest_validate.go`; removed `apiVersion`/`engineVersion`/inline bundle fields rejected |
| Upgrade backup-and-swap | PASS | `POST /{id}/upgrade` snapshots prev tree, preserves `.data/`, rolls back on failure; history via migration 093 |
| Obsolete engine columns dropped | PASS | `096_drop_mod_engine_versions.sql` in mysql/postgres/sqlite |
| Install/upgrade package-only | PASS | `CreateModHandler`/`UpgradeModHandler` accept multipart `.kspm` only; URL install requires `.kspm` |
| Download re-installable | PASS | `GET /{id}/download` re-zips installed folder excluding `.data`/`.system` |
| Typed settings + scopes | PASS | Manifest `settings[]`, sealed password values, global/instance/user/node scopes |
| Slot registry + assets | PASS | `GET /api/mods/slots`, `GET /api/mods/assets/{slug}/*` (`ACCESS_ADMIN_PANEL` + mods view) |
| Samples catalog | PASS | 4 generated sample packages in `handlers/mod_samples.go` (no on-disk sample dir) |
| Lifecycle/status | PASS | activate/deactivate, grants gate, `GET /{id}/status`, `GET /{id}/history` |
| Panel-wide kill switch | PASS | `GET/PUT /api/mods/engine` |
| Scheduler | PASS | Manifest cron schedules, per-minute sweep, error isolation, noop parks schedules |
| Frontend integration | PASS | Storage UI, `.kspm` picker/URL install, source chips, samples tab, Studio 9 tabs building a complete `.kspm` |
| Docs synchronized | PASS | API routes, mod feature page, migrations list (96), futures entries, vs/mod comparison |
| Migration safety | PASS | No shipped migration edited; 093/096 added in all three engines |

## Residual gaps (honest)

1. **No live end-to-end run.** Install/activate/upgrade/storage relocation and
   schedule dispatch were verified by unit tests, typecheck and build only; no
   panel was started against a real DB with an active Goja mod here.
2. **Storage migration is filesystem-local.** `PUT /api/mods/storage` renames
   the root on the panel host; remote/shared-disk setups are not exercised.
3. **Download excludes runtime data by design.** `.data/` is not exported, so a
   downloaded package is a code/spec snapshot, not a full mod backup.
4. **Fast rebuild variant.** This checkout's `rebuild.sh` is the plain Vite +
   `go build` path; garble/strip/signature stages did not run.
5. **No signing/marketplace.** Packages are unsigned and upgrades are local
   uploads only (documented ecosystem gap, not a regression).

## Changed areas

Backend:
- `panel/backend/internal/modengine/pkgstore.go` (folder store, ZIP validation,
  relocation/quarantine, backup-and-swap `InstallPackage`)
- `panel/backend/internal/models/mod.go`, `modmanifest_validate.go` (unified
  manifest, entrypoints, compatibility)
- `panel/backend/internal/repository/mod_repo.go` (install input, history)
- `panel/backend/internal/api/handlers/mod_handler.go`,
  `mod_storage_handler.go`, `mod_samples.go`
- `panel/backend/internal/api/server.go` (mod routes)
- migrations `093_mod_upgrade_history.sql`, `096_drop_mod_engine_versions.sql`
  (mysql/postgres/sqlite)

Frontend:
- `panel/frontend/src/shared/lib/kspm.ts` + tests (browser `.kspm` builder)
- `panel/frontend/src/shared/types/mod.ts`
- `panel/frontend/src/features/mods/{api,components,pages}/*`
- `panel/frontend/src/shared/components/ui/Slot.tsx`

Build/docs:
- `docs/panel/reference/05-api-endpoints.md`
- `docs/panel/reference/02-migrations-list.md`
- `docs/panel/features/07-mods.md`
- `docs/vs/mod.md`
- `docs/futures.md`
- `MOD_SYSTEM_FINAL_AUDIT.md` (this file)
