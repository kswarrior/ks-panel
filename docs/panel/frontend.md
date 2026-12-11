# Panel frontend

React + TypeScript + Vite SPA served by the panel. Entry:
`src/main.tsx` → `src/app/App.tsx` → `src/app/router.tsx`.

## Router (`src/app/router.tsx`)

- Public auth routes: `/auth/login`, `/auth/register`, `/auth/verify-email`
  (static chunks for the anonymous first paint).
- Protected routes wrapped in `<Layout />` with per-page
  `<RequireAuth>` + `<RequirePermission>` gates.
- Lazy page chunks via `React.lazy` so a client fetches only the chunk it
  opens. Layout mounts one `<Suspense>` around `<Outlet/>`.
- `/instances/:id/*` renders `InstanceDynamicPage`: every instance sub-page is
  a custom page resolved from the instance's deploy-time `spec.pages` (index
  route uses slug `.`). No static built-in component routes except the native
  terminal (`InstanceTerminal.tsx`, xterm.js, full ANSI).
- Catch-all: anonymous → login; authenticated → `/instances`.

Route permission gates (sample):
- `/system`, `/security`, `/database`, `/database/hosts`, `/activity` →
  `ACCESS_ADMIN_PANEL`.
- `/users`, `/roles`, `/api-keys`, `/nodes`, `/templates`, `/mods`,
  `/stacks`, `/applications`, `/instance-pages`, `/tickets` → `MANAGE_<AREA>`.
- `/settings` → `VIEW_SETTINGS`; `/themes` → `MANAGE_THEMES`; `/account` →
  `VIEW_ACCOUNT`.

## Features (`src/features/`)

One folder per domain: `pages/` (route screens) + `components/` (widgets) +
`api/` (fetch client) + `types/` (+ optional `hooks/`).

| Feature | Purpose |
|---------|---------|
| `auth/` | login, register, verify-email |
| `account/` | own profile |
| `users/` + `roles/` | admin user/role CRUD |
| `nodes/` | edge node list/detail/form/stats |
| `instances/` | instance list/detail/router/stats + native tabs (overview, terminal, files, ports, automation, users, databases, sftp) |
| `instance-pages/` | Studio (create/edit pages), templates tab, blocks/actions/components/sub-pages editors, preview |
| `templates/` | template list/form/stats + TemplateForm sections (runtime, env, actions, healthcheck, labels, pages) |
| `applications/` | app catalog + configure/edit + run modal + studio tab |
| `mods/` | mod list + studio + presets |
| `stacks/` | external stack dashboards |
| `security/` | security page + Authentication (lockout/MFA) + Sessions tabs |
| `system/` | system page + PanelTab (update/reinstall) + HostPanel (telemetry) + charts |
| `themes/` | theme list + ThemeStudio tabs |
| `activity/` | activity feed + cards |
| `api-keys/` | key list/form/detail |
| `authority/` | SMTP/OAuth/OTP settings |
| `database/` | panel DB inspector + database-host manager (`/database/hosts`) |
| `settings/` | panel settings |
| `notifications/` + `tickets/` + `ai-chat/` | supporting surfaces |

## Shared (`src/shared/`)

Cross-feature reuse. Check here before creating anything new.

| Subdir | Purpose |
|--------|---------|
| `components/ui/` | Reusable UI kit (Card, Modal, Field, Loading, MetricsChart, CustomPageView, RequireAuth, RequirePermission, RichMenu, …) |
| `components/layout/` | Main Layout, Sidebar, Header, InstanceNavContext, ThemeSync, Background |
| `components/forms/` + `components/brand/` | Shared form rows + branding |
| `api/` | Base API client + admin client (feature `api/` files wrap this) |
| `lib/` | `customPageSdk.ts` (KSPageSDK injected into every instance page) + React-page transpiler |
| `hooks/` | Shared React hooks (e.g. instance loader) |
| `stores/` | Global stores (auth, prefs, settings) |
| `types/` + `utils/` | Shared TS types + instance-page resolution (`isPageAllowed`, `getPageContent`, nav builder) |

## KSPageSDK (`src/shared/lib/customPageSdk.ts`)

`window.KSPageSDK` injected into every instance page iframe:
`runAction`, `fetchPanel`, `shell/readFile/writeFile/listFiles`, `navigate`,
`toast/confirm/modal`, `chart`, `markdown`, `storage`, `kv`, `connectWS`.

## Theme

`src/theme/` — theme defaults + Studio controls. Active theme is baked into
YAML-page iframes as CSS vars. Styling: Tailwind + `--ks-*` CSS variables.
