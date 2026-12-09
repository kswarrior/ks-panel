# Mods

Backend: `mod_handler.go`, `mod_events.go`, `mod_hostops.go`, `mod_samples.go`, `mod_settings_handler.go`, `mod_storage_handler.go`.
Repo: `mod_repo.go`, `mod_settings_repo.go`. Models: `mod.go`, `moddeps.go`, `modmanifest_validate.go`, `modver.go`.
Migrations: 017, 020, 027, 036, 081, 083, 093, 096. Permission: MANAGE_MODS umbrella + CRUD + scope.

## Concept
A mod is a `.kspm` ZIP package (`manifest.json` at the archive root plus the files its
`entrypoints` and slots reference). Installs extract into a folder-per-mod store under
`<datadir>/mods/<slug>/`; the original ZIP is not kept. Backup-and-swap upgrades snapshot the
previous tree, preserve the mod's `.data/` directory, and remove the old snapshot on success so a
failed upgrade can roll back. The storage root can be relocated from Mods → Settings via
`GET/PUT /api/mods/storage` (validate-only and migrate modes; the old root is never deleted).

Mods install inactive. Activation is gated by explicit per-capability grants. Goja-scripted
backend code runs in the panel process through the mod engine (eventbus, sandbox, storage, typed
settings). Built-in samples are generated from code in `mod_samples.go` — there is no on-disk
`mod_samples/` source directory.

## Frontend
`features/mods/`: Mods, ModStudio (9 tabs, builds a complete `.kspm` in the browser, Raw JSON
import/export), ModScreen, ModStats, ModDetail, ModSchedules. ModDownload/installation accepts
`.kspm` only; downloads re-zip the installed folder (excluding `.data`/`.system`) so it can be
re-installed.

## Mod engine
`internal/modengine/`: engine, eventbus, sandbox, storage, settings, status, `pkgstore.go`
(folder store, ZIP validation, relocation/quarantine). Mods can request DB read/write, terminal,
container/VM control; admin approves capabilities. `requires.panel|engine|sdk` plus
`requires.mods` drive compatibility and dependency ordering; `provides`/`conflicts` enforce
single-owner tokens. Migration 096 removed the obsolete per-row `mods.engine_version` column.
