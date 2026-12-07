# KS Panel — Template Systems Reference

> **Purpose:** single source of truth for every "template" concept in the codebase.
> Four distinct systems share the word — this doc disambiguates them, shows the
> data flow, and gives authoring rules for each.

---

## 1. Instance Templates (Blueprints) — `templates` table

**What:** Reusable deployment blueprints for docker / lxd / kvm / multipass / host
instances. Created in the **Templates** admin page, linked to nodes, and used by
the **Deploy** form to create instances.

**Storage:** `panel/backend/internal/db/migrations/*/006_templates.sql`
```
templates(id, name, kind, description, image, spec JSON, created_at)
```
- `kind` ∈ {docker, lxd, kvm, multipass, host}
- `spec` = full `TemplateSpec` (ports, mounts, limits, env, install steps,
  actions, labels, healthcheck, advanced runtime fields)

**API:** `handlers/template_handler.go`
- `GET/POST/PUT/DELETE /api/templates`
- `POST /api/templates/url` (SSRF-hardened fetch)
- `GET /api/templates/{id}/download` (synthesizes spec.yaml)

**Frontend:** `panel/frontend/src/features/templates/`
- `Templates.tsx` — grid with `KIND_META` badges, filters, install modal
- `TemplateForm.tsx` — 8 sections: Runtime, Install, Environment, EnvVariables,
  Healthcheck, LabelsDevices, Pages, Actions, SpecPreview
- `TemplateDetail.tsx` + `TemplateStats.tsx` + `TemplateSchedules.tsx`

**Deploy flow:**
```
TemplateForm → serializeSpec() → DeployFormShell → POST /api/instances
  → panel/backend/internal/install/engine.go (edge lifecycle RPC)
  → edge/backend/internal/lifecycle/handler.go → driver.Deploy()
  → instance.config snapshot (spec + overrides baked in)
```

**Authoring:** Use the UI. For CI, POST `/api/templates` with JSON spec; see
`templateFormUtils.ts` for the exact shape.

---

## 2. Instance Pages (YAML) — `instance_pages` table + `instance_pages/pages/*.yaml`

**What:** Per-instance **custom sidebar tabs** authored once as YAML, embedded in
the panel binary, linked into templates, snapshotted into instances, rendered in
the frontend, actions executed on the edge.

**Canonical authoring location:** `instance_pages/pages/*.yaml` (one file per page)

**Content types (mutually exclusive per page):**
| type | render | use case |
|------|--------|----------|
| `html` | sandboxed iframe (`allow-scripts allow-forms allow-popups allow-modals`) | full control, custom JS/CSS, needs `<style>` header for theme vars |
| `markdown` | host-rendered (GitHub-flavored) | docs, readmes, changelogs |
| `blocks` | visual no-HTML rows (`BlockRow` components) | dashboards, forms, stat cards |
| `react` | JSX entry + virtual modules (`source_tsx` + `bundle_js/css`) | complex interactive UIs, built via Studio React tab |

**YAML schema (canonical):**
```yaml
name: "My Page"
slug: "my-page"                    # ^[A-Za-z0-9][A-Za-z0-9._-]*$ ≤64
kind: "custom"                     # only "custom" (legacy "builtin" dropped in 046)
category: "monitoring"             # free text, used for grouping
description: "Shows live metrics"
icon_svg: |                        # plain inner SVG, 10-pass sanitized
  <svg>...</svg>
content_type: "blocks"             # html | markdown | blocks | react
content_blocks:                    # for blocks type
  - type: "stat"
    label: "CPU"
    value: "{{metrics.cpu_pct}}%"
    icon: "cpu"
  - type: "action"
    label: "Restart"
    action: "restart"
actions:                           # allow-listed, executed on edge
  - name: "restart"
    type: "shell"
    command: "systemctl restart minecraft"
    open_args: 0
    description: "Restart the server"
sub_pages:                         # nested tabs, ≤20, ≤512 KiB total
  - slug: "logs"
    label: "Logs"
    content_type: "html"
    content_html: | ...
components:                        # reusable {{component:name}} blocks, ≤50, ≤512 KiB
  - name: "header"
    type: "module"
    content: | ...
```

**Validation caps (enforced in `instance_page_guard.go`):**
- `name≤200 slug≤64 category/type≤500 content≤1MiB icon≤16KiB actions≤64KiB`
- `sub_pages≤512KiB≤20 components≤512KiB≤50`

**Marketplace:** `instance_pages/marketplace.json` (catalog of raw-GitHub URLs)
- `version: "1.0"` + entries `{id,name,description,category,author,version,tags,download_url,icon_svg,preview_image}`

