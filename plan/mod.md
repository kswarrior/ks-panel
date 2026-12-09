# KS Panel — Complete Mod System Architecture Redesign
## Unified `.kspm` ZIP Packages + Folder-Based Disk Storage

You are working on my existing **KS Panel** repository.

I want you to completely redesign and finalize the existing Mod system around a single package format: **`.kspm`**.

This is a pre-release project. KS Panel has not been publicly released yet, so do not build a compatibility system for old Mod formats or introduce staged implementation generations.

This is one complete implementation. Do not divide it into V1, V2, V3, phases, editions, or separate future implementations.

Your responsibility is to inspect the existing codebase, redesign the architecture, implement all backend and frontend changes, remove the obsolete implementation, and verify that the complete system works.

---

# 1. Core Concept

The KS Panel Mod system must work with ZIP-based `.kspm` packages.

A Mod is a complete package containing its own files and directory structure.

A Mod package can contain:

- A configuration/manifest file.
- An icon.
- Images (`.png`, `.jpg`, `.webp`, `.svg`, etc.).
- Videos (`.mp4`, `.webm`, etc.).
- JavaScript source files.
- Frontend code.
- Backend code.
- CSS and stylesheets.
- JSON configuration files.
- Documentation (`.md`, `.txt`).
- Fonts.
- Additional assets.
- Other required files.

Think of the organization of a Minecraft Bedrock `.mcpack` package: one archive contains the manifest, icon, configuration, assets, and other files needed by the package.

KS Panel must use the same general packaging concept, adapted for panel Mods.

**Important distinction:**

- `.kspm` = installable and downloadable ZIP package.
- Installed Mod = extracted directory on the panel host.
- Each Mod has its own directory.
- The directory contains the Mod's actual files.
- The panel must read and serve the Mod's files directly from disk.

Do not use a database as the main storage location for Mod files.

The database should store Mod metadata, permissions, settings, activation state, ownership, and other necessary records. Actual package files and assets must live on disk.

---

# 2. Permanent Mod Storage Location

Create a dedicated Mod storage directory.

Default location:

`~/.ks/panel/mods/`

Resolve `~` using the actual home directory of the operating-system account running the KS Panel backend.

Do not hardcode a particular user's home directory.

For example:

`/home/paneluser/.ks/panel/mods/`

or the equivalent Windows home directory where supported.

The directory structure should look like:

```text
~/.ks/
└── panel/
    └── mods/
        ├── example-mod/
        │   ├── manifest.json
        │   ├── icon.png
        │   ├── README.md
        │   │
        │   ├── frontend/
        │   │   ├── bundle.js
        │   │   ├── styles.css
        │   │   └── components/
        │   │
        │   ├── backend/
        │   │   ├── main.js
        │   │   └── helpers.js
        │   │
        │   ├── assets/
        │   │   ├── images/
        │   │   ├── videos/
        │   │   └── fonts/
        │   │
        │   ├── config/
        │   │   └── settings.json
        │   │
        │   └── .data/
        │
        ├── another-mod/
        │   ├── manifest.json
        │   ├── icon.png
        │   ├── frontend/
        │   ├── backend/
        │   ├── assets/
        │   └── .data/
        │
        └── .system/
            ├── snapshots/
            ├── quarantine/
            └── metadata/
```

This is an example structure, not a requirement that every Mod must contain every directory.

Only the files a Mod actually needs should be present.

### Important storage rules

1. Every installed Mod gets its own directory named after its unique slug.
2. All package files are extracted into that directory.
3. The directory is the canonical installed copy.
4. Do not store every Mod as a ZIP inside `mod-packages/`.
5. Do not create a second permanent extraction directory such as `mod-work/`.
6. Do not rely on a temporary extraction directory for normal Mod operation.
7. Mod assets must remain available after a panel restart.
8. Deactivating a Mod must not delete its directory or files.
9. Updating a Mod must not accidentally erase its persistent data.
10. Deleting a Mod should remove its directory only after the user confirms the deletion.

