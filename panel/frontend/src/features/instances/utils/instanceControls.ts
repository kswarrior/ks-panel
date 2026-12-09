// InstanceControls — per-template allow-list for the built-in Instance
// controls (floating menu) + More → Overview page.
//
// Stored on the template spec as `instance_controls` and snapshotted into
// instance.Config on deploy, so instances carry their own copy (existing
// instances keep their snapshot when the template later changes).
//
// Allow-all defaults: a missing/unparseable block (old templates) enables
// everything, so behaviour is backward compatible.
import { parseSpecDocument } from '@/features/templates/utils/templateSpecYaml';
import { BUILTIN_PAGE_SLUGS, isPageAllowed, normalizePageSlug } from '@/shared/utils/instancePages';

export type OverviewDefaultTab = 'details' | 'monitoring' | 'manage' | 'activity';

// Built-in control pages that can be renamed / re-pathed / re-iconed from
// the template Controls tab. Keys are the canonical page slugs; the stored
// per-page config lives in `instance_controls.shortcuts.<key>` (the legacy
// key name is kept so existing specs and the backend automation gates keep
// reading the same block).
export type ControlPageKey =
  | 'details'
  | 'monitoring'
  | 'manage'
  | 'activity'
  | 'terminal'
  | 'files'
  | 'ports'
  | 'automation'
  | 'users'
  | 'databases';

export const CONTROL_PAGE_KEYS: ControlPageKey[] = [
  'details',
  'monitoring',
  'manage',
  'activity',
  'terminal',
  'files',
  'ports',
  'automation',
  'users',
  'databases',
];

// ControlPageConfig — per-page presentation (URL slug, display name, icon)
// plus the automation run limits the backend reads from
// `shortcuts.automation`. Missing keys fall back to the defaults below.
export interface ControlPageConfig {
  // URL path segment the page opens at (e.g. "files").
  slug: string;
  // Display name in the floating menu / page switcher.
  label: string;
  // Custom SVG markup (inner paths or a full <svg>); empty = built-in icon.
  icon_svg: string;
  // Icon tint (CSS color); empty = built-in tone.
  icon_color: string;
  // Files-only options: directory the page opens in and whether navigation
  // is locked to that subtree (root_lock). Other pages ignore these.
  root: string;
  root_lock: boolean;
  // Files-only action policy. `read_only` is the master switch: when set,
  // every mutating action is rejected server-side even if its allow_* flag
  // is still true. blocked_ext / blocked_names reject matching uploads,
  // new files, and rename/copy destinations; blocked_scope limits those
  // blocks to one directory subtree ('' = all locations).
  read_only: boolean;
  allow_upload: boolean;
  allow_url_upload: boolean;
  allow_download: boolean;
  allow_mkdir: boolean;
  allow_write: boolean;
  allow_rename: boolean;
  allow_copy: boolean;
  allow_delete: boolean;
  allow_chmod: boolean;
  allow_archive: boolean;
  allow_extract: boolean;
  allow_search: boolean;
  blocked_ext: string;
  blocked_names: string;
  blocked_scope: string;
  // Automation-only options (ignored by other pages).
  allow_edit: boolean;
  allow_shell: boolean;
  allow_power: boolean;
  allow_actions: boolean;
  allow_backup: boolean;
  max_timeout_sec: number;
  max_concurrent_runs: number;
  max_active_jobs: number;
}

export type ControlPageConfigs = Record<ControlPageKey, ControlPageConfig>;

function pageConfig(slug: string, label: string): ControlPageConfig {
  return {
    slug,
    label,
    icon_svg: '',
    icon_color: '',
    root: '',
    root_lock: false,
    read_only: false,
    allow_upload: true,
    allow_url_upload: true,
    allow_download: true,
    allow_mkdir: true,
    allow_write: true,
    allow_rename: true,
    allow_copy: true,
    allow_delete: true,
    allow_chmod: true,
    allow_archive: true,
    allow_extract: true,
    allow_search: true,
    blocked_ext: '',
    blocked_names: '',
    blocked_scope: '',
    allow_edit: true,
    allow_shell: true,
    allow_power: true,
    allow_actions: true,
    allow_backup: true,
    max_timeout_sec: 1800,
    max_concurrent_runs: 0,
    max_active_jobs: 0,
  };
}

