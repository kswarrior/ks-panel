# Panel pages — index

One `.md` per panel page, grouped by feature domain under `docs/panel/pages/`.
Each page doc lists the route, permission gate, purpose, small features, and
backend/API surface. Source lives in `panel/frontend/src/features/<domain>/pages/`.

## By domain

| Domain | Folder | Pages |
|--------|--------|-------|
| Auth | `auth/` | Login, Register, VerifyEmail |
| Account | `account/` | Account |
| Users | `users/` | Users, UserForm, UserDetail, UserStats, UserSchedules |
| Roles | `roles/` | Roles, RoleForm, RoleDetail, RoleStats, RoleSchedules |
| API keys | `api-keys/` | ApiKeys, ApiKeyForm, ApiKeyDetail, ApiKeyStats, ApiKeySchedules |
| Nodes | `nodes/` | Nodes, NodeForm, NodeDetail, NodeStats, NodeSchedules |
| Instances | `instances/` | Instances, InstanceForm, AdvanceOptionPage, InstanceEditAdvanced, InstanceStats, InstanceSchedules, InstanceDetail (shell), InstanceOverview, InstanceTerminal, InstanceFiles, InstancePorts, InstanceAutomation, InstanceAutomationEditor, InstanceUsers, InstanceDatabases, InstanceAdvancedOptionsFullScreen |
| Templates | `templates/` | Templates, TemplateForm, TemplateDetail, TemplateStats, TemplateSchedules |
| Applications | `applications/` | Applications, ApplicationStudio, ApplicationEdit, ApplicationConfigure, ApplicationDetail, ApplicationStats, ApplicationSchedules |
| Mods | `mods/` | Mods, ModStudio, ModScreen, ModDetail, ModStats, ModSchedules |
| Stacks | `stacks/` | Stacks, StackForm, StackDetail, StackFiles, StackView, StackStats, StackSchedules |
| Instance Pages | `instance-pages/` | InstancePages, InstancePageDetail, InstancePageStudio, InstancePageStats, InstancePageSchedules |
| Themes | `themes/` | Themes, ThemeStudio, ThemeDetail, ThemeStats, ThemeSchedules |
| System | `system/` | System |
| Security | `security/` | Security |
| Activity | `activity/` | Activity |
| Notifications | `notifications/` | Notifications, NotificationDetail, NotificationStats, NotificationBroadcast, NotificationSchedules |
| Tickets | `tickets/` | Tickets, TicketDetail, TicketForm, TicketStats, TicketSchedules, TicketChatPage |
| Settings | `settings/` | Settings, PanelPageView, FrontendPackages |
| Database | `database/` | Database, DatabaseHosts |

## Convention

- Route — URL path from `panel/frontend/src/app/router.tsx`.
- Gate — `<RequirePermission>` on the route + backend handler gate.
- Features — small, user-visible capabilities on that page.
- API — backend handlers called from the page's `api/` module.

## Page count

`docs/panel/pages/` holds one markdown file per `.tsx` page component. Custom
instance sub-pages authored as YAML (`instance_pages/pages/*.yaml`) are covered
in `docs/panel/pages/instance-pages/` and `docs/features.md`, not here.