The `.data/` directory is reserved for persistent runtime data. Protect it from package overwrites and exclude it from package exports by default. Do not allow package archives to supply or overwrite this reserved directory.

---

# 3. Mod Storage Location Settings

Add a dedicated **Settings button** to the action pill on the main Mods page.

The action pill should provide access to the Mod storage configuration.

This setting must allow an administrator to change where KS Panel stores installed Mod directories.

### Settings UI

Create a clean settings interface containing:

- Current storage location.
- Default storage location.
- Custom storage path input.
- Directory validation.
- Save/apply action.
- Storage status.
- Error messages.
- Migration confirmation when existing Mod directories need to be moved.

Example:

```text
Mod Storage Settings

Current Location
/home/paneluser/.ks/panel/mods/

Default Location
~/.ks/panel/mods/

Custom Location
/var/lib/ks-panel/mods/

[Validate Directory]
[Save Location]
```

### Requirements

- The default location must be `~/.ks/panel/mods/`.
- The administrator can specify another directory on the panel host.
- The location must be stored persistently.
- The directory must survive panel restarts.
- The backend must be responsible for creating and validating the directory.
- The UI must display the actual resolved absolute path.
- Do not treat the path as a directory on the administrator's browser computer. It is a path on the machine running KS Panel.
- Do not allow an unauthorized user to change the location.

### Changing the storage location

Implement safe storage relocation.

When the administrator changes the root directory:

1. Validate the destination.
2. Check whether it is writable.
3. Check available directory permissions.
4. Detect existing Mod directories.
5. Display what will be migrated.
6. Require confirmation before migrating existing Mods.
7. Copy the existing Mod directories into a staging directory at the destination.
8. Verify the copied files and their integrity.
9. Switch the active storage configuration only after successful verification.
10. Preserve the original directory until the migration has been successfully committed.
11. Recover safely if any step fails.

Do not silently delete the previous directory.

Do not allow invalid paths, symlink-based escape from the chosen root, dangerous filesystem targets, or accidental replacement of unrelated data.

---

# 4. `.kspm` Package Structure

Every installable Mod must be distributed as a `.kspm` file.

A `.kspm` file is a ZIP archive using a specific KS Panel Mod package structure.

Example:

```text
example-mod.kspm
│
├── manifest.json
├── icon.png
├── README.md
│
├── frontend/
│   ├── bundle.js
│   ├── styles.css
│   └── components/
│       └── ExampleComponent.js
│
├── backend/
│   ├── main.js
│   └── helpers.js
│
├── assets/
│   ├── logo.png
│   ├── preview.png
│   └── intro.mp4
│
└── config/
    └── defaults.json
```

The package must contain a canonical `manifest.json` at the archive root.

Do not search arbitrary JSON files to guess which one is the Mod manifest.

Do not support multiple competing manifest files.

Do not use YAML as a fallback.

Do not require a `spec.json` override.

### Manifest example

Use a unified JSON-based Mod definition.

Example:

```json
{
  "name": "Example Mod",
  "slug": "example-mod",
  "version": "1.0.0",
  "description": "An example KS Panel Mod.",
  "author": "Example Developer",
  "icon": "icon.png",

  "entrypoints": {
    "frontend": "frontend/bundle.js",
    "backend": "backend/main.js"
  },

  "permissionsRequested": [],

  "slots": [],
  "hooks": [],
  "schedules": [],
  "settings": [],
  "permissionsDeclared": [],

  "requires": {},
  "provides": [],
  "conflicts": []
}
```

This is an illustrative structure. Inspect the current Mod engine and preserve the existing capabilities and required data.

### Manifest requirements

- JSON only.
- One unified manifest definition.
- One canonical filename.
- Strict validation.
- Unique Mod slug.
- Valid file references.
- Explicit entrypoints.
- Valid permissions.
- Valid settings definitions.
- Valid hooks, slots, and schedules.
- Dependency and conflict checks where applicable.
- Proper validation of file paths referenced by the manifest.

Do not add `manifestVersion`, `engineVersion`, or `apiVersion` schema-generation fields.

Do not implement version-specific manifest parsers.

