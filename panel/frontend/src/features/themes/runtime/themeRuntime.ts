// Theme runtime — pure functions shared by the store, the Theme Studio and
// the tests. Everything here is side-effect free; the store is the only
// module that touches the DOM/localStorage.
//
// Responsibilities:
//   * normalise a theme onto the current shape (forward migrations)
//   * resolve parent/child inheritance with cycle + depth protection
//   * compute the sparse override blob stored for child themes
//   * resolve light/dark scheme overrides
//   * validate theme specs, custom CSS, settings and compatibility
//   * apply user setting values to CSS vars / data attributes
//   * declarative component variants (registry-backed CSS)
//   * WCAG contrast auditing for the Accessibility tab

import type {
  Theme,
  ThemeComponentOverrides,
  ThemeComponentSlot,
  ThemeKey,
  ThemeSchemeName,
  ThemeSchemes,
  ThemeSettingDef,
  ThemeSettingValue,
} from '@/features/themes/types/theme';
import { DEFAULT_THEME } from '@/theme/defaults';
import { parseColor } from '@/theme/colorUtils';

export const THEME_SECTION_KEYS: ThemeKey[] = [
  'background', 'card', 'sidebar', 'button', 'header', 'typography', 'accent',
  'shape', 'loading', 'tabs', 'dropdowns', 'pill', 'menu', 'forms',
  'components', 'utilities', 'cards', 'count', 'scroll', 'customCSS',
];

export const MAX_INHERITANCE_DEPTH = 8;
export const MAX_CUSTOM_CSS_BYTES = 200_000;
export const MAX_SETTINGS = 40;

export interface ThemeIssue {
  level: 'error' | 'warning';
  path: string;
  message: string;
}

export interface ResolvedTheme {
  theme: Theme;
  /** Root ancestor first, requested theme last. Ids only. */
  chain: string[];
  warnings: ThemeIssue[];
}

export interface ThemePools {
  local: Theme[];
  global: Theme[];
}

// ------------------------------------------------------------------
// Primitive helpers
// ------------------------------------------------------------------
export function isPlainObject(v: unknown): v is Record<string, any> {
  return !!v && typeof v === 'object' && !Array.isArray(v);
}

export function deepEqual(a: unknown, b: unknown): boolean {
  if (a === b) return true;
  if (Array.isArray(a) && Array.isArray(b)) {
    if (a.length !== b.length) return false;
    return a.every((v, i) => deepEqual(v, b[i]));
  }
  if (isPlainObject(a) && isPlainObject(b)) {
    const ak = Object.keys(a);
    if (ak.length !== Object.keys(b).length) return false;
    return ak.every((k) => Object.prototype.hasOwnProperty.call(b, k) && deepEqual(a[k], b[k]));
  }
  return false;
}

/** Deep merge plain objects; arrays and primitives replace. */
export function deepMerge<T>(base: T, override: unknown): T {
  if (override === undefined) return base;
  if (!isPlainObject(base) || !isPlainObject(override)) return override as T;
  const out: Record<string, any> = { ...base };
  for (const [k, v] of Object.entries(override)) {
    out[k] = deepMerge((base as any)[k], v);
  }
  return out as T;
}

/** Return only the paths in `next` that differ from `base`. */
export function sparseDiff(base: unknown, next: unknown): any {
  if (deepEqual(base, next)) return undefined;
  if (!isPlainObject(base) || !isPlainObject(next)) return next;
  const out: Record<string, any> = {};
  for (const [k, v] of Object.entries(next)) {
    const d = sparseDiff((base as any)[k], v);
    if (d !== undefined) out[k] = d;
  }
  return Object.keys(out).length ? out : undefined;
}

// ------------------------------------------------------------------
// Normalisation / forward migration
// ------------------------------------------------------------------
function sectionBackfill<T extends object>(raw: unknown, base: T): T {
  if (!raw || typeof raw !== 'object') return { ...base };
  return { ...base, ...(raw as Partial<T>) };
}

function migrateCustomCSS(raw: unknown): Theme['customCSS'] {
  const base = { ...DEFAULT_THEME.customCSS, scopes: {} as Record<string, string> };
  if (!isPlainObject(raw)) return base;
  if (typeof raw.global === 'string') base.global = raw.global;
  if (isPlainObject(raw.scopes)) {
    for (const [scope, css] of Object.entries(raw.scopes)) {
      if (scope && typeof css === 'string') base.scopes[scope] = css;
    }
  }
  return base;
}

function migrateScroll(raw: unknown): Theme['scroll'] {
  const D = DEFAULT_THEME.scroll;
  const r = isPlainObject(raw) ? raw : {};
  const surface = (key: 'sidebar' | 'page' | 'tabs') => ({
    ...D[key],
    ...(isPlainObject(r[key]) ? (r[key] as object) : {}),
  });
  return { sidebar: surface('sidebar'), page: surface('page'), tabs: surface('tabs') };
}

/**
 * normaliseTheme backfills every token section and cleans nested maps. It is
 * idempotent and MUST stay the only forward-migration entry point.
 *
 * `sparse` is used for child themes: their sections may legitimately be
 * missing (they inherit them), so we only normalise the metadata + the
 * fields that are present. Callers that need a fully-shaped theme should
 * resolve inheritance first.
 */
