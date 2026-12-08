# Mod System — Final Audit

Date: 2026-12-08
Scope: panel mod system (`panel/backend/internal/models`, `modengine`,
`api/handlers` mod surfaces, scheduler, `panel/frontend/src/features/mods`),
the slot registry, manifest schedules (M12), derived lifecycle status, and the
build-tag default.

## Verdict

**PASS** for the scoped verification below. Every feature item ended with a
real build/test/typecheck run, and the final gate (`bash rebuild.sh`) completed
at version **1.0.401**.

Caveats are recorded under *Residual gaps*: the Goja schedule dispatcher is
unit-tested but not exercised end-to-end with a live panel, and this checkout's
`rebuild.sh` is the fast “unsafe” variant (no garble/hardened verification
stage).

## Verification evidence

| Check | Command | Result |
|---|---|---|
| Backend build (noop runtime) | `cd panel/backend && go build ./...` | PASS (no output) |
| Backend build (Goja runtime) | `cd panel/backend && go build -tags modengine_goja ./...` | PASS (no output) |
| Models + engine + cron tests | `go test ./internal/models/ ./internal/modengine/ ./internal/cron/` | PASS — `models` 0.017s, `modengine` 0.196s, `cron` cached |
| Goja engine tests | `go test -tags modengine_goja ./internal/modengine/` | PASS — 0.556s |
| Status handler tests | `go test ./internal/api/handlers/ -run 'TestEvaluateModStatus|TestModStatus'` | PASS — 0.010s |
| gofmt (touched Go files) | `gofmt -l <touched files>` | PASS (empty) |
| Frontend typecheck | `cd panel/frontend && npm run typecheck` | PASS (`tsc --noEmit`, no errors) |
| Frontend production build | `cd panel/frontend && npm run build` | PASS — 1422 modules, built in 24.42s |
| Final gate | `bash rebuild.sh` | PASS — frontend + `kspanel` (62M) + `ksedge` (16M), checksums stamped, `version.json` = 1.0.401 |

## Feature checklist

| Item | Status | Evidence |
|---|---|---|
| Slot `order` declared in the manifest | PASS | `models.SlotDefinition.Order`, validated ±1,000,000 in `modmanifest_validate.go` |
| Deterministic slot render order | PASS | `modengine.RegisteredSlot.Order` + `rebuildSlotsLocked` sorts by (order, mod slug, slot name); frontend `Slot.tsx` re-sorts mounts with the same tie-break; test `modengine/slots_order_test.go` |
| Mod-screen sidebar ordering | PASS | `Sidebar.tsx` prefers slot `order`, then legacy `props.order`, then 1000 |
| Studio slot order editing | PASS | `ModStudio.tsx` order field + help text |
| Manifest cron schedules (M12) | PASS | `models.ModScheduleDefinition`, `MaxManifestSchedules=16`, cron/location validation, duplicate rejection; tests `models/schedules_validate_test.go` |
| Runtime schedule registration + sweep | PASS | `modengine/schedules.go`: `RegisteredSchedule`, per-entry schedule state, `RunDueSchedules` advances before dispatch, `ActiveSchedules`; `scheduler.go` one-minute sweep; tests `modengine/schedules_test.go` |
| Schedule error isolation | PASS | Invalid/missing handlers are logged and skipped; a schedule whose handler is missing still advances to avoid tight re-fire loops |
| Noop runtime behavior | PASS | Noop build parks schedules with a warn log and never invokes handlers (`RunDueSchedules` returns 0) |
| Derived lifecycle state | PASS | `mod_status_handler.go`: `installed/pending/ready/running/error/updating/incompatible/blocked` + reason, dependencies, conflicts, incompatibility, runtime; test `mod_status_test.go` |
| Status surfaced on the list | PASS | `modResponse.Status` filled by `evaluateModStatus` for every row in `ListModsHandler` |
| Status route | PASS | `GET /api/mods/{id}/status` registered in `api/server.go`, view-gated with the same ownership scope as `GetMod` |
| Mods list sorting + lifecycle filter | PASS | Name A→Z/Z→A, newest/oldest, status-urgency sort; lifecycle filter in the filter dropdown |
| Mods list status counts | PASS | Running / ready / pending / blocked / failed counts derived from the new `status` field with an active/pending fallback |
| Mods list bulk actions | PASS | Select shown / per-card checkboxes + bulk activate, deactivate, delete (with confirm); pending grants are reported as skipped, not forced |
| Mod detail 10-section tabs | PASS | Overview, Permissions, Settings, Slots, Hooks, Schedules, History, Logs, Metadata, Diagnostics; includes status banner, grant evidence and raw manifest |
| Schedules page reflects real cron | PASS | `ModSchedules.tsx` lists `engine.schedules` with next run, mod link, timezone and noop notice |
| Goja runtime is the default build | PASS | `rebuild.sh`: `GO_BUILD_TAGS="${GO_BUILD_TAGS-modengine_goja}"` for `kspanel`; edge built without tags |
| AI skill docs kept in contract | PASS | `aiskills/mods.md` documents slot `order` and stays within the ~3.2KB cap (3212 bytes) |
| Migration safety | PASS | No migration added or edited; existing shipped migrations untouched |