**Studio UI:** `panel/frontend/src/features/instance-pages/`
- `InstancePageStudio.tsx` — 9 tabs: Settings, Content, BlocksEditor, Components,
  Templates, Actions, SubPages, Preview, React
- `PageStudioTemplatesSection.tsx` — starter filter + preview

**Render (frontend):** `shared/components/ui/CustomPageView.tsx`
- `html` → `HtmlBlockFrame` (iframe, theme parity via `--ks-*` CSS vars)
- `markdown` → `MarkdownBio` (host-rendered)
- `blocks` → `BlockRow` (React components: stat, table, chart, button, etc.)
- `react` → executes `bundle_js` with panel React runtime

**SDK (injected into every page):** `shared/lib/customPageSdk.ts` → `window.KSPageSDK`
```ts
runAction(name, args?)          // POST /execute-action → edge page-action
executeAction(def, args?)       // same, with full ActionDef
fetchPanel(path, opts?)         // authenticated panel API
shell(cmd, args?)               // edge exec shell
readFile(path)                  // edge files read
writeFile(path, content)        // edge files write
listFiles(path)                 // edge files list
docker(cmd, args?)              // edge docker driver
kvm(cmd, args?)                 // edge kvm driver
lxd(cmd, args?)                 // edge lxd driver
subscribe(event, cb)            // WS events (metrics, logs, etc.)
navigate(slug)                  // SPA nav within instance panel
toast/confirm/modal(msg)        // UI helpers
chart(data, opts)               // Charts.js wrapper
markdown(md)                    // render markdown string
storage.get/set(key)            // localStorage (browser)
kv.get/set/delete(key)          // server-side page_kv (persists across browsers)
connectWS(url, protocols?)      // raw WS helper
```

**Edge execution:** `edge/backend/internal/pageaction/handler.go`
- Allow-list: `shell|read_file|write_file|list_files|docker|kvm|lxd`
- Runs inside container via driver `Exec`
- `validActionArg` charset `a-zA-Z0-9 ._/ :@+=,- ≤4 args`

**Template link flow:**
```
InstancePageStudio → POST /api/instance-pages/{id}/link
  → merges into template.spec.pages[] (idempotent on slug)
  → DeployForm → instance.config snapshot
  → InstancePanel renders via CustomPageView
```

**Authoring guide:** `instance_pages/GUIDE.md` (exhaustive), `instance_pages/README.md` (quick ref)

---

## 3. Panel Pages — `panel_pages` table (admin-only static pages)

**What:** Custom static pages served under `/pages/:slug` (auth-only route).
Visibility controlled server-side via `enabled` flag + `roles` allow-list.
No versioning/rollback (unlike themes).

**Storage:** `070_panel_pages.sql`
```
panel_pages(id, slug UNIQUE, name, icon_svg, content_type html|markdown,
            content, enabled, roles JSON, sort_order, created_at, updated_at)
```

**API:** `handlers/panel_page_handler.go`
- `GET/POST /api/panel-pages`
- `GET /api/panel-pages/nav` (sidebar, server-side filtered)
- `GET /api/panel-pages/slug/{slug}`
- `GET/PUT/DELETE /api/panel-pages/{id}` (`settingsG` view/edit)

**Frontend:** `features/settings/pages/PanelPageView.tsx` (`/pages/:slug`)
- Auth-only gate on purpose; API 404s pages the user must not see
- Settings → Pages editor (sort, roles, html/markdown)

**Use case:** About, Docs, Changelog, Custom dashboards visible to all/some roles.

---

## 4. Theme Definitions — `themes` table + `themes_market/`

**What:** Global theming (CSS variables) + scoped assignments (page > area > default).

**Storage:** `015_themes.sql` + `067_theme_revisions.sql`
```
themes(id PK TEXT, name, description, spec JSON, builtin, created_by, created_at)
theme_assignments(scope, theme_id)  -- scope = "area:instances" | "page:my-page" | "global"
theme_revisions(theme_id, rev, name, description, spec, created_by, created_at, PK(theme_id,rev))
```

**Spec shape:** mirrors `DEFAULT_THEME` in `panel/frontend/src/theme/defaults.ts`
(~7.5 KiB: accent, background, button, card, typography, sidebar, etc.)

**Marketplace:** `themes_market/marketplace.json` + `themes_market/market/*.json`
- Catalog schema identical to instance pages market
- `GET/POST /api/themes/market` + `POST /api/themes/market/install`
- Studio `MarketTab.tsx` → `ThemePreview` → install

**Versioning:** `GET/POST /api/themes/{id}/revisions|rollback/{rev}` + `HistoryTab.tsx`