export function normaliseTheme(raw: any, opts?: { sparse?: boolean }): Theme {
  const base: any = {
    ...(DEFAULT_THEME as any),
    ...(isPlainObject(raw) ? raw : {}),
    id: raw?.id ?? 'default',
    name: raw?.name ?? DEFAULT_THEME.name,
    description: raw?.description ?? '',
    builtin: !!raw?.builtin,
    created_at: raw?.created_at ?? '',
    updated_at: raw?.updated_at ?? '',
  };
  if (opts?.sparse) {
    // Child themes: keep ONLY the sections/fields the author actually stored;
    // the resolver merges these over the resolved parent. Crucial: do not
    // spread DEFAULT_THEME here. A missing section must stay missing so the
    // parent's value survives inheritance; filling it from DEFAULT would make
    // every sparse child override its whole parent with the built-in theme.
    const out: any = {
      ...(isPlainObject(raw) ? raw : {}),
      id: raw?.id ?? 'default',
      name: raw?.name ?? DEFAULT_THEME.name,
      description: raw?.description ?? '',
      builtin: !!raw?.builtin,
      created_at: raw?.created_at ?? '',
      updated_at: raw?.updated_at ?? '',
    };
    if (isPlainObject(raw?.customCSS)) {
      // Preserve partial customCSS too: a child that only scopes CSS must
      // still inherit the parent's global CSS.
      const css: any = {};
      if (typeof raw.customCSS.global === 'string') css.global = raw.customCSS.global;
      if (isPlainObject(raw.customCSS.scopes)) {
        const scopes: Record<string, string> = {};
        for (const [scope, value] of Object.entries(raw.customCSS.scopes)) {
          if (scope && typeof value === 'string') scopes[scope] = value;
        }
        css.scopes = scopes;
      }
      out.customCSS = css;
    } else {
      delete out.customCSS;
    }
    if (isPlainObject(raw?.scroll)) out.scroll = raw.scroll;
    else delete out.scroll;
    return out as Theme;
  }
  const card = sectionBackfill(raw?.card, DEFAULT_THEME.card);
  if (raw?.card?.gap != null && raw.card.gap_h == null && raw.card.gap_v == null) {
    card.gap_h = raw.card.gap;
    card.gap_v = raw.card.gap;
  }
  return {
    ...base,
    card,
    button: sectionBackfill(raw?.button, DEFAULT_THEME.button),
    header: sectionBackfill(raw?.header, DEFAULT_THEME.header),
    typography: sectionBackfill(raw?.typography, DEFAULT_THEME.typography),
    accent: sectionBackfill(raw?.accent, DEFAULT_THEME.accent),
    shape: sectionBackfill(raw?.shape, DEFAULT_THEME.shape),
    sidebar: sectionBackfill(raw?.sidebar, DEFAULT_THEME.sidebar),
    background: sectionBackfill(raw?.background, DEFAULT_THEME.background),
    loading: sectionBackfill(raw?.loading, DEFAULT_THEME.loading),
    tabs: sectionBackfill(raw?.tabs, DEFAULT_THEME.tabs),
    dropdowns: sectionBackfill(raw?.dropdowns, DEFAULT_THEME.dropdowns),
    pill: sectionBackfill(raw?.pill, DEFAULT_THEME.pill),
    menu: sectionBackfill(raw?.menu, DEFAULT_THEME.menu),
    forms: sectionBackfill(raw?.forms, DEFAULT_THEME.forms),
    components: sectionBackfill(raw?.components, DEFAULT_THEME.components),
    utilities: sectionBackfill(raw?.utilities, DEFAULT_THEME.utilities),
    cards: sectionBackfill(raw?.cards, DEFAULT_THEME.cards),
    count: sectionBackfill(raw?.count, (DEFAULT_THEME as any).count ?? DEFAULT_THEME.cards),
    scroll: migrateScroll(raw?.scroll),
    customCSS: migrateCustomCSS(raw?.customCSS),
  } as Theme;
}

// ------------------------------------------------------------------
// Inheritance
// ------------------------------------------------------------------
function findThemePools(id: string, pools: ThemePools): Theme | undefined {
  return pools.local.find((t) => t.id === id) || pools.global.find((t) => t.id === id);
}

function mergeSchemes(parent: ThemeSchemes | undefined, child: ThemeSchemes | undefined): ThemeSchemes | undefined {
  if (!parent && !child) return undefined;
  const out: ThemeSchemes = {};
  for (const mode of ['light', 'dark'] as const) {
    if (parent?.[mode] || child?.[mode]) {
      out[mode] = deepMerge(parent?.[mode] || {}, child?.[mode] || {});
    }
  }
  return out;
}

function mergeSettingsSchemas(
  parent: ThemeSettingDef[] | undefined,
  child: ThemeSettingDef[] | undefined,
): ThemeSettingDef[] | undefined {
  if (!child) return parent;
  if (!parent) return child;
  const byKey = new Map(parent.map((s) => [s.key, s]));
  for (const s of child) byKey.set(s.key, s);
  return Array.from(byKey.values());
}

/**
 * resolveThemeInheritance walks parent_id from root to leaf. A missing
 * parent, a cycle or excessive depth degrades to the child as a standalone
 * theme + a warning — never throws, so a corrupt theme can't brick the UI.
 */