The Mod's own `version` field is allowed because it identifies the Mod's release, not a generation of the KS Panel Mod format.

---

# 5. Remove the Old YAML Mod System Completely

Completely remove YAML-based Mod functionality from the Mod system.

This includes:

- YAML Mod definitions.
- YAML Mod manifests.
- YAML parsing for Mods.
- YAML-based Mod loading.
- YAML-based Mod installation.
- YAML-based Mod configuration.
- YAML Mod validation.
- YAML Mod editors.
- YAML Mod examples.
- YAML Mod import/export.
- YAML Mod-specific compatibility layers.
- YAML Mod-specific API handlers.
- YAML Mod-specific frontend components.
- YAML Mod-specific documentation.
- Unused Mod YAML dependencies.

Do not keep the YAML implementation hidden behind a compatibility flag.

Do not keep two parallel Mod systems.

Do not retain old Mod format fallback logic.

**Important scope restriction:** Remove YAML functionality belonging to the Mod system. Do not accidentally remove unrelated KS Panel features that use YAML, such as the separate instance-pages system, unless a direct dependency on the Mod redesign requires a carefully verified change.

After implementation, the Mod system must have one package format: `.kspm`.

---

# 6. Remove Mod Schema Generations

The Mod system must have one unified definition and one unified implementation.

Remove the old Mod manifest generation architecture:

- No Mod manifest v1.
- No Mod manifest v2.
- No Mod manifest v3.
- No engineVersion generation branches.
- No apiVersion generation branches.
- No legacy `manifest.ksmod` fallback.
- No version-specific manifest conversion.
- No compatibility parser for old unreleased Mod formats.

Refactor existing types into one unified model.

For example:

- `ModManifestV2` becomes a unified `ModManifest`.
- Unify validation into one manifest validator.
- Unify package loading.
- Unify runtime initialization.
- Unify frontend bundle discovery.
- Unify backend entrypoint handling.

Do not remove the Mod's own release version field or operational runtime modes such as noop/goja merely because they are not package schema generations.

This is a pre-release redesign. Do not spend implementation effort maintaining unreleased legacy formats.

---

# 7. Installation Workflow

The primary installation method must be `.kspm` ZIP upload.

### Installation sequence

1. Administrator opens the Mods page.
2. Clicks Install Mod.
3. Selects a `.kspm` file.
4. Panel receives the uploaded archive.
5. Backend validates the archive.
6. Backend reads and validates `manifest.json`.
7. Backend validates the Mod slug.
8. Backend checks whether the Mod already exists.
9. Backend validates the package's directory structure and entrypoints.
10. Backend checks all archive security restrictions.
11. Backend extracts the archive into a temporary staging directory.
12. Backend verifies the extracted files.
13. Backend commits the directory atomically to:

`<configured-mod-root>/<slug>/`

14. Database records are created or updated.
15. Mod permissions are seeded as ungranted.
16. Mod is installed in the inactive state.
17. The frontend refreshes the Mods list.

Do not activate a Mod automatically after installation.

The administrator must explicitly approve permissions and activate it.

### Package installation errors

Provide useful errors for:

- Invalid ZIP.
- Invalid `.kspm`.
- Missing `manifest.json`.
- Invalid manifest JSON.
- Invalid slug.
- Duplicate Mod.
- Missing entrypoint.
- Invalid asset path.
- Unsupported archive structure.
- Excessive archive size.
- Excessive file count.
- Insufficient disk space.
- Destination not writable.
- Extraction failure.
- Package integrity failure.

Do not expose internal filesystem paths or sensitive server information to unauthorized users.

---

# 8. Package Security

ZIP extraction must be treated as untrusted input.

Implement strong validation.

At minimum, defend against:

- ZIP Slip.
- Path traversal.
- Absolute paths.
- Windows drive-prefix paths.
- Backslash-based traversal.
- Null bytes.
- Symlink entries.
- Duplicate paths after normalization.
- Case-collision problems where relevant.
- ZIP bombs.
- Excessive entry counts.
- Excessive total uncompressed size.
- Excessive individual file size.
- Invalid file types.
- Archive entries targeting reserved system directories.

