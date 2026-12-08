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
    card: { ...clone(DEFAULT_THEME.card), text_color: '#abcdef' },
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
      ], data_attr: 'data-ks-density' },
      { key: 'sharp', label: 'Sharp', type: 'boolean', default: false, data_attr: 'data-ks-sharp' },
    ],
  });
  const { values } = runtime.sanitizeThemeSettings(theme, { glow: 99, density: 'compact', sharp: true, stale: 1 });
  assert.equal(values.glow, 10);
  assert.equal(values.density, 'compact');
  assert.equal(values.sharp, true);
  assert.equal(values.stale, undefined);
  const effect = runtime.settingDOMEffect(theme, values);
  assert.equal(effect.vars['--ks-glow'], '10');
  assert.equal(effect.attrs['data-ks-density'], 'compact');
  assert.equal(effect.attrs['data-ks-sharp'], 'true');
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
  assert.ok(checks.some((c) => c.level === 'error' || c.level === 'warning'));
});
