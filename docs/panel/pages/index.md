# Panel pages — index

One consolidated `.md` per feature domain under `docs/panel/pages/`. Each domain file lists all pages in that feature, their routes, gates, purpose, features, and API surface. Source lives in `panel/frontend/src/features/<domain>/pages/`.

## By domain

| Domain | File | Routes |
|--------|------|--------|
| Auth | `auth/Auth.md` | `/auth/login`, `/auth/register`, `/auth/verify-email` |
| Account | `account/Account.md` | `/account` |
| Users | `users/Users.md` | `/users`, `/users/new`, `/users/:id/edit`, `/user/:id`, `/users/stats`, `/users/schedules` |
| Roles | `roles/Roles.md` | `/roles`, `/roles/new`, `/roles/:id/edit`, `/role/:id`, `/roles/stats`, `/roles/schedules` |
| API Keys | `api-keys/ApiKeys.md` | `/api-keys`, `/api-keys/new`, `/api-keys/:id/edit`, `/api-key/:id`, `/api-keys/stats`, `/api-keys/schedules` |
| Nodes | `nodes/Nodes.md` | `/nodes`, `/nodes/new`, `/nodes/:id/edit`, `/node/:id`, `/nodes/stats`, `/nodes/schedules` |
| Instances | `instances/Instance.md` | `/instances`, `/instances/new`, `/instances/new/advanced`, `/instance/:id/edit`, `/instances/stats`, `/instances/schedules`, `/instances/:id/*` (all sub-pages) |
| Templates | `templates/Templates.md` | `/templates`, `/templates/new`, `/templates/:id/edit`, `/template/:id`, `/templates/stats`, `/templates/schedules` |
| Applications | `applications/Applications.md` | `/applications`, `/applications/studio`, `/applications/new`, `/applications/:id/edit`, `/application/:id`, `/applications/:id/configure`, `/applications/stats`, `/applications/schedules` |
| Mods | `mods/Mods.md` | `/mods`, `/mods/studio`, `/mods/view/:slug/*`, `/mod/:id`, `/mods/stats`, `/mods/schedules` |
| Stacks | `stacks/Stacks.md` | `/stacks`, `/stacks/new`, `/stack/:id`, `/stack/:id/files`, `/stacks/:slug/*`, `/stacks/stats`, `/stacks/schedules` |
| Instance Pages | `instance-pages/InstancePages.md` | `/instance-pages`, `/instance-pages/studio`, `/instance-pages/:id/studio`, `/instance-pages/:id`, `/instance-pages/stats`, `/instance-pages/schedules` |
| Themes | `themes/Themes.md` | `/themes`, `/themes/studio`, `/theme/:id`, `/themes/stats`, `/themes/schedules` |
| System | `system/System.md` | `/system` |
| Security | `security/Security.md` | `/security` |
| Activity | `activity/Activity.md` | `/activity` |
| Notifications | `notifications/Notifications.md` | `/notifications`, `/notifications/stats`, `/notifications/schedules`, `/notifications/broadcast`, `/notification/:id` |
| Tickets | `tickets/Tickets.md` | `/tickets`, `/tickets/new`, `/tickets/:id/edit`, `/tickets/:id`, `/tickets/:id/chat`, `/tickets/stats`, `/tickets/schedules` |
| Settings | `settings/Settings.md` | `/settings`, `/settings/frontend-packages`, `/pages/:slug` |
| Database | `database/Database.md` | `/database`, `/database/hosts` |

## Convention

- Route — URL path from `panel/frontend/src/app/router.tsx`.
- Gate — `<RequirePermission>` on the route + backend handler gate.
- Features — small, user-visible capabilities on that page.
- API — backend handlers called from the page's `api/` module.

## Page count

`docs/panel/pages/` holds one markdown file per feature domain (~18 files), each consolidating all pages in that domain. Custom instance sub-pages authored as YAML (`instance_pages/pages/*.yaml`) are covered in `docs/panel/pages/instance-pages/` and `docs/features.md`, not here.