export function resolveThemeInheritance(raw: Theme, pools: ThemePools): ResolvedTheme {
  const warnings: ThemeIssue[] = [];
  const chain: string[] = [];
  const seen = new Set<string>();

  const resolveOne = (theme: Theme, depth: number): Theme => {
    // Check depth before the root short-circuit: an over-long chain must be
    // rejected even when the 9th ancestor is a root (backend counts parent
    // links, max MAX_INHERITANCE_DEPTH).
    if (seen.has(theme.id) || depth > MAX_INHERITANCE_DEPTH) {
      warnings.push({
        level: 'error',
        path: 'parent_id',
        message: seen.has(theme.id)
          ? `Inheritance cycle detected at theme "${theme.id}"`
          : `Inheritance depth exceeds ${MAX_INHERITANCE_DEPTH} at theme "${theme.id}"`,
      });
      chain.push(theme.id);
      return normaliseTheme(theme, { sparse: false });
    }
    if (!theme.parent_id) {
      chain.push(theme.id);
      return normaliseTheme(theme);
    }
    seen.add(theme.id);
    const parentRaw = findThemePools(theme.parent_id, pools);
    if (!parentRaw) {
      warnings.push({
        level: 'warning',
        path: 'parent_id',
        message: `Parent theme "${theme.parent_id}" not found; using built-in defaults for missing tokens`,
      });
      chain.push(theme.id);
      return normaliseTheme(theme);
    }
    const parent = resolveOne(parentRaw, depth + 1);
    chain.push(theme.id);

    const merged: Theme = {
      ...parent,
      ...theme,
      id: theme.id,
      name: theme.name,
      description: theme.description ?? '',
      builtin: !!theme.builtin,
      created_at: theme.created_at || parent.created_at,
      updated_at: theme.updated_at || parent.updated_at,
      icon: theme.icon ?? parent.icon,
      color: theme.color ?? parent.color,
      parent_id: theme.parent_id,
      schemes: mergeSchemes(parent.schemes, theme.schemes),
      settings_schema: mergeSettingsSchemas(parent.settings_schema, theme.settings_schema),
      settings_defaults: {
        ...(parent.settings_defaults || {}),
        ...(theme.settings_defaults || {}),
      },
      component_overrides: {
        ...(parent.component_overrides || {}),
        ...(theme.component_overrides || {}),
      },
      compatibility: { ...(parent.compatibility || {}), ...(theme.compatibility || {}) },
    };
    for (const key of THEME_SECTION_KEYS) {
      const childSection = (theme as any)[key];
      if (isPlainObject(childSection)) {
        (merged as any)[key] = deepMerge((parent as any)[key], childSection);
      }
    }
    return merged;
  };

  const theme = resolveOne(raw, 0);
  return { theme, chain, warnings };
}

/**
 * buildSparseTheme is what saveTheme persists for a child theme: metadata +
 * only the fields that differ from the resolved parent. A detached theme is
 * stored in full.
 */
export function buildSparseTheme(theme: Theme, pools: ThemePools): Theme {
  if (!theme.parent_id) return normaliseTheme(theme);
  const parentRaw = findThemePools(theme.parent_id, pools);
  if (!parentRaw) return normaliseTheme(theme);
  const parent = resolveThemeInheritance(parentRaw, pools).theme;
  const out: any = {
    id: theme.id,
    name: theme.name,
    description: theme.description || '',
    builtin: !!theme.builtin,
    created_at: theme.created_at,
    updated_at: theme.updated_at,
    parent_id: theme.parent_id,
  };
  for (const key of ['icon', 'color', 'default_scheme', 'author', 'version'] as const) {
    if ((theme as any)[key] !== undefined) out[key] = (theme as any)[key];
  }
  for (const key of THEME_SECTION_KEYS) {
    const diff = sparseDiff((parent as any)[key], (theme as any)[key]);
    if (diff !== undefined) out[key] = diff;
  }
  for (const key of ['schemes', 'settings_schema', 'settings_defaults', 'component_overrides', 'compatibility'] as const) {
    const diff = sparseDiff((parent as any)[key], (theme as any)[key]);
    if (diff !== undefined) out[key] = diff;
  }
  return out as Theme;
}

/** Fields that a child inherits and can reset back to the parent value. */
export interface InheritedFieldRow {
  path: string;
  section: ThemeKey | 'identity';
  field: string;
  parentValue: unknown;
  currentValue: unknown;
  overridden: boolean;
}

export function inheritedFieldRows(
  child: Theme,
  parent: Theme | undefined,
): InheritedFieldRow[] {
  if (!parent) return [];
  const rows: InheritedFieldRow[] = [];
  const walk = (path: string, section: ThemeKey | 'identity', a: unknown, b: unknown) => {
    if (isPlainObject(a) && isPlainObject(b)) {
      const keys = new Set([...Object.keys(a), ...Object.keys(b)]);
      for (const k of keys) walk(path ? `${path}.${k}` : k, section, a[k], b[k]);
      return;
    }
    if (!deepEqual(a, b)) {
      rows.push({
        path,
        section,
        field: path.split('.').pop() || path,
        parentValue: a,
        currentValue: b,
        overridden: true,
      });
    }
  };
  for (const key of THEME_SECTION_KEYS) {
    walk(key, key, (parent as any)[key], (child as any)[key]);
  }
  return rows;
}

// ------------------------------------------------------------------
// Schemes
// ------------------------------------------------------------------
export const SCHEME_STORAGE_KEY = 'kspanel.theme.scheme';
export type SchemePreference = 'light' | 'dark' | 'system';

export function loadSchemePreference(): SchemePreference {
  if (typeof window === 'undefined') return 'system';
  try {
    const v = window.localStorage.getItem(SCHEME_STORAGE_KEY);
    return v === 'light' || v === 'dark' ? v : 'system';
  } catch {
    return 'system';
  }
}

export function persistSchemePreference(v: SchemePreference): void {
  if (typeof window === 'undefined') return;
  try {
    if (v === 'system') window.localStorage.removeItem(SCHEME_STORAGE_KEY);
    else window.localStorage.setItem(SCHEME_STORAGE_KEY, v);
  } catch {
    // Storage disabled — preference stays session-only.
  }
}

export function systemScheme(): ThemeSchemeName {
  if (typeof window === 'undefined' || !window.matchMedia) return 'dark';
  return window.matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark';
}

export function availableSchemes(theme: Theme): ThemeSchemeName[] {
  const out: ThemeSchemeName[] = [];
  for (const mode of ['light', 'dark'] as const) {
    const o = theme.schemes?.[mode];
    if (o && Object.keys(o).length > 0) out.push(mode);
  }
  return out;
}

