// Unit tests for the side-effect-free theme runtime: inheritance, sparse
// storage, schemes, settings, validation and contrast. esbuild bundles the TS
// module (aliases resolved) into a temp ESM file, then node:test runs it.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { buildSync } from 'esbuild';

const dir = mkdtempSync(join(tmpdir(), 'ks-theme-runtime-'));
const outfile = join(dir, 'themeRuntime.mjs');
buildSync({
  entryPoints: ['src/features/themes/runtime/themeRuntime.ts'],
  outfile,
  bundle: true,
  format: 'esm',
  platform: 'neutral',
  alias: { '@': './src' },
  logLevel: 'silent',
});
const runtime = await import(pathToFileURL(outfile).href);
const { DEFAULT_THEME } = await import(pathToFileURL(outfile).href).then(async () => {
  const defaultsFile = join(dir, 'defaults.mjs');
  buildSync({
    entryPoints: ['src/theme/defaults.ts'],
    outfile: defaultsFile,
    bundle: true,
    format: 'esm',
    platform: 'neutral',
    alias: { '@': './src' },
    logLevel: 'silent',
  });
  return import(pathToFileURL(defaultsFile).href);
});

test.after(() => rmSync(dir, { recursive: true, force: true }));

const clone = (v) => JSON.parse(JSON.stringify(v));

function detached(id, patch = {}) {
  return { ...clone(DEFAULT_THEME), id, name: id, builtin: false, ...patch };
}

test('child themes inherit parent tokens and override only their own', () => {
  const parent = detached('parent', { card: { ...clone(DEFAULT_THEME.card), background: '#111111' } });
  const child = {
    ...detached('child'),
    parent_id: 'parent',
    card: { text_color: '#abcdef' },
  };
  const resolved = runtime.resolveThemeInheritance(child, { local: [parent, child], global: [] });
  assert.deepEqual(resolved.chain, ['parent', 'child']);
  assert.equal(resolved.theme.card.background, '#111111');
  assert.equal(resolved.theme.card.text_color, '#abcdef');
});

test('missing parent and cycles are reported, never thrown', () => {
  const orphan = { ...detached('orphan'), parent_id: 'nope' };
  const orphanResolved = runtime.resolveThemeInheritance(orphan, { local: [orphan], global: [] });
  assert.equal(orphanResolved.theme.id, 'orphan');
  assert.ok(orphanResolved.warnings.some((w) => w.level === 'warning'));

  const a = { ...detached('a'), parent_id: 'b' };
  const b = { ...detached('b'), parent_id: 'a' };
  const cyc = runtime.resolveThemeInheritance(a, { local: [a, b], global: [] });
  assert.ok(cyc.warnings.some((w) => w.level === 'error'));
});

test('buildSparseTheme keeps metadata + only changed fields', () => {
  const parent = detached('parent', { card: { ...clone(DEFAULT_THEME.card), background: '#111111' } });
  const child = {
    ...detached('child', { card: { ...clone(DEFAULT_THEME.card), background: '#222222' } }),
    parent_id: 'parent',
  };
  const sparse = runtime.buildSparseTheme(child, { local: [parent, child], global: [] });
  assert.equal(sparse.parent_id, 'parent');
  assert.equal(sparse.card.background, '#222222');
  assert.equal(sparse.card.text_color, undefined);
});

test('scheme resolution overlays light/dark tokens with fallback metadata', () => {
  const theme = detached('schemed', {
    schemes: {
      light: { background: { type: 'color', color: '#ffffff' }, card: { background: '#fafafa' } },
    },
  });
  const light = runtime.resolveSchemeTheme(theme, 'light');
  assert.equal(light.applied, 'light');
  assert.equal(light.theme.background.color, '#ffffff');
  assert.equal(light.theme.card.background, '#fafafa');
  const dark = runtime.resolveSchemeTheme(theme, 'dark');
  assert.equal(dark.applied, 'dark');
  assert.equal(dark.fellBack, true);
  assert.equal(dark.theme.background.color, theme.background.color);
});

test('settings are clamped, filtered and applied to CSS vars + attributes', () => {
  const theme = detached('settings', {
    settings_schema: [
      { key: 'glow', label: 'Glow', type: 'number', default: 4, min: 0, max: 10, step: 1, css_var: '--ks-glow' },
      { key: 'density', label: 'Density', type: 'select', default: 'cozy', options: [
        { label: 'Cozy', value: 'cozy' }, { label: 'Compact', value: 'compact' },
      ], data_attr: 'density' },
      { key: 'sharp', label: 'Sharp', type: 'boolean', default: false, data_attr: 'sharp' },
    ],
  });
  const { values } = runtime.sanitizeThemeSettings(theme, { glow: 99, density: 'compact', sharp: true, stale: 1 });
  assert.equal(values.glow, 10);
  assert.equal(values.density, 'compact');
  assert.equal(values.sharp, true);
  assert.equal(values.stale, undefined);
  const effect = runtime.settingDOMEffect(theme, values);
  assert.equal(effect.vars['--ks-glow'], '10');
  assert.equal(effect.attrs['data-ks-setting-density'], 'compact');
  assert.equal(effect.attrs['data-ks-setting-sharp'], 'true');
});