export const DEFAULT_CONTROL_PAGES: ControlPageConfigs = {
  details: pageConfig('details', 'Details'),
  monitoring: pageConfig('monitoring', 'Monitoring'),
  manage: pageConfig('manage', 'Manage'),
  activity: pageConfig('activity', 'Activity'),
  terminal: pageConfig('terminal', 'Terminal'),
  files: pageConfig('files', 'Files'),
  ports: pageConfig('ports', 'Ports'),
  automation: pageConfig('automation', 'Automation'),
  users: pageConfig('users', 'Users'),
  databases: pageConfig('databases', 'Databases'),
};

// defaultControlPages returns a detached copy so editors never mutate the
// shared defaults.
export function defaultControlPages(): ControlPageConfigs {
  return CONTROL_PAGE_KEYS.reduce((out, key) => {
    out[key] = { ...DEFAULT_CONTROL_PAGES[key] };
    return out;
  }, {} as ControlPageConfigs);
}

export interface InstanceControls {
  // Floating menu — info row.
  show_info_row: boolean;
  show_cpu: boolean;
  show_ram: boolean;
  show_disk: boolean;
  // Floating menu — power + template actions.
  allow_start: boolean;
  allow_stop: boolean;
  allow_restart: boolean;
  allow_kill: boolean;
  allow_template_actions: boolean;
  // More → Overview tabs.
  show_details_tab: boolean;
  show_monitoring_tab: boolean;
  show_manage_tab: boolean;
  show_activity_tab: boolean;
  // Built-in control pages.
  show_terminal_page: boolean;
  show_files_page: boolean;
  show_ports_page: boolean;
  show_automation_page: boolean;
  show_users_page: boolean;
  show_databases_page: boolean;
  default_tab: OverviewDefaultTab;
  // Floating menu "More" link target (page slug, e.g. "overview"). Rendered
  // inside the controls block so it snapshots per instance like the rest.
  more_page: string;
  // More → Overview → Manage buttons.
  allow_rename: boolean;
  allow_edit_advanced: boolean;
  allow_reinstall: boolean;
  allow_destroy: boolean;
  // More → Overview → Details tile links.
  allow_external_id_copy: boolean;
  allow_node_link: boolean;
  allow_template_link: boolean;
  // Per-control-page config (slug / label / icon + automation limits).
  shortcuts: ControlPageConfigs;
}

export const DEFAULT_INSTANCE_CONTROLS: InstanceControls = {
  show_info_row: true,
  show_cpu: true,
  show_ram: true,
  show_disk: true,
  allow_start: true,
  allow_stop: true,
  allow_restart: true,
  allow_kill: true,
  allow_template_actions: true,
  show_details_tab: true,
  show_monitoring_tab: true,
  show_manage_tab: true,
  show_activity_tab: true,
  show_terminal_page: true,
  show_files_page: true,
  show_ports_page: true,
  show_automation_page: true,
  show_users_page: true,
  show_databases_page: true,
  default_tab: 'details',
  more_page: 'overview',
  allow_rename: true,
  allow_edit_advanced: true,
  allow_reinstall: true,
  allow_destroy: true,
  allow_external_id_copy: true,
  allow_node_link: true,
  allow_template_link: true,
  shortcuts: defaultControlPages(),
};

const VALID_DEFAULT_TABS: OverviewDefaultTab[] = ['details', 'monitoring', 'manage', 'activity'];

function boolOr(v: unknown, fallback: boolean): boolean {
  return typeof v === 'boolean' ? v : fallback;
}

function numberOr(v: unknown, fallback: number, cap: number, min = 0): number {
  if (v === undefined || v === null || v === '') return fallback;
  const n = typeof v === 'number' ? Math.floor(v) : parseInt(String(v), 10);
  if (!Number.isFinite(n) || n < min) return fallback;
  return Math.max(min, Math.min(cap, n));
}

export function normalizeControlPageSlug(v: unknown): string {
  if (typeof v !== 'string') return '';
  const s = v.trim().replace(/^\/+|\/+$/g, '').trim();
  return s;
}

// normalizeControlRootPath canonicalises a configured Files root to an
// absolute, dot-segment-free POSIX path ("mc/./world/.." → "/mc"). Empty
// input (or plain whitespace) means "unset" and returns ''.
export function normalizeControlRootPath(v: unknown): string {
  if (typeof v !== 'string') return '';
  const raw = v.trim();
  if (!raw) return '';
  const abs = raw.startsWith('/') ? raw : `/${raw}`;
  const parts: string[] = [];
  for (const part of abs.split('/')) {
    if (!part || part === '.') continue;
    if (part === '..') {
      parts.pop();
      continue;
    }
    parts.push(part);
  }
  return `/${parts.join('/')}`;
}