**Authority branding:** `GET /api/authority/branding` (public) — logo/background
from Authority settings win over theme assignments.

**Frontend:** `features/themes/` — `ThemeStudio.tsx` (15 tabs), `ThemeAssignMenu.tsx`,
`ThemedBackground.tsx` (`#ks-theme-layer` aurora + media), `RouteThemeSync.tsx`

---

## 5. Mod / Application / Stack Manifests (embedded templates)

**Mod manifest (`manifest` JSON in `mods` table):**
```json
{
  "name": "My Mod",
  "version": "1.0.0",
  "description": "...",
  "settings": [
    {"key":"api_key","type":"password","label":"API Key","scope":"global"}
  ],
  "permissions": [
    {"capability":"database","access_level":"read_write","granted":false}
  ],
  "instance_pages": [
    {"slug":"mod-page","label":"Mod Page","content_type":"html","content_html":"..."}
  ],
  "screen": {"enabled":true,"path":"/mods/view/my-mod/*"}  // full-screen mod page
}
```

**Application manifest (`config_schema` + `permissions` in `applications` table):**
```json
{
  "config_schema": {"type":"object","properties":{"token":{"type":"string"}}},
  "permissions": [{"capability":"network","access_level":"outbound","granted":false}]
}
```

**Stack manifest (`spec` JSON in `stacks` table):**
```json
{
  "runtime": "nodejs",
  "entrypoint": "server.js",
  "frontend_theme_mode": "panel",
  "page_style": "spa",
  "ports": [{"container":3000,"host":0,"protocol":"tcp"}]
}
```

All three use the same **capability grant flow**: admin must `PUT /grants` with
`granted=true` for each requested capability before `POST /activate` succeeds.

---

## 6. Template Spec YAML (deployment-time) — `specyaml` package

**What:** The YAML parsed from `template.spec` at deploy time. Lives in
`panel/backend/internal/specyaml/`.

**Parsed into:** `TemplateSpec` struct (40+ fields) → serialized back to JSON for
`instance.config` snapshot.

**Key sections:**
```yaml
runtime:
  kind: docker|lxd|kvm|multipass|host
  image: "nginx:alpine"
  # driver-specific advanced fields (18 for KVM, etc.)
ports:
  - host: 8080
    container: 80
    protocol: tcp
mounts:
  - source: "/host/path"
    target: "/container/path"
limits:
  memory: "512m"
  cpu: "1.0"
env:
  - key: "ENV_VAR"
    value: "value"
install:
  steps:
    - action: shell
      command: "echo hello"
    - action: download
      url: "https://example.com/file.tar.gz"
      filename: "file.tar.gz"
    - action: extract
      archive: "file.tar.gz"
      dest: "/app"
actions:
  - id: "start"
    label: "Start"
    command: "systemctl start app"
labels:
  - "web"
  - "production"
healthcheck:
  type: http
  path: "/health"
  interval: 30s
  timeout: 10s
  retries: 3
```

**Frontend serialization:** `panel/frontend/src/features/templates/utils/templateFormUtils.ts`
- `serializeSpec(formData) → spec JSON`
- `parseSpec(spec JSON) → formData`

---

## 7. Frontend Packages (custom SPA) — `frontend_packages` table (089)

**What:** Complete React SPA ZIP files that replace the embedded default frontend
at runtime. No rebuild/restart required.

**Storage:** `089_frontend_packages.sql`
```
frontend_packages(id PK, name, description, version, path, index_html,
                  size_bytes, file_count, installed_by, installed_at, updated_at)
```
- Files extracted to `<DataDir>/frontends/<id>/` (atomic staging → rename)
- Must contain `index.html`; reads `package.toml` or `package.json` for metadata
- Limits: 100 MiB total, 10k files, 50 MiB/file, zip-slip guarded

**Settings key:** `active_frontend_package` (empty = embedded default)

**API:** `handlers/frontend_package_handler.go`
- `GET/POST /api/frontend-packages` + `POST /url` (SSRF-hardened)
- `POST /{id}/activate` | `POST /deactivate` | `DELETE /{id}`

**Frontend:** `features/settings/pages/FrontendPackages.tsx`
- List with active badge, Install modal (Upload/URL), Activate/Deactivate/Remove

**Serving:** `ui.GetActiveFrontendFileSystem()` → dynamic filesystem selector in
SPA fallback handler (`writeBrandedIndex`).

---

## Quick Reference: Which Template to Use?