export interface SchemeResolution {
  theme: Theme;
  /** Scheme whose tokens are painted. */
  applied: ThemeSchemeName;
  /** What the user/OS asked for. */
  requested: ThemeSchemeName;
  /** True when the requested mode had no overrides on this theme. */
  fellBack: boolean;
}

/**
 * resolveSchemeTheme applies the active scheme's token overrides. Themes
 * without schemes render their base tokens (unchanged legacy behaviour) but
 * still report light/dark so `color-scheme` is correct.
 */
export function resolveSchemeTheme(theme: Theme, pref: SchemePreference): SchemeResolution {
  const requested = pref === 'system' ? systemScheme() : pref;
  const available = availableSchemes(theme).length > 0;
  if (!available) {
    return { theme, applied: requested, requested, fellBack: false };
  }
  const chosen: ThemeSchemeName | null =
    theme.schemes?.[requested] ? requested
    : theme.default_scheme === 'light' || theme.default_scheme === 'dark'
      ? theme.default_scheme
      : null;
  if (!chosen || !theme.schemes?.[chosen]) {
    return { theme, applied: theme.default_scheme === 'light' || theme.default_scheme === 'dark' ? theme.default_scheme : requested, requested, fellBack: true };
  }
  const overrides = theme.schemes[chosen] || {};
  const out: Theme = { ...theme };
  for (const key of THEME_SECTION_KEYS) {
    if (isPlainObject((overrides as any)[key])) {
      (out as any)[key] = deepMerge((theme as any)[key], (overrides as any)[key]);
    }
  }
  return { theme: out, applied: chosen, requested, fellBack: chosen !== requested };
}

/** A neutral starting point for the light scheme (only backgrounds + text). */
export function suggestLightScheme(theme: Theme): ThemeSchemes['light'] {
  return {
    background: {
      type: 'color',
      color: '#f5f7fb',
      image_url: '',
      video_url: '',
      gradient: '',
      attachment: 'fixed',
      opacity: 1,
      blur: 0,
      position: 'center',
      size: 'cover',
      repeat: 'no-repeat',
    },
    card: {
      ...theme.card,
      background: 'rgba(255,255,255,0.82)',
      text_color: '#0f172a',
      border_color: 'rgba(15,23,42,0.12)',
      shadow: '0 12px 30px rgba(15,23,42,0.10)',
      glass_style: 'frosted',
    },
    sidebar: {
      ...theme.sidebar,
      background: 'rgba(255,255,255,0.86)',
      text_color: '#334155',
      active_background: 'rgba(15,23,42,0.08)',
      active_text_color: '#0f172a',
      hover_background: 'rgba(15,23,42,0.04)',
      border_color: 'rgba(15,23,42,0.10)',
    },
    header: {
      ...theme.header,
      background: 'rgba(255,255,255,0.86)',
      border_color: 'rgba(15,23,42,0.10)',
    },
    typography: {
      ...theme.typography,
      body_color: '#334155',
      heading_color: '#0f172a',
      link_color: '#0369a1',
    },
    dropdowns: {
      ...theme.dropdowns,
      background: 'rgba(255,255,255,0.96)',
      border_color: 'rgba(15,23,42,0.12)',
      item_text_color: '#0f172a',
      item_hover_background: 'rgba(15,23,42,0.05)',
    },
  };
}

// ------------------------------------------------------------------
// Settings
// ------------------------------------------------------------------
export function themeSettingDefaults(theme: Theme): Record<string, ThemeSettingValue> {
  const out: Record<string, ThemeSettingValue> = {};
  for (const def of theme.settings_schema || []) out[def.key] = def.default;
  return { ...out, ...(theme.settings_defaults || {}) };
}

function coerceSetting(def: ThemeSettingDef, raw: unknown): ThemeSettingValue | undefined {
  if (def.type === 'boolean') {
    if (typeof raw === 'boolean') return raw;
    if (raw === 'true') return true;
    if (raw === 'false') return false;
    return undefined;
  }
  if (def.type === 'number' || def.type === 'range') {
    const n = typeof raw === 'number' ? raw : Number(raw);
    if (!Number.isFinite(n)) return undefined;
    let v = n;
    if (def.min != null) v = Math.max(def.min, v);
    if (def.max != null) v = Math.min(def.max, v);
    return v;
  }
  if (typeof raw !== 'string') return undefined;
  if (def.type === 'select') {
    const opts = def.options || [];
    return opts.some((o) => o.value === raw) ? raw : undefined;
  }
  if (raw.length > 512) return undefined;
  return raw;
}

export function sanitizeThemeSettings(
  theme: Theme,
  raw: unknown,
): { values: Record<string, ThemeSettingValue>; errors: ThemeIssue[] } {
  const schema = theme.settings_schema || [];
  const byKey = new Map(schema.map((d) => [d.key, d]));
  const defaults = themeSettingDefaults(theme);
  const values: Record<string, ThemeSettingValue> = { ...defaults };
  const errors: ThemeIssue[] = [];
  if (!isPlainObject(raw)) return { values, errors };
  for (const [key, value] of Object.entries(raw)) {
    const def = byKey.get(key);
    if (!def) {
      errors.push({ level: 'warning', path: `settings.${key}`, message: `Unknown setting "${key}" ignored` });
      continue;
    }
    const coerced = coerceSetting(def, value);
    if (coerced === undefined) {
      errors.push({ level: 'warning', path: `settings.${key}`, message: `Invalid value for "${def.label || key}"` });
      continue;
    }
    values[key] = coerced;
  }
  return { values, errors };
}

export interface SettingDOMEffect {
  vars: Record<string, string>;
  attrs: Record<string, string>;
}