// pathWithinControlRoot reports whether `p` is the root itself or a path
// below it. Empty/relative paths fail closed when a root is set (the edge
// defaults an empty path to "/").
export function pathWithinControlRoot(p: unknown, root: unknown): boolean {
  const r = normalizeControlRootPath(root);
  if (!r || r === '/') return true;
  const path = normalizeControlRootPath(p);
  if (!path) return false;
  return path === r || path.startsWith(`${r}/`);
}

// normalizeControlList turns a comma/space separated string (or an array
// from hand-authored YAML) into the canonical comma-separated form stored in
// the config. `stripDot` is used for extensions: " .PHP, exe " → "php, exe".
export function normalizeControlList(v: unknown, stripDot = false): string {
  const raw: string[] = Array.isArray(v)
    ? v.filter((x) => typeof x === 'string') as string[]
    : typeof v === 'string'
      ? v.split(/[,;\n\r]+/)
      : [];
  const seen = new Set<string>();
  const out: string[] = [];
  for (const part of raw) {
    let s = part.trim();
    if (stripDot) s = s.replace(/^\.+/, '');
    if (!s) continue;
    const key = s.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    out.push(s);
  }
  return out.join(', ');
}

// parseControlList splits the stored comma-separated form into normalized
// values. Extensions are lower-cased and have any leading dot removed;
// names keep their original casing (comparisons are case-insensitive).
export function parseControlList(v: unknown, stripDot = false): string[] {
  const canonical = normalizeControlList(v, stripDot);
  if (!canonical) return [];
  return canonical.split(', ').map((s) => (stripDot ? s.toLowerCase() : s));
}

export interface FilesPagePolicy {
  readOnly: boolean;
  allowUpload: boolean;
  allowUrlUpload: boolean;
  allowDownload: boolean;
  allowMkdir: boolean;
  allowWrite: boolean;
  allowRename: boolean;
  allowCopy: boolean;
  allowDelete: boolean;
  allowChmod: boolean;
  allowArchive: boolean;
  allowExtract: boolean;
  allowSearch: boolean;
  blockedExtensions: string[];
  blockedNames: string[];
  blockedScope: string;
}

export const DEFAULT_FILES_PAGE_POLICY: FilesPagePolicy = {
  readOnly: false,
  allowUpload: true,
  allowUrlUpload: true,
  allowDownload: true,
  allowMkdir: true,
  allowWrite: true,
  allowRename: true,
  allowCopy: true,
  allowDelete: true,
  allowChmod: true,
  allowArchive: true,
  allowExtract: true,
  allowSearch: true,
  blockedExtensions: [],
  blockedNames: [],
  blockedScope: '',
};

function fileNameOf(path: string): string {
  const clean = normalizeControlRootPath(path);
  return clean.split('/').filter(Boolean).pop() || '';
}

function fileExtOf(name: string): string {
  const i = name.lastIndexOf('.');
  return i > 0 ? name.slice(i + 1).toLowerCase() : '';
}

// controlPageFilesPolicy resolves the Files-page action policy with the
// allow-all defaults applied. Read-only mode forces every mutating action
// off before the backend independently enforces the same rules.
export function controlPageFilesPolicy(
  controls: InstanceControls,
  key: ControlPageKey,
): FilesPagePolicy {
  const c: Partial<ControlPageConfig> = controls.shortcuts?.[key] ?? {};
  const readOnly = !!c.read_only;
  const allow = (v: unknown) => !readOnly && v !== false;
  return {
    readOnly,
    allowUpload: allow(c.allow_upload),
    allowUrlUpload: allow(c.allow_url_upload),
    allowDownload: c.allow_download !== false,
    allowMkdir: allow(c.allow_mkdir),
    allowWrite: allow(c.allow_write),
    allowRename: allow(c.allow_rename),
    allowCopy: allow(c.allow_copy),
    allowDelete: allow(c.allow_delete),
    allowChmod: allow(c.allow_chmod),
    allowArchive: allow(c.allow_archive),
    allowExtract: allow(c.allow_extract),
    allowSearch: c.allow_search !== false,
    blockedExtensions: parseControlList(c.blocked_ext, true).map((s) => s.toLowerCase()),
    blockedNames: parseControlList(c.blocked_names).map((s) => s.toLowerCase()),
    blockedScope: normalizeControlRootPath(c.blocked_scope),
  };
}