## Residual gaps (honest)

1. **M12 shape differs from the plan sketch.** The plan proposed
   `ks.timers.setTimeout/setInterval/clear`; the shipped implementation is
   manifest-declared cron schedules (`schedules[]` + exported handler), which
   keeps schedules declarative and runtime-only. Timer bindings are not
   implemented.
2. **No live end-to-end run.** Schedule dispatch, lifecycle transitions and the
   new UI were verified by unit tests, typecheck and build only; no panel was
   started against a real DB with an active Goja mod in this environment.
3. **Full `go test ./...` was not run.** Verification was scoped per the loop
   to the touched packages (`models`, `modengine`, `cron`, targeted handler
   tests).
4. **Bulk activation is best-effort.** Mods with pending grants are skipped and
   reported; they still require the existing per-mod approval modal.
5. **List status derivation is per-row.** `ListModsHandler` evaluates every row
   against the installed catalog; fine at current catalog sizes, but it is O(n²)
   if thousands of mods are ever installed.
6. **Fast rebuild variant.** The `rebuild.sh` in this checkout is the minimal
   “sREBUILD” path (plain Vite + plain `go build`), so garble/strip/signature
   verification stages referenced by the older loop notes did not run.

## Changed files

Backend:
- `panel/backend/internal/models/mod.go`
- `panel/backend/internal/models/modmanifest_validate.go`
- `panel/backend/internal/models/schedules_validate_test.go` (new)
- `panel/backend/internal/modengine/engine.go`
- `panel/backend/internal/modengine/schedules.go` (new)
- `panel/backend/internal/modengine/schedules_test.go` (new)
- `panel/backend/internal/modengine/slots_order_test.go` (new)
- `panel/backend/internal/modengine/status.go`
- `panel/backend/internal/api/handlers/mod_status_handler.go` (new)
- `panel/backend/internal/api/handlers/mod_status_test.go` (new)
- `panel/backend/internal/api/handlers/mod_handler.go`
- `panel/backend/internal/api/server.go`
- `panel/backend/internal/scheduler/scheduler.go`
- `panel/backend/internal/aiskills/mods.md`

Frontend:
- `panel/frontend/src/shared/types/mod.ts`
- `panel/frontend/src/features/mods/api/mods.ts`
- `panel/frontend/src/features/mods/pages/Mods.tsx`
- `panel/frontend/src/features/mods/pages/ModDetail.tsx`
- `panel/frontend/src/features/mods/pages/ModSchedules.tsx`
- `panel/frontend/src/features/mods/pages/ModStudio.tsx` (slot order input)
- `panel/frontend/src/shared/components/ui/Slot.tsx`
- `panel/frontend/src/shared/components/layout/Sidebar.tsx`

Build/docs:
- `rebuild.sh`
- `plan/mod.md` (M12 marked done)
- `docs/vs/mod.md` (diagnostics row + score 92, total 1,092)
- `MOD_SYSTEM_FINAL_AUDIT.md` (this file)