| Goal | System | Authoring |
|------|--------|-----------|
| Deploy a VM/container with predefined config | **Instance Template (Blueprint)** | Templates page UI or POST `/api/templates` |
| Add a custom tab to an instance panel | **Instance Page (YAML)** | `instance_pages/pages/*.yaml` or Studio UI |
| Add a static page to the admin panel | **Panel Page** | Settings → Pages editor or POST `/api/panel-pages` |
| Change colors/fonts/spacing globally or per page | **Theme** | Theme Studio or Marketplace |
| Ship a reusable add-on with pages, settings, permissions | **Mod** | Mod Studio or upload `.kspm` |
| Ship an installable bot/service for users | **Application** | Applications Studio or POST `/api/applications` |
| Ship a full-stack isolated app (dashboard, tool) | **Stack** | Stacks Studio or POST `/api/stacks` |
| Replace the entire panel frontend with a custom SPA | **Frontend Package** | Settings → Frontend Packages (upload ZIP) |

---

## Data Flow Summary

```
┌─────────────────────┐     ┌──────────────────┐     ┌─────────────────┐
│   Authoring UI      │     │   Panel Backend  │     │   Edge Runtime  │
│                     │     │                  │     │                 │
│ TemplateForm        │────▶│ TemplateSpec JSON│────▶│ driver.Deploy() │
│ InstancePageStudio  │────▶│ instance_pages   │────▶│ page-action     │
│                     │     │   (YAML → JSON)  │     │ (allow-list)    │
│ PageStudioTemplates │────▶│ pagelib embed    │     │                 │
│ ThemeStudio         │────▶│ themelib embed   │     │                 │
│ ModStudio           │────▶│ mod manifest     │     │ Goja sandbox    │
│ StackForm           │────▶│ stack spec       │     │ reverse proxy   │
│ FrontendPackages    │────▶│ ZIP → disk       │     │ (serves UI)     │
└─────────────────────┘     └──────────────────┘     └─────────────────┘
         │                           │                        │
         ▼                           ▼                        ▼
   snapshot at              instance.config            execution/
   deploy time              (baked spec)               rendering
```

---

## Validation & Limits Cheat Sheet

| System | Key Limits |
|--------|------------|
| Instance Template | spec JSON pass-through size/time capped |
| Instance Page (YAML) | content≤1MiB, icon≤16KiB, actions≤64KiB, sub_pages≤512KiB≤20, components≤512KiB≤50 |
| Panel Page | content_type html|markdown, roles JSON allow-list |
| Theme | spec JSON ≈7.5KiB, marketplace entry same schema as pages |
| Mod | .kspm ≤ package_size, zip-slip guard, Goja 5s timeout |
| Application | files JSON + config_schema + permissions |
| Stack | spec JSON opaque, proxy_port/serve_port clash → 409 |
| Frontend Package | 100MiB total, 10k files, 50MiB/file, must have index.html |
| Page KV (sdk.kv) | ≤100 keys per (instance,page_slug), key≤128, value≤64KiB |

---

## Migration IDs by Template System

| System | Migration IDs |
|--------|---------------|
| Instance Templates | 006, 059 (icon/color) |
| Instance Pages | 032, 033, 041 (actions), 046 (drop builtin), 047 (sub_pages), 048 (page_type), 049 (components), 056 (source), 057 (configure), 060 (icon/color), 075 (react), 078 (page_kv) |
| Panel Pages | 070 |
| Themes | 015, 067 (revisions) |
| Mods | 017, 020, 027 (source), 036 (package), 081 (settings), 083 (scopes) |
| Applications | 029, 045 (files/runs), 061 (icon/color) |
| Stacks | 071, 072 (proxy), 076 (remote), 077 (serve_port) |
| Frontend Packages | 089 |

---

## Authoring Checklist (for new Instance Pages)

1. Create `instance_pages/pages/<slug>.yaml` with valid schema
2. Run `bash rebuild.sh` → syncs to `panel/backend/internal/pagelib/library/`
3. Test in Studio: `/instance-pages/studio` → Import local → Preview
4. Link to template: TemplateForm → Pages section → Add page
5. Deploy instance → verify tab appears in InstancePanel
6. Test actions: Studio Test button → executes on edge via page-action
7. Add to marketplace (optional): edit `instance_pages/marketplace.json` with raw-GitHub URL

---

## Related Docs

- `instance_pages/GUIDE.md` — exhaustive YAML authoring manual
- `instance_pages/README.md` — quick format reference
- `docs/vm.md` — deployment flow (template → instance → edge)
- `docs/application.md` — Applications system deep-dive
- `plan/stack.md` — Stacks design doc
- `docs/BUILD_SECURITY.md` — build/release security measures