// filesPolicyBlockReason returns a human-readable reason when `path` matches
// the configured blocked extensions/names inside the blocked scope, or null
// when the target is allowed. It mirrors the backend check.
export function filesPolicyBlockReason(policy: FilesPagePolicy, path: string): string | null {
  if (policy.blockedScope && policy.blockedScope !== '/' && !pathWithinControlRoot(path, policy.blockedScope)) {
    return null;
  }
  const name = fileNameOf(path);
  if (!name) return null;
  if (policy.blockedNames.includes(name.toLowerCase())) {
    return `File name "${name}" is blocked by this instance's Files policy`;
  }
  const ext = fileExtOf(name);
  if (ext && policy.blockedExtensions.includes(ext)) {
    return `File type ".${ext}" is blocked by this instance's Files policy`;
  }
  return null;
}

// resolveControlPage normalises one shortcuts.<key> entry; absent/garbled
// entries fall back field-by-field so old snapshots keep working.
function resolveControlPage(raw: unknown, fallback: ControlPageConfig): ControlPageConfig {
  const r: Record<string, any> =
    raw && typeof raw === 'object' && !Array.isArray(raw) ? (raw as Record<string, any>) : {};
  const slug = normalizeControlPageSlug(r.slug) || fallback.slug;
  const label = typeof r.label === 'string' && r.label.trim() !== '' ? r.label.trim() : fallback.label;
  return {
    slug,
    label,
    icon_svg: typeof r.icon_svg === 'string' ? r.icon_svg : fallback.icon_svg,
    icon_color: typeof r.icon_color === 'string' ? r.icon_color.trim() : fallback.icon_color,
    root: typeof r.root === 'string' ? normalizeControlRootPath(r.root) : fallback.root,
    root_lock: boolOr(r.root_lock, fallback.root_lock),
    read_only: boolOr(r.read_only, fallback.read_only),
    allow_upload: boolOr(r.allow_upload, fallback.allow_upload),
    allow_url_upload: boolOr(r.allow_url_upload, fallback.allow_url_upload),
    allow_download: boolOr(r.allow_download, fallback.allow_download),
    allow_mkdir: boolOr(r.allow_mkdir, fallback.allow_mkdir),
    allow_write: boolOr(r.allow_write, fallback.allow_write),
    allow_rename: boolOr(r.allow_rename, fallback.allow_rename),
    allow_copy: boolOr(r.allow_copy, fallback.allow_copy),
    allow_delete: boolOr(r.allow_delete, fallback.allow_delete),
    allow_chmod: boolOr(r.allow_chmod, fallback.allow_chmod),
    allow_archive: boolOr(r.allow_archive, fallback.allow_archive),
    allow_extract: boolOr(r.allow_extract, fallback.allow_extract),
    allow_search: boolOr(r.allow_search, fallback.allow_search),
    blocked_ext: r.blocked_ext !== undefined ? normalizeControlList(r.blocked_ext, true) : fallback.blocked_ext,
    blocked_names: r.blocked_names !== undefined ? normalizeControlList(r.blocked_names) : fallback.blocked_names,
    blocked_scope: typeof r.blocked_scope === 'string' ? normalizeControlRootPath(r.blocked_scope) : fallback.blocked_scope,
    allow_edit: boolOr(r.allow_edit, fallback.allow_edit),
    allow_shell: boolOr(r.allow_shell, fallback.allow_shell),
    allow_power: boolOr(r.allow_power, fallback.allow_power),
    allow_actions: boolOr(r.allow_actions, fallback.allow_actions),
    allow_backup: boolOr(r.allow_backup, fallback.allow_backup),
    max_timeout_sec: numberOr(r.max_timeout_sec, fallback.max_timeout_sec, 1800, 1),
    max_concurrent_runs: numberOr(r.max_concurrent_runs, fallback.max_concurrent_runs, 64),
    max_active_jobs: numberOr(r.max_active_jobs, fallback.max_active_jobs, 1000),
  };
}

function resolveControlPages(raw: unknown): ControlPageConfigs {
  const r: Record<string, any> =
    raw && typeof raw === 'object' && !Array.isArray(raw) ? (raw as Record<string, any>) : {};
  return CONTROL_PAGE_KEYS.reduce((out, key) => {
    out[key] = resolveControlPage(r[key], DEFAULT_CONTROL_PAGES[key]);
    return out;
  }, {} as ControlPageConfigs);
}

