# Theme System — Final Audit

Date: 2026-12-08 · Version: 1.0.409 · Commit: `4c619ddd2`

This audit records what was verified with real commands, not intent. Anything
not exercised in this environment is marked **UNVERIFIED** instead of assumed
passing.

## Summary

The theme system now covers inheritance, light/dark schemes, per-user settings,
safe mode/recovery, server-side validation, ZIP package installs, atomic
version history, user settings persistence, component variants, accessibility
contrast auditing, and hardened URL/ZIP ingestion. Existing local/global theme
precedence, Studio tabs, assignments, marketplace install, export, revision
history and custom CSS behavior are preserved.

## What changed

### Backend

- **Shared validator** — `internal/themeval/themeval.go`: spec/manifest
  validation (IDs, names, inheritance cycles/depth, schemes, settings schema,
  component variants, compatibility, CSS sanitization), per-user settings
  sanitization, and ZIP package parsing (manifest discovery, path-traversal /
  symlink / encryption / expansion / file-count limits).
- **Validation wired into every write path** — create, update, rollback,
  file upload, URL install and marketplace install now reject invalid specs
  before persistence. `POST /api/themes/validate` previews validation without
  writing.
- **Atomic revisions** — `ThemeRepository.UpdateThemeWithRevision` snapshots
  the current row and overwrites it in one transaction, retries duplicate-key
  and transient SQLite/Postgres conflicts. Replaces the racy
  `NextRevision` + `CreateRevision` + `UpdateTheme` sequence.
- **Owner bug fixed** — `ListThemesWithOwner` now selects `owner_id`, so the
  admin theme list reports the real owner instead of zero.
- **Per-user theme settings** — migration `095_theme_user_settings.sql` in
  SQLite, MySQL and Postgres; repository read/upsert/delete; authenticated
  `GET/PUT/DELETE /api/me/theme-settings[/{themeId}]`. Values are validated
  against the theme's current schema; unknown keys dropped, numbers clamped,
  select values checked.
- **ZIP upload/URL install** — manifest files and remote responses are sniffed
  for ZIP; packages are decoded server-side before validation.
- **SSRF hardening extended** — URL installs reject credentials, non-public
  IPs, redirects after three hops, redirects to a different host or scheme,
  and now accept ZIP content types. Existing DNS pinning and size/time limits
  were preserved.

### Frontend

- **Inheritance actually renders** — `resolveThemeFromStore` and the Studio
  edit/begin paths now call `resolveThemeInheritance` with local+global pools.
  Previously a sparse child rendered DEFAULT for every field it did not
  override, and editing a child showed default (not parent) values.
- **Sparse saves** — local and global saves store `buildSparseTheme` output
  for child themes, so parent changes keep flowing into children.
- **Settings API/store** — `fetchThemeSettings`, `saveThemeSettings`,
  `resetThemeSettings`; all previously declared but unimplemented store
  methods are implemented (`loadSettings`, `setThemeSetting`,
  `resetThemeSettings`, `setSchemePreference`, `setPreviewScheme`,
  `enableSafeMode`, `disableSafeMode`, `resolveTheme`, `resolveThemeById`,
  `settingsFor`).
- **Scheme + safe mode UI** — header theme submenu gains light/dark/system
  rows and enable/disable safe mode. `?ks-theme-safe=1|0` is an emergency
  pre-paint escape hatch.
- **Per-user customization panel** — Themes page renders controls for the
  active theme's `settings_schema` (boolean/select/number/range/color/text),
  scheme preference, reset-to-defaults and safe-mode disable.
- **Advanced Studio tab** — parent selection, compatibility versions,
  light/dark scheme token editors, component variant selects, settings-schema
  editor, local validation, server validation, and WCAG contrast audit.
- **ZIP upload UI** — `.zip` accepted; server discovers and validates the
  manifest.

## Verification evidence

Run in this working tree:

| Check | Command | Result |
|---|---|---|
| Go full suite | `cd panel/backend && go test ./...` | **PASS** — all packages ok |
| Theme validator tests | `go test ./internal/themeval/...` | **PASS** — spec/CSS/URL, schemes, settings clamp, inheritance cycle, compatibility, ZIP happy/traversal/duplicate |
| Backend build | rebuild.sh | **PASS** — `kspanel` 63M, `ksedge` 16M |
| Frontend typecheck | `cd panel/frontend && npm run typecheck` | **PASS** — no errors |
| Frontend runtime tests | `npm test` | **PASS** — 15/15 (existing panelApiPath + theme runtime) |
| Frontend production build | `npm run build` / rebuild.sh | **PASS** — Vite build completed |
| Final rebuild gate | `bash rebuild.sh` | **PASS** — version 1.0.409, checksums stamped |

Not run here: live browser interaction against a running panel (OAuth/login,
actual scheme switching, OS reduced-motion, installing a ZIP through the UI).
Marked **UNVERIFIED** rather than claimed.

## Security notes

- Theme authoring remains admin-gated; local themes are user-owned. Raw custom
  CSS is still allowed by design, but validated/sanitized and impossible to
  break out of the `<style>` element.
- Per-user settings cannot emit arbitrary CSS: only schema-declared CSS
  variables / data attributes are applied after server validation.
- URL installs retain SSRF protections (public-IP-only DNS, pinned dial,
  size/time limits) with same-host redirect enforcement added.
- ZIP parsing never extracts to disk and rejects traversal, symlinks,
  encryption, oversized archives and ambiguous manifests.

## Remaining risk / follow-ups

- Real-browser E2E for scheme/settings/safe-mode/Studio flows should be added
  to CI once a runnable panel fixture exists.
- MySQL/Postgres migrations were syntax-reviewed against the runner's
  TEXT→VARCHAR rewrites and type-matched (`theme_id VARCHAR(255)` matches the
  rewritten `themes.id`), but were not executed against live MySQL/Postgres
  servers in this environment.