test('validation catches unsafe CSS and id problems', () => {
  const bad = detached('bad id!', {
    name: '',
    customCSS: { global: '.x{}</style><script>alert(1)</script>', scopes: {} },
  });
  const issues = runtime.validateTheme(bad);
  assert.ok(issues.some((i) => i.path === 'id'));
  assert.ok(issues.some((i) => i.path === 'name'));
  assert.ok(issues.some((i) => i.path === 'customCSS.global'));
  const cssIssues = runtime.validateCustomCSS('a { color: red; }');
  assert.equal(cssIssues.filter((i) => i.level === 'error').length, 0);
});

test('contrast audit flags an unreadable card', () => {
  const theme = detached('low-contrast', {
    card: { ...clone(DEFAULT_THEME.card), background: '#777777', text_color: '#888888' },
  });
  const checks = runtime.auditThemeContrast(theme);
  assert.ok(checks.length > 0);
  assert.ok(checks.some((c) => !c.pass));
});

test('sparse normalisation keeps missing sections inherited from the parent', () => {
  const parent = detached('parent', {
    card: { ...clone(DEFAULT_THEME.card), background: '#111111' },
    background: { ...clone(DEFAULT_THEME.background), color: '#101010' },
  });
  // This is exactly what loadPersisted()/loadGlobal() feed the resolver: a
  // stored child that only overrides card.text_color. Normalising with the
  // default theme spread used to fill card.background/background with defaults
  // and silently replace the parent's values.
  const child = runtime.normaliseTheme(
    { id: 'child', name: 'child', parent_id: 'parent', card: { text_color: '#abcdef' } },
    { sparse: true },
  );
  assert.equal(child.background, undefined);
  assert.equal(child.card.background, undefined);
  const resolved = runtime.resolveThemeInheritance(child, { local: [parent, child], global: [] });
  assert.equal(resolved.theme.card.background, '#111111');
  assert.equal(resolved.theme.card.text_color, '#abcdef');
  assert.equal(resolved.theme.background.color, '#101010');
});

test('sparse child customCSS keeps the parent global CSS and merges scoped CSS', () => {
  const parent = detached('parent', {
    customCSS: { global: '.parent { color: red; }', scopes: { 'area:admin': '.parent-admin {}' } },
  });
  const child = runtime.normaliseTheme(
    {
      id: 'child',
      name: 'child',
      parent_id: 'parent',
      customCSS: { scopes: { 'page:settings': '.child-page {}' } },
    },
    { sparse: true },
  );
  const resolved = runtime.resolveThemeInheritance(child, { local: [parent, child], global: [] });
  assert.equal(resolved.theme.customCSS.global, '.parent { color: red; }');
  assert.equal(resolved.theme.customCSS.scopes['area:admin'], '.parent-admin {}');
  assert.equal(resolved.theme.customCSS.scopes['page:settings'], '.child-page {}');
});

test('inheritance depth allows 8 parent links and rejects 9', () => {
  const makeChain = (links) => {
    const themes = [];
    for (let i = links; i >= 0; i--) {
      const t = detached(`t${i}`, i === links ? {} : { parent_id: `t${i + 1}` });
      themes.push(t);
    }
    return themes;
  };
  const okThemes = makeChain(8);
  const ok = runtime.resolveThemeInheritance(okThemes[okThemes.length - 1], { local: okThemes, global: [] });
  assert.equal(ok.warnings.filter((w) => w.level === 'error').length, 0);
  assert.equal(ok.chain.length, 9);

  const tooDeepThemes = makeChain(9);
  const tooDeep = runtime.resolveThemeInheritance(tooDeepThemes[tooDeepThemes.length - 1], { local: tooDeepThemes, global: [] });
  assert.ok(tooDeep.warnings.some((w) => w.level === 'error' && /depth/.test(w.message)));
});

test('nested scroll tokens validate and unsafe URLs are still rejected', () => {
  const nested = detached('nested', {
    scroll: {
      sidebar: { background: 'rgba(0,0,0,.5)', blur: 8 },
      page: { thumb_color: '#123456' },
      tabs: { padding_h: 4 },
    },
  });
  assert.equal(runtime.validateTheme(nested).filter((i) => i.level === 'error').length, 0);

  const unsafe = detached('unsafe', {
    background: { ...clone(DEFAULT_THEME.background), image_url: 'javascript:alert(1)' },
  });
  assert.ok(runtime.validateTheme(unsafe).some((i) => i.path === 'background.image_url' && i.level === 'error'));
});