// resolveInstanceControls normalises a template spec or instance config
// (raw YAML/JSON string or parsed object) into a complete InstanceControls.
// Anything absent → allow-all default.
export function resolveInstanceControls(
  raw?: string | Record<string, any> | null,
): InstanceControls {
  let root: Record<string, any> | null = null;
  if (typeof raw === 'string') {
    const s = raw.trim();
    if (s) {
      // Specs are canonical YAML (legacy JSON is valid YAML too). A pure
      // JSON.parse here returns allow-all for every YAML template/instance,
      // silently dropping author allow-lists on the deploy form and gates.
      try {
        const p = parseSpecDocument(s);
        if (p && typeof p === 'object' && !Array.isArray(p)) root = p;
      } catch {
        root = null;
      }
    }
  } else if (raw && typeof raw === 'object' && !Array.isArray(raw)) {
    root = raw;
  }
  const c: Record<string, any> =
    root?.instance_controls && typeof root.instance_controls === 'object' && !Array.isArray(root.instance_controls)
      ? root.instance_controls
      : {};
  const d = DEFAULT_INSTANCE_CONTROLS;
  const def = typeof c.default_tab === 'string' && (VALID_DEFAULT_TABS as string[]).includes(c.default_tab)
    ? (c.default_tab as OverviewDefaultTab)
    : d.default_tab;
  const morePage = typeof c.more_page === 'string' && c.more_page.trim() !== ''
    ? c.more_page.trim().replace(/^\/+|\/+$/g, '')
    : d.more_page;
  return {
    show_info_row: boolOr(c.show_info_row, d.show_info_row),
    show_cpu: boolOr(c.show_cpu, d.show_cpu),
    show_ram: boolOr(c.show_ram, d.show_ram),
    show_disk: boolOr(c.show_disk, d.show_disk),
    allow_start: boolOr(c.allow_start, d.allow_start),
    allow_stop: boolOr(c.allow_stop, d.allow_stop),
    allow_restart: boolOr(c.allow_restart, d.allow_restart),
    allow_kill: boolOr(c.allow_kill, d.allow_kill),
    allow_template_actions: boolOr(c.allow_template_actions, d.allow_template_actions),
    show_details_tab: boolOr(c.show_details_tab, d.show_details_tab),
    show_monitoring_tab: boolOr(c.show_monitoring_tab, d.show_monitoring_tab),
    show_manage_tab: boolOr(c.show_manage_tab, d.show_manage_tab),
    show_activity_tab: boolOr(c.show_activity_tab, d.show_activity_tab),
    show_terminal_page: boolOr(c.show_terminal_page, d.show_terminal_page),
    show_files_page: boolOr(c.show_files_page, d.show_files_page),
    show_ports_page: boolOr(c.show_ports_page, d.show_ports_page),
    show_automation_page: boolOr(c.show_automation_page, d.show_automation_page),
    show_users_page: boolOr(c.show_users_page, d.show_users_page),
    show_databases_page: boolOr(c.show_databases_page, d.show_databases_page),
    default_tab: def,
    more_page: morePage || d.more_page,
    allow_rename: boolOr(c.allow_rename, d.allow_rename),
    allow_edit_advanced: boolOr(c.allow_edit_advanced, d.allow_edit_advanced),
    allow_reinstall: boolOr(c.allow_reinstall, d.allow_reinstall),
    allow_destroy: boolOr(c.allow_destroy, d.allow_destroy),
    allow_external_id_copy: boolOr(c.allow_external_id_copy, d.allow_external_id_copy),
    allow_node_link: boolOr(c.allow_node_link, d.allow_node_link),
    allow_template_link: boolOr(c.allow_template_link, d.allow_template_link),
    shortcuts: resolveControlPages(c.shortcuts),
  };
}

// controlPageSlug/Label/Icon expose the resolved per-page config with the
// canonical fallback applied.
export function controlPageSlug(controls: InstanceControls, key: ControlPageKey): string {
  return normalizeControlPageSlug(controls.shortcuts?.[key]?.slug) || DEFAULT_CONTROL_PAGES[key].slug;
}

export function controlPageLabel(controls: InstanceControls, key: ControlPageKey): string {
  const label = controls.shortcuts?.[key]?.label;
  return typeof label === 'string' && label.trim() !== '' ? label.trim() : DEFAULT_CONTROL_PAGES[key].label;
}