Use configurable, bounded extraction limits. Keep limits practical for legitimate Mods containing images and video while preventing resource exhaustion.

Use streaming extraction rather than unnecessarily loading the entire archive into memory.

Validate all paths after normalization and ensure every extracted destination remains inside the staging directory.

The installer must never write archive-controlled paths directly into arbitrary host locations.

Use staging and atomic commit so a failed installation cannot leave a partially installed Mod.

Do not trust the file extension alone. Verify that the uploaded file is actually a valid ZIP archive.

---

# 9. Mod File Access and Asset Serving

All Mod resources must be loaded from the configured storage root.

Example:

`~/.ks/panel/mods/example-mod/`

The existing asset API must be updated to use the new directory structure.

Example API design:

```text
GET /api/mods/assets/{slug}/{path}
```

The endpoint must support nested files.

Examples:

```text
/api/mods/assets/example-mod/icon.png
/api/mods/assets/example-mod/assets/logo.png
/api/mods/assets/example-mod/assets/intro.mp4
/api/mods/assets/example-mod/frontend/styles.css
```

Requirements:

- Correct MIME type.
- Correct content length where available.
- Safe handling of binary files.
- Appropriate caching.
- Cache invalidation after updates.
- Path traversal protection.
- Authentication and authorization.
- Access checks for Mod state where needed.
- Efficient streaming for larger assets.
- Correct handling of files with spaces and special characters.

Do not read all assets into memory just to serve them.

Never expose `.data/`, `.system/`, snapshots, internal metadata, or private runtime files through the public asset endpoint.

Only serve files intentionally available to the relevant Mod frontend.

---

# 10. Preserve and Integrate Existing Mod Engine Features

Do not redesign the package format by destroying the actual Mod engine.

Inspect and preserve the useful existing functionality.

The following functionality must continue working with the new folder-based package architecture.

### Mod lifecycle

- Install.
- Activate.
- Deactivate.
- Update.
- Delete.
- Rollback.
- Lifecycle status.
- Runtime status.
- Error isolation.
- Engine-wide kill switch.

### Permission system

- Requested capabilities.
- Explicit administrator approval.
- Capability grants.
- Grant revocation.
- Custom Mod permissions.
- Permission ownership.
- Permission checks on every host operation.
- Fail-closed behavior.

Installing a Mod must not automatically grant its requested permissions.

### Backend runtime

Preserve the existing Goja integration and its sandbox boundaries.

Preserve:

- `ks.events`.
- `ks.settings`.
- `ks.storage`.
- `ks.db`.
- `ks.files`.
- `ks.exec`.
- `ks.console`.
- `ks.container`.
- `ks.vm`.
- `ks.permissions`.
- `ks.capabilities`.
- `ks.log`.

Only declared backend entrypoints may be executed.

Do not execute arbitrary `.js` files just because they exist in a package.

Do not expose raw operating-system access, unrestricted filesystem access, unrestricted network access, `require`, `process`, or other dangerous host interfaces to Mod code.

All existing capability checks must remain effective.

### Frontend integration

Preserve:

- Frontend bundle loading.
- React component registration.
- Mod slots.
- Slot ordering.
- Slot context.
- Mod screens.
- Frontend error boundaries.
- Bundle synchronization.
- Asset loading.
- Activate/deactivate refresh behavior.

Frontend code must be loaded from the actual installed Mod directory.

### Other functionality

Preserve:

- Event hooks.
- Pre-hooks and post-hooks.
- Cron schedules.
- Typed Mod settings.
- Namespaced Mod storage.
- Logs.
- Runtime diagnostics.
- Dependency and conflict checks.
- Mod ownership.
- Mod download.
- Rollback snapshots.

All these features must work with the new storage architecture.

Do not remove a functioning feature simply because its implementation currently depends on the old package store or extracted work directory. Refactor that dependency instead.

---

# 11. Update and Rollback System

Updating a Mod must replace its package-owned files without accidentally destroying its persistent data.

### Update process