export function settingDOMEffect(
  theme: Theme,
  values: Record<string, ThemeSettingValue> | undefined,
): SettingDOMEffect {
  const schema = theme.settings_schema || [];
  const merged = { ...themeSettingDefaults(theme), ...(values || {}) };
  const vars: Record<string, string> = {};
  const attrs: Record<string, string> = {};
  for (const def of schema) {
    const value = merged[def.key];
    if (value === undefined) continue;
    if (def.css_var && /^--[a-z0-9-]+$/i.test(def.css_var)) {
      vars[def.css_var] = cssTokenValue(value);
    }
    if (def.data_attr && /^[a-z0-9-]+$/i.test(def.data_attr)) {
      attrs[`data-ks-setting-${def.data_attr}`] = String(value).replace(/["'<>&]/g, '');
    }
  }
  return { vars, attrs };
}

// ------------------------------------------------------------------
// Component variants
// ------------------------------------------------------------------
export const COMPONENT_VARIANTS: Record<ThemeComponentSlot, readonly string[]> = {
  button: ['default', 'pill', 'sharp'],
  card: ['default', 'flat', 'solid'],
  header: ['default', 'minimal', 'bordered'],
  sidebar: ['default', 'compact', 'rail'],
  background: ['theme', 'solid', 'aurora'],
};

export function normalizeComponentOverrides(raw: unknown): ThemeComponentOverrides {
  const out: ThemeComponentOverrides = {};
  if (!isPlainObject(raw)) return out;
  for (const [slot, value] of Object.entries(raw)) {
    const allowed = COMPONENT_VARIANTS[slot as ThemeComponentSlot];
    if (allowed && typeof value === 'string' && allowed.includes(value) && value !== 'default') {
      (out as any)[slot] = value;
    }
  }
  return out;
}

export function componentVariantCSS(raw: unknown): string {
  const o = normalizeComponentOverrides(raw);
  const rules: string[] = [];
  if (o.button === 'pill') {
    rules.push(`html[data-ks-comp-button="pill"] .ks-btn-primary,
html[data-ks-comp-button="pill"] .ks-btn-form,
html[data-ks-comp-button="pill"] .ks-btn-ghost { border-radius: 9999px !important; }`);
  }
  if (o.button === 'sharp') {
    rules.push(`html[data-ks-comp-button="sharp"] .ks-btn-primary,
html[data-ks-comp-button="sharp"] .ks-btn-form,
html[data-ks-comp-button="sharp"] .ks-btn-ghost,
html[data-ks-comp-button="sharp"] .ks-icon-btn { border-radius: 0 !important; }`);
  }
  if (o.card === 'flat') {
    rules.push(`html[data-ks-comp-card="flat"] .ks-card,
html[data-ks-comp-card="flat"] .glass-card { backdrop-filter: none !important; -webkit-backdrop-filter: none !important; box-shadow: none !important; }`);
  }
  if (o.card === 'solid') {
    rules.push(`html[data-ks-comp-card="solid"] .ks-card,
html[data-ks-comp-card="solid"] .glass-card { backdrop-filter: none !important; -webkit-backdrop-filter: none !important; background-color: var(--ks-card-bg) !important; }`);
  }
  if (o.header === 'minimal') {
    rules.push(`html[data-ks-comp-header="minimal"] .ks-header-bg { background: transparent !important; backdrop-filter: none !important; -webkit-backdrop-filter: none !important; border-color: transparent !important; }`);
  }
  if (o.header === 'bordered') {
    rules.push(`html[data-ks-comp-header="bordered"] .ks-header-bg { border-bottom: 1px solid var(--ks-header-border) !important; }`);
  }
  if (o.sidebar === 'compact') {
    rules.push(`html[data-ks-comp-sidebar="compact"] .ks-sidebar-nav { padding-left: .5rem; padding-right: .5rem; }`);
  }
  if (o.sidebar === 'rail') {
    rules.push(`html[data-ks-comp-sidebar="rail"] .ks-sidebar-bg { width: 84px !important; }`);
  }
  if (o.background === 'solid') {
    rules.push(`html[data-ks-comp-background="solid"] #ks-theme-layer { display: none !important; }`);
  }
  if (o.background === 'aurora') {
    rules.push(`html[data-ks-comp-background="aurora"] #ks-theme-layer { opacity: .55 !important; }`);
  }
  return rules.join('\n');
}

export function componentVariantAttrs(raw: unknown): Record<string, string> {
  const o = normalizeComponentOverrides(raw);
  const attrs: Record<string, string> = {};
  for (const slot of Object.keys(COMPONENT_VARIANTS) as ThemeComponentSlot[]) {
    if (o[slot]) attrs[`data-ks-comp-${slot}`] = o[slot] as string;
  }
  return attrs;
}

// ------------------------------------------------------------------
// CSS safety
// ------------------------------------------------------------------
const UNSAFE_CSS_PATTERNS: Array<{ re: RegExp; message: string }> = [
  { re: /@import\b/i, message: 'CSS @import is not allowed (load assets through theme URLs)' },
  { re: /expression\s*\(/i, message: 'CSS expression() is not allowed' },
  { re: /javascript\s*:/i, message: 'javascript: URLs are not allowed' },
  { re: /vbscript\s*:/i, message: 'vbscript: URLs are not allowed' },
  { re: /behavior\s*:/i, message: 'CSS behavior: is not allowed' },
  { re: /-moz-binding/i, message: 'CSS -moz-binding is not allowed' },
  { re: /<\/style/i, message: '</style> breakout is not allowed' },
  { re: /@charset\b/i, message: '@charset is not allowed in theme CSS' },
];

export function validateCustomCSS(css: unknown): ThemeIssue[] {
  if (typeof css !== 'string' || !css) return [];
  const out: ThemeIssue[] = [];
  if (new TextEncoder().encode(css).length > MAX_CUSTOM_CSS_BYTES) {
    out.push({ level: 'error', path: 'customCSS', message: `Custom CSS exceeds ${MAX_CUSTOM_CSS_BYTES} bytes` });
  }
  for (const { re, message } of UNSAFE_CSS_PATTERNS) {
    if (re.test(css)) out.push({ level: 'error', path: 'customCSS', message });
  }
  if (/url\(\s*['"]?http:/i.test(css)) {
    out.push({ level: 'warning', path: 'customCSS', message: 'Custom CSS loads an insecure http:// asset' });
  }
  return out;
}

/** Strip unsafe constructs while preserving the rest of the stylesheet. */
export function sanitizeCustomCSS(css: string): string {
  let out = css;
  out = out.replace(/@import[^;]*;?/gi, '');
  out = out.replace(/@charset[^;]*;?/gi, '');
  out = out.replace(/<\/style/gi, '');
  out = out.replace(/expression\s*\(/gi, '');
  out = out.replace(/(javascript|vbscript)\s*:/gi, '');
  out = out.replace(/behavior\s*:/gi, '');
  out = out.replace(/-moz-binding/gi, '');
  return out;
}

export function isSafeThemeURL(v: unknown): boolean {
  if (typeof v !== 'string') return false;
  const s = v.trim();
  if (!s) return true;
  // Reject protocol-relative //host URLs; only root-relative paths pass.
  if (s.startsWith('/') && !s.startsWith('//')) return true;
  if (s.startsWith('blob:')) return true;
  if (/^data:(image|video)\//i.test(s)) return s.length <= 11 << 20;
  if (!/^https?:\/\//i.test(s)) return false;
  if (s.length > 4096) return false;
  try {
    const u = new URL(s);
    return (u.protocol === 'http:' || u.protocol === 'https:') && !!u.host;
  } catch {
    return false;
  }
}

// ------------------------------------------------------------------
// Validation
// ------------------------------------------------------------------
const THEME_ID_RE = /^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$/;
const SETTING_KEY_RE = /^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$/;
const CSS_VAR_RE = /^--[a-zA-Z0-9-]{1,64}$/;
const DATA_ATTR_RE = /^[a-zA-Z0-9][a-zA-Z0-9-]{0,63}$/;

export interface ValidateThemeOptions {
  /** Current panel version (for compatibility checks). */
  panelVersion?: string;
  /** Require the theme to carry an id (true unless drafting a new one). */
  requireId?: boolean;
}

export function validateTheme(theme: Theme, opts: ValidateThemeOptions = {}): ThemeIssue[] {
  const issues: ThemeIssue[] = [];
  if (!theme || typeof theme !== 'object') {
    return [{ level: 'error', path: '', message: 'Theme must be an object' }];
  }
  if (opts.requireId !== false && (!theme.id || !THEME_ID_RE.test(theme.id))) {
    issues.push({ level: 'error', path: 'id', message: 'Theme id must be 1–128 chars: letters, digits, dot, dash or underscore' });
  }
  if (!theme.name || !theme.name.trim()) {
    issues.push({ level: 'error', path: 'name', message: 'Theme name is required' });
  }
  if (theme.name && theme.name.length > 120) {
    issues.push({ level: 'error', path: 'name', message: 'Theme name must be 120 characters or fewer' });
  }
  if (theme.description && theme.description.length > 2000) {
    issues.push({ level: 'error', path: 'description', message: 'Description must be 2000 characters or fewer' });
  }
  if (theme.parent_id && theme.parent_id === theme.id) {
    issues.push({ level: 'error', path: 'parent_id', message: 'A theme cannot inherit from itself' });
  }

  const walkTokenValues = (value: unknown, path: string) => {
    if (value === undefined || value === null || typeof value === 'boolean') return;
    if (typeof value === 'number') {
      if (!Number.isFinite(value)) issues.push({ level: 'error', path, message: 'Number must be finite' });
      else if (Math.abs(value) > 1_000_000) issues.push({ level: 'error', path, message: 'Number is out of range' });
      return;
    }
    if (typeof value === 'string') {
      if (value.length > 20_000) issues.push({ level: 'error', path, message: 'String is too long' });
      const field = path.split('.').pop() || '';
      if ((field === 'url' || field.endsWith('_url') || ['image_url', 'video_url', 'bg_image', 'bg_video', 'poster', 'preview_image'].includes(field))
        && value && !isSafeThemeURL(value)) {
        issues.push({ level: 'error', path, message: 'URL must be http(s), data:image/video, blob: or root-relative' });
      }
      return;
    }
    if (Array.isArray(value)) {
      value.forEach((item, i) => walkTokenValues(item, `${path}[${i}]`));
      return;
    }
    if (isPlainObject(value)) {
      for (const [k, v] of Object.entries(value)) walkTokenValues(v, `${path}.${k}`);
      return;
    }
    issues.push({ level: 'error', path, message: 'Unsupported token value type' });
  };
  for (const key of THEME_SECTION_KEYS) {
    if (key === 'customCSS') continue; // validated separately up to MAX_CUSTOM_CSS_BYTES
    const section = (theme as any)[key];
    if (!isPlainObject(section)) {
      issues.push({ level: 'error', path: key, message: `Section "${key}" must be an object` });
      continue;
    }
    walkTokenValues(section, key);
  }

  const bg = theme.background;
  if (bg) {
    if (bg.type === 'image' && bg.image_url && !isSafeThemeURL(bg.image_url)) {
      issues.push({ level: 'error', path: 'background.image_url', message: 'Background image URL must be http(s), data:image, blob: or root-relative' });
    }
    if (bg.type === 'video' && bg.video_url && !isSafeThemeURL(bg.video_url)) {
      issues.push({ level: 'error', path: 'background.video_url', message: 'Background video URL must be http(s), data:video, blob: or root-relative' });
    }
  }
  if (theme.card?.bg_type === 'image' && theme.card.bg_image && !isSafeThemeURL(theme.card.bg_image)) {
    issues.push({ level: 'error', path: 'card.bg_image', message: 'Card background image URL is not allowed' });
  }
  if (theme.card?.bg_type === 'video' && theme.card.bg_video && !isSafeThemeURL(theme.card.bg_video)) {
    issues.push({ level: 'error', path: 'card.bg_video', message: 'Card background video URL is not allowed' });
  }

  for (const issue of validateCustomCSS(theme.customCSS?.global)) {
    issues.push({ ...issue, path: 'customCSS.global' });
  }
  for (const [scope, css] of Object.entries(theme.customCSS?.scopes || {})) {
    if (!/^(area|page):[A-Za-z0-9._-]{1,120}$/.test(scope)) {
      issues.push({ level: 'error', path: `customCSS.scopes.${scope}`, message: 'Invalid custom CSS scope' });
    }
    for (const issue of validateCustomCSS(css)) issues.push({ ...issue, path: `customCSS.scopes.${scope}` });
  }

  if (theme.schemes) {
    if (!isPlainObject(theme.schemes)) {
      issues.push({ level: 'error', path: 'schemes', message: 'schemes must be an object' });
    } else {
      for (const [mode, overrides] of Object.entries(theme.schemes)) {
        if (mode !== 'light' && mode !== 'dark') {
          issues.push({ level: 'error', path: `schemes.${mode}`, message: `Unknown scheme "${mode}" (only light/dark)` });
          continue;
        }
        if (!isPlainObject(overrides)) {
          issues.push({ level: 'error', path: `schemes.${mode}`, message: 'Scheme overrides must be an object' });
          continue;
        }
        for (const [section, value] of Object.entries(overrides)) {
          if (section === 'customCSS' || !(THEME_SECTION_KEYS as string[]).includes(section)) {
            issues.push({ level: 'error', path: `schemes.${mode}.${section}`, message: `Unknown section "${section}" in scheme` });
          } else if (!isPlainObject(value)) {
            issues.push({ level: 'error', path: `schemes.${mode}.${section}`, message: 'Scheme section overrides must be an object' });
          } else {
            walkTokenValues(value, `schemes.${mode}.${section}`);
          }
        }
      }
    }
  }
  if (theme.default_scheme && !['light', 'dark', 'system'].includes(theme.default_scheme)) {
    issues.push({ level: 'error', path: 'default_scheme', message: 'default_scheme must be light, dark or system' });
  }

  const schema = theme.settings_schema;
  if (schema !== undefined) {
    if (!Array.isArray(schema)) {
      issues.push({ level: 'error', path: 'settings_schema', message: 'settings_schema must be an array' });
    } else {
      if (schema.length > MAX_SETTINGS) {
        issues.push({ level: 'error', path: 'settings_schema', message: `At most ${MAX_SETTINGS} settings are allowed` });
      }
      const seen = new Set<string>();
      schema.forEach((def, i) => {
        const path = `settings_schema[${i}]`;
        if (!isPlainObject(def) || !def.key || !SETTING_KEY_RE.test(def.key)) {
          issues.push({ level: 'error', path, message: 'Setting key must be 1–64 chars: letters, digits, dot, dash or underscore' });
          return;
        }
        if (seen.has(def.key)) issues.push({ level: 'error', path, message: `Duplicate setting key "${def.key}"` });
        seen.add(def.key);
        if (def.label != null && (typeof def.label !== 'string' || def.label.length > 120)) {
          issues.push({ level: 'error', path, message: 'Setting label must be a string up to 120 chars' });
        }
        if (def.description != null && (typeof def.description !== 'string' || def.description.length > 1000)) {
          issues.push({ level: 'error', path, message: 'Setting description must be a string up to 1000 chars' });
        }
        if (!['text', 'color', 'number', 'boolean', 'select', 'range'].includes(def.type)) {
          issues.push({ level: 'error', path, message: `Unknown setting type "${def.type}"` });
        } else if (def.type === 'boolean') {
          if (typeof def.default !== 'boolean') issues.push({ level: 'error', path, message: 'Boolean setting default must be true/false' });
        } else if (def.type === 'text' || def.type === 'color' || def.type === 'select') {
          if (typeof def.default !== 'string') issues.push({ level: 'error', path, message: 'Text/colour/select setting default must be a string' });
        }
        if (def.type === 'select') {
          if (!Array.isArray(def.options) || def.options.length === 0 || def.options.some((o: any) => !o || typeof o.value !== 'string' || !o.value || o.value.length > 256)) {
            issues.push({ level: 'error', path, message: 'Select settings need at least one {label, value} option with a non-empty value (max 256 chars)' });
          } else if (!def.options.some((o: any) => o.value === def.default)) {
            issues.push({ level: 'warning', path, message: 'Select default is not one of its options' });
          }
        }
        if (def.type === 'number' || def.type === 'range') {
          if (typeof def.default !== 'number' || !Number.isFinite(def.default)) {
            issues.push({ level: 'error', path, message: 'Numeric setting default must be a finite number' });
          }
          if (def.min != null && (!Number.isFinite(def.min))) issues.push({ level: 'error', path, message: 'min must be a finite number' });
          if (def.max != null && (!Number.isFinite(def.max))) issues.push({ level: 'error', path, message: 'max must be a finite number' });
          if (def.min != null && def.max != null && def.min > def.max) {
            issues.push({ level: 'error', path, message: 'min must be <= max' });
          }
          if (typeof def.default === 'number' && def.min != null && def.default < def.min) {
            issues.push({ level: 'error', path, message: 'Default is below min' });
          }
          if (typeof def.default === 'number' && def.max != null && def.default > def.max) {
            issues.push({ level: 'error', path, message: 'Default is above max' });
          }
        }
        if (def.css_var && !CSS_VAR_RE.test(def.css_var)) {
          issues.push({ level: 'error', path, message: 'css_var must look like --my-token' });
        }
        if (def.data_attr && !DATA_ATTR_RE.test(def.data_attr)) {
          issues.push({ level: 'error', path, message: 'data_attr must contain only letters, digits and dashes' });
        }
      });
    }
  }

  const overrides = theme.component_overrides;
  if (overrides !== undefined) {
    if (!isPlainObject(overrides)) {
      issues.push({ level: 'error', path: 'component_overrides', message: 'component_overrides must be an object' });
    } else {
      for (const [slot, value] of Object.entries(overrides)) {
        const allowed = COMPONENT_VARIANTS[slot as ThemeComponentSlot];
        if (!allowed) {
          issues.push({ level: 'error', path: `component_overrides.${slot}`, message: `Unsupported component slot "${slot}"` });
        } else if (typeof value !== 'string' || !allowed.includes(value)) {
          issues.push({ level: 'error', path: `component_overrides.${slot}`, message: `Unsupported variant "${value}"` });
        }
      }
    }
  }

  const compat = theme.compatibility;
  if (compat) {
    const version = opts.panelVersion;
    if (compat.min_panel_version && version && compareVersions(version, compat.min_panel_version) < 0) {
      issues.push({ level: 'error', path: 'compatibility.min_panel_version', message: `Theme requires panel ${compat.min_panel_version} or newer (running ${version})` });
    }
    if (compat.max_panel_version && version && compareVersions(version, compat.max_panel_version) > 0) {
      issues.push({ level: 'warning', path: 'compatibility.max_panel_version', message: `Theme was tested up to panel ${compat.max_panel_version} (running ${version})` });
    }
  }
  return issues;
}

export function compareVersions(a: string, b: string): number {
  const pa = a.split(/[.+-]/).map((x) => parseInt(x, 10) || 0);
  const pb = b.split(/[.+-]/).map((x) => parseInt(x, 10) || 0);
  const n = Math.max(pa.length, pb.length);
  for (let i = 0; i < n; i++) {
    const d = (pa[i] || 0) - (pb[i] || 0);
    if (d !== 0) return d < 0 ? -1 : 1;
  }
  return 0;
}

// ------------------------------------------------------------------
// Accessibility / contrast
// ------------------------------------------------------------------
export interface ContrastCheck {
  id: string;
  label: string;
  foreground: string;
  background: string;
  ratio: number | null;
  required: number;
  pass: boolean;
  note?: string;
}

function relativeLuminance(c: { r: number; g: number; b: number }): number {
  const f = (v: number) => {
    const s = v / 255;
    return s <= 0.04045 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
  };
  return 0.2126 * f(c.r) + 0.7152 * f(c.g) + 0.0722 * f(c.b);
}

function blend(fg: { r: number; g: number; b: number; a: number }, bg: { r: number; g: number; b: number; a?: number }): { r: number; g: number; b: number } {
  const a = Math.max(0, Math.min(1, fg.a));
  const ba = bg.a == null ? 1 : Math.max(0, Math.min(1, bg.a));
  return {
    r: fg.r * a + bg.r * (1 - a),
    g: fg.g * a + bg.g * (1 - a),
    b: fg.b * a + bg.b * (1 - a),
  };
}

export function contrastRatio(fg: string, bg: string, backdrop?: string): number | null {
  const f = parseColor(fg);
  const b = parseColor(bg);
  if (!f || !b) return null;
  const base = parseColor(backdrop || '#000000') || { r: 0, g: 0, b: 0, a: 1 };
  const under = blend(b, base);
  const over = blend(f, { ...under, a: 1 });
  const l1 = relativeLuminance(over);
  const l2 = relativeLuminance(under);
  const ratio = (Math.max(l1, l2) + 0.05) / (Math.min(l1, l2) + 0.05);
  return Math.round(ratio * 100) / 100;
}

export function auditThemeContrast(theme: Theme): ContrastCheck[] {
  const pageBg = theme.background?.color || '#000000';
  const cardBg = theme.card?.background || pageBg;
  const checks: Array<Omit<ContrastCheck, 'ratio' | 'pass'>> = [
    { id: 'body', label: 'Body text on page background', foreground: theme.typography.body_color, background: pageBg, required: 4.5 },
    { id: 'heading', label: 'Headings on page background', foreground: theme.typography.heading_color, background: pageBg, required: 3 },
    { id: 'card', label: 'Card text on card background', foreground: theme.card.text_color, background: cardBg, required: 4.5 },
    { id: 'sidebar', label: 'Sidebar text on sidebar background', foreground: theme.sidebar.text_color, background: theme.sidebar.background, required: 4.5 },
    { id: 'sidebar-active', label: 'Active sidebar text', foreground: theme.sidebar.active_text_color, background: theme.sidebar.active_background, required: 4.5 },
    { id: 'button', label: 'Primary button label', foreground: theme.button.text_color, background: theme.button.background, required: 4.5 },
    { id: 'link', label: 'Links on page background', foreground: theme.typography.link_color, background: pageBg, required: 4.5 },
    { id: 'header', label: 'Header text on header background', foreground: (theme.header as any).text_color || theme.typography.body_color, background: theme.header.background, required: 4.5 },
  ];
  return checks.map((c) => {
    const ratio = contrastRatio(c.foreground, c.background, pageBg);
    return { ...c, ratio, pass: ratio == null ? true : ratio >= c.required, ...(ratio == null ? { note: 'Colour format not analysable (media/transparent)' } : {}) };
  });
}

// ------------------------------------------------------------------
// Helpers shared with the store / studio
// ------------------------------------------------------------------
export function cssTokenValue(v: ThemeSettingValue): string {
  if (typeof v === 'number') return String(Math.round(v * 1000) / 1000);
  return String(v).replace(/[;}{<>\n\r]/g, '').trim().slice(0, 512);
}