export function controlPageIconSvg(controls: InstanceControls, key: ControlPageKey): string {
  return controls.shortcuts?.[key]?.icon_svg || '';
}

export function controlPageIconColor(controls: InstanceControls, key: ControlPageKey): string {
  return controls.shortcuts?.[key]?.icon_color || '';
}

// controlPageRoot/RootLock expose the Files-page root options. A root of '/'
// (or an empty root) means the whole instance filesystem; root_lock is then
// a no-op, matching the backend's lock semantics.
export function controlPageRoot(controls: InstanceControls, key: ControlPageKey): string {
  return normalizeControlRootPath(controls.shortcuts?.[key]?.root);
}

export function controlPageRootLock(controls: InstanceControls, key: ControlPageKey): boolean {
  return !!controls.shortcuts?.[key]?.root_lock;
}

// controlPageKeyForSlug resolves a URL slug (canonical key OR a configured
// page slug) to its control page key. Unknown slugs return null.
export function controlPageKeyForSlug(
  controls: InstanceControls,
  rawSlug: unknown,
): ControlPageKey | null {
  const slug = normalizeControlPageSlug(rawSlug);
  if (slug === '') return null;
  for (const key of CONTROL_PAGE_KEYS) {
    if (slug === key) return key;
    if (controlPageSlug(controls, key) === slug) return key;
  }
  return null;
}

// controlPageSlugs lists every configured control-page slug (canonical keys
// included) — used for validation and for de-duplicating custom nav entries.
export function controlPageSlugs(controls: InstanceControls): string[] {
  const out = new Set<string>(CONTROL_PAGE_KEYS);
  for (const key of CONTROL_PAGE_KEYS) out.add(controlPageSlug(controls, key));
  return [...out];
}

// resolveControlPageTarget validates a configured landing slug (template
// `home_page`, controls `more_page`) against the instance spec. A configured
// control-page alias is mapped to its page (keeping the alias in the URL);
// built-ins and allow-listed custom pages resolve as before. Returns null
// when the target would be a dead page.
export function resolveControlPageTarget(
  raw: unknown,
  spec: Record<string, any> | null | undefined,
  controls: InstanceControls,
): string | null {
  const slug = normalizePageSlug(raw);
  if (!slug || slug === '.') return null;
  const [root, ...rest] = slug.split('/');
  const key = controlPageKeyForSlug(controls, root);
  const canonical = key ? [key, ...rest].join('/') : slug;
  if (BUILTIN_PAGE_SLUGS.includes(canonical)) {
    return key ? [controlPageSlug(controls, key), ...rest].join('/') : canonical;
  }
  if (isPageAllowed(canonical, spec)) return canonical;
  return null;
}

const CONTROL_PAGE_FIELDS: (keyof ControlPageConfig)[] = [
  'slug',
  'label',
  'icon_svg',
  'icon_color',
  'root',
  'root_lock',
  'read_only',
  'allow_upload',
  'allow_url_upload',
  'allow_download',
  'allow_mkdir',
  'allow_write',
  'allow_rename',
  'allow_copy',
  'allow_delete',
  'allow_chmod',
  'allow_archive',
  'allow_extract',
  'allow_search',
  'blocked_ext',
  'blocked_names',
  'blocked_scope',
  'allow_edit',
  'allow_shell',
  'allow_power',
  'allow_actions',
  'allow_backup',
  'max_timeout_sec',
  'max_concurrent_runs',
  'max_active_jobs',
];

export function isControlPageCustom(
  controls: InstanceControls,
  key: ControlPageKey,
): boolean {
  const cur = controls.shortcuts?.[key];
  const def = DEFAULT_CONTROL_PAGES[key];
  if (!cur) return false;
  return CONTROL_PAGE_FIELDS.some((f) => cur[f] !== def[f]);
}

// isControlsCustom reports whether the block carries any non-default value
// (used to decide if serializeSpec should persist it).
export function isControlsCustom(c: InstanceControls): boolean {
  const d = DEFAULT_INSTANCE_CONTROLS;
  if ((Object.keys(d) as (keyof InstanceControls)[])
    .filter((k) => k !== 'shortcuts')
    .some((k) => c[k] !== d[k])) {
    return true;
  }
  return CONTROL_PAGE_KEYS.some((key) => isControlPageCustom(c, key));
}