1. Upload the new `.kspm`.
2. Validate the archive and manifest.
3. Confirm the slug matches the installed Mod.
4. Require the Mod to be inactive before updating.
5. Create a recoverable snapshot of the current package.
6. Stage the replacement files.
7. Preserve `.data/`.
8. Validate the new package.
9. Atomically replace the package-owned files.
10. Update database metadata and package integrity information.
11. Re-evaluate permissions.
12. Newly requested capabilities must require administrator approval.
13. Mark the Mod as installed/inactive until explicitly activated.

### Rollback

Preserve the existing rollback functionality.

Snapshots should be stored safely under the internal storage area.

Rollback must restore:

- Previous manifest.
- Previous Mod package files.
- Previous package integrity information.
- Relevant metadata.

Do not restore old persistent runtime data over newer data unless that is explicitly part of the rollback design.

A failed update or rollback must leave the previous working Mod recoverable.

---

# 12. Download and Export

Every installed Mod must be downloadable as a `.kspm` file.

The download process must:

1. Read the actual installed Mod directory.
2. Read the canonical manifest.
3. Package its distributable files.
4. Preserve directory structure.
5. Include the icon and assets.
6. Include frontend and backend files.
7. Exclude `.system/`.
8. Exclude `.data/` by default.
9. Exclude temporary files and internal snapshots.
10. Produce a valid `.kspm` ZIP archive.

The downloaded archive must be installable again through the normal installation workflow.

Do not require a second package storage directory just to support downloads.

---

# 13. Mod Studio and Other Installation Methods

Inspect the existing Mod Studio, sample Mods, URL installation, and JSON installation code.

The final system must have one installation format: `.kspm`.

Apply these rules:

- File upload installs `.kspm`.
- URL installation, if retained, must download and validate a `.kspm` archive.
- Built-in sample Mods must use actual `.kspm` packages.
- Mod Studio may remain as a package-authoring tool, but its output must be a complete `.kspm` package.
- Mod Studio must not install a raw manifest directly into the database.
- Direct JSON-only Mod installation must be removed.
- YAML-based installation must be removed.

Do not introduce alternative installation formats.

If an existing feature cannot be preserved without bypassing the package model, refactor it to produce or consume `.kspm`.

---

# 14. Database and Filesystem Responsibilities

Keep the separation clear.

### Database

The database should store:

- Mod ID.
- Name.
- Slug.
- Description.
- Mod release version.
- Author.
- Installation timestamp.
- Owner ID.
- Active state.
- Permissions.
- Permission grants.
- Typed settings.
- Runtime status metadata.
- Package integrity hash.
- Update/history metadata.
- Persistent Mod storage records where already required.
- Configured Mod storage root.

### Filesystem

The filesystem stores:

- `manifest.json`.
- Mod icon.
- Frontend code.
- Backend code.
- Images.
- Videos.
- Fonts.
- Stylesheets.
- JSON configuration files.
- Documentation.
- Other package resources.
- Persistent `.data/` directory.
- Internal snapshots and recovery metadata.

Do not store large files as database blobs.

Do not store the same installed Mod files in multiple permanent locations.

Make the configured storage root the single source of truth for installed package files.

---

# 15. Startup and Recovery

When KS Panel starts:

1. Load the configured Mod root.
2. Resolve its absolute path.
3. Verify that the directory exists or create it.
4. Verify permissions.
5. Scan installed Mod directories.
6. Read and validate each `manifest.json`.
7. Reconcile filesystem Mods with database records.
8. Verify package integrity where recorded.
9. Detect missing directories.
10. Detect directories containing invalid Mod packages.
11. Detect interrupted installation/update states.
12. Recover from valid snapshots where possible.
13. Quarantine invalid packages safely.
14. Boot active Mods using the existing lifecycle engine.

One broken Mod must not crash the entire panel.

Do not silently delete unknown directories or package files during startup.

Do not automatically activate a Mod whose permissions are incomplete or whose integrity checks fail.

Report recovery problems through appropriate logs and diagnostics.

---

# 16. API and Frontend Refactoring

Review every existing Mod API route and frontend component.

Refactor all Mod-related APIs to use the unified package architecture.

There must be no separate Mod API generation for old manifest generations.

Remove versioned Mod-specific API paths introduced only for the previous engine generations and replace them with consistent, unversioned Mod routes where appropriate.

For example:

```text
GET    /api/mods
POST   /api/mods
GET    /api/mods/{id}
PUT    /api/mods/{id}
DELETE /api/mods/{id}

POST   /api/mods/upload
POST   /api/mods/{id}/update
POST   /api/mods/{id}/activate
POST   /api/mods/{id}/deactivate
GET    /api/mods/{id}/download

GET    /api/mods/storage
PUT    /api/mods/storage

GET    /api/mods/slots
GET    /api/mods/assets/{slug}/{path}
```

These are suggested route shapes. Follow the repository's existing router and conventions, avoiding conflicts and duplicate APIs.

Update:

- API handlers.
- Route registration.
- API client.
- TypeScript interfaces.
- Mod list page.
- Mod detail page.
- Install dialog.
- Update flow.
- Download flow.
- Storage settings UI.
- Mod Studio, if retained.
- Samples.
- Logs.
- Schedules.
- Slot loader.

The Mods page must show correct package information and status.

The Settings button must be accessible from the Mods page action pill.

Keep the existing UI design language and shared components.

Do not create an unrelated design system or redesign the rest of KS Panel.

---

# 17. Security and Permission Requirements

Retain and strengthen the existing security model.

Required safeguards:

- ZIP validation.
- Safe extraction.
- Path confinement.
- Symlink rejection.
- Archive size limits.
- Entry count limits.
- File size limits.
- Manifest validation.
- Slug validation.
- Backend entrypoint validation.
- Package integrity verification.
- Capability-based permissions.
- Explicit administrator approval.
- Permission re-checks on host API calls.
- Safe asset serving.
- Storage path authorization.
- Safe storage relocation.
- Secure snapshots.
- Safe deletion.
- Proper ownership checks.
- Error isolation.

The Mods system must not permit a malicious archive or Mod to write arbitrary files outside its own allowed directory.

Do not weaken the current Goja sandbox or expose extra host permissions while changing the package format.

---

# 18. Testing Requirements

Add or update comprehensive tests.

### Backend tests

Test:

- Default storage path resolution.
- Custom storage path configuration.
- Invalid storage directory rejection.
- Storage directory creation.
- Storage relocation.
- Failed relocation recovery.
- Valid `.kspm` installation.
- Invalid ZIP rejection.
- Missing manifest rejection.
- Invalid manifest rejection.
- Duplicate Mod handling.
- Nested asset extraction.
- PNG and MP4 assets.
- Path traversal protection.
- Symlink rejection.
- ZIP bomb protection.
- Excessive archive entry rejection.
- File size enforcement.
- Atomic installation.
- Failed installation cleanup.
- Mod directory discovery.
- Restart persistence.
- Asset serving.
- Update.
- Rollback.
- `.data/` preservation.
- Package export.
- Re-import of exported packages.
- Permission grants.
- Activation and deactivation.
- Runtime error isolation.

### Frontend tests

Test:

- Mods page loading.
- Mod list.
- Mod installation.
- Upload validation feedback.
- Settings button.
- Storage configuration.
- Directory validation feedback.
- Migration confirmation.
- Update interface.
- Download interface.
- Error messages.
- Mod details.
- Permissions.
- Logs.
- Existing Mod controls.

### Integration tests

Where practical, test a complete flow:

```text
Create a .kspm package
        ↓
Upload the package
        ↓
Validate the ZIP
        ↓
Extract into configured storage
        ↓
Create database records
        ↓
Display Mod in the UI
        ↓
Grant permissions
        ↓
Activate Mod
        ↓
Load backend/frontend resources
        ↓
Restart panel
        ↓
Discover and load installed Mod again
        ↓
Download Mod as .kspm
        ↓
Reinstall exported package
```

---

# 19. Existing Codebase Inspection

Before changing code, inspect the actual repository.

Pay particular attention to:

Backend:

- `internal/models/mod.go`
- `internal/models/modmanifest_validate.go`
- `internal/modengine/`
- `internal/modengine/pkgstore.go`
- `internal/modengine/engine.go`
- `internal/modengine/sandbox.go`
- `internal/modengine/runtime.go`
- `internal/modengine/storage.go`
- `internal/modengine/settings.go`
- `internal/modengine/hostops.go`
- `internal/modengine/status.go`
- `internal/api/handlers/mod_handler.go`
- `internal/api/handlers/mod_status_handler.go`
- `internal/api/handlers/mod_hostops.go`
- `internal/api/server.go`
- `internal/scheduler/scheduler.go`

Frontend:

- `panel/frontend/src/features/mods/`
- `panel/frontend/src/features/mods/api/mods.ts`
- `panel/frontend/src/shared/types/mod.ts`
- `panel/frontend/src/shared/components/layout/Sidebar.tsx`

Also inspect database migrations, tests, documentation, build scripts, examples, and all references to the existing Mod package storage.

The paths above are based on the existing project audit. Verify actual current paths before editing.

Do not assume the written architecture document is more accurate than the current source code.

---

# 20. Complete Removal and Repository Audit

Search the complete repository for obsolete Mod architecture references.

Search for terms including:

```text
yaml
yaml.v
ModManifestV2
engineVersion
apiVersion
manifest.ksmod
spec.json
mod-packages
mod-work
.ksextracted
/api/mods/v1
/api/mods/v2
/api/mods/v3
```

Review every match.

Remove references that belong to the old Mod implementation.

Do not blindly delete unrelated YAML functionality or unrelated storage systems.

Remove:

- Obsolete source code.
- Obsolete types.
- Unused validators.
- Unused handlers.
- Unused frontend components.
- Unused dependencies.
- Obsolete database migrations where safe.
- Outdated tests.
- Old sample packages.
- Obsolete documentation.
- Dead compatibility branches.

Do not leave dead code simply because the new implementation works alongside it.

Update the documentation to describe the actual final system.

---

# 21. Final Acceptance Criteria

The implementation is complete only when all of the following are true:

- KS Panel Mods use `.kspm` ZIP packages.
- Every installed Mod lives in its own directory.
- Default storage is `~/.ks/panel/mods/`.
- Administrators can change storage from the Mods page action pill.
- Storage survives a panel restart.
- Existing package files are served from the configured directory.
- ZIP installation is secure and atomic.
- Exported `.kspm` packages can be installed again.
- Images, videos, code, stylesheets, and other assets work.
- Persistent Mod data is protected during updates.
- The existing runtime and permissions continue working.
- YAML-based Mod functionality is completely removed.
- Old Mod manifest generations are completely removed.
- There is only one unified Mod package definition.
- There are no parallel Mod package storage systems.
- There are no unnecessary versioned Mod API generations.
- No unrelated KS Panel features are broken.

### Verification

Run the project's real checks, including:

```bash
gofmt -w .
go test ./...
```

Run the frontend's actual:

```text
TypeScript typecheck
Lint
Production build
```

Also run:

```bash
bash rebuild.sh
```

Use the repository's actual test and build commands where they differ from these examples.

Fix all regressions caused by the changes.

Do not report tests as passing unless they were actually executed and passed.

---

# Final Instruction

Implement this as a complete redesign of the existing KS Panel Mod system.

Do not just create a design document or provide recommendations.

Do not stop after inspecting the repository.

Do not implement only the upload dialog or storage settings button.

Complete the backend, frontend, filesystem architecture, package validation, installation, updating, deletion, export, recovery, migrations, documentation, and tests.

Keep the existing useful Mod engine capabilities while replacing the old package/storage architecture.

**Final architecture:**

`.kspm ZIP package → validation → secure extraction → configured Mods directory → one permanent folder per Mod → runtime loads files from that folder.`

The only Mod package format is `.kspm`.

The installed Mod is a real folder on disk.

The default Mod storage location is `~/.ks/panel/mods/`.

There is no YAML-based Mod system and no old Mod schema-generation system.
