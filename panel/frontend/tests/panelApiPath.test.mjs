// Unit tests for the sandboxed page SDK path resolver. esbuild bundles the
// dependency-free TS module to ESM in a temp file, then the built-in node
// test runner exercises the traversal rules. No extra test framework.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { buildSync } from 'esbuild';

const dir = mkdtempSync(join(tmpdir(), 'ks-panel-apipath-'));
const outfile = join(dir, 'panelApiPath.mjs');
buildSync({
  entryPoints: ['src/shared/lib/panelApiPath.ts'],
  outfile,
  bundle: true,
  format: 'esm',
  platform: 'neutral',
  logLevel: 'silent',
});
const { resolvePanelApiPath, PANEL_API_MAX_PATH_CHARS } = await import(pathToFileURL(outfile).href);

test.after(() => rmSync(dir, { recursive: true, force: true }));

test('empty path targets the instance root', () => {
  assert.equal(resolvePanelApiPath(7, ''), '/api/instances/7');
});

test('instance-relative paths are auto-bound', () => {
  assert.equal(resolvePanelApiPath(7, '/processes'), '/api/instances/7/processes');
  assert.equal(resolvePanelApiPath(7, '/files?path=%2Fetc%2Fapp.conf'), '/api/instances/7/files?path=%2Fetc%2Fapp.conf');
});

test('absolute paths under the same instance pass through', () => {
  assert.equal(resolvePanelApiPath(7, '/api/instances/7/metrics?range=1h'), '/api/instances/7/metrics?range=1h');
});

test('dot-dot traversal cannot cross instances', () => {
  assert.equal(resolvePanelApiPath(7, '/api/instances/7/../8/processes'), null);
  assert.equal(resolvePanelApiPath(7, '/../8/processes'), null);
});

test('encoded traversal is rejected', () => {
  assert.equal(resolvePanelApiPath(7, '/api/instances/7/%2e%2e/8/processes'), null);
  assert.equal(resolvePanelApiPath(7, '/%2E%2E/8'), null);
  assert.equal(resolvePanelApiPath(7, '/api/instances/7/%2fetc'), null);
  assert.equal(resolvePanelApiPath(7, '/api/instances/7/%5cetc'), null);
});

test('foreign API roots and protocol-relative URLs are rejected', () => {
  assert.equal(resolvePanelApiPath(7, '/api/instances/8/processes'), null);
  assert.equal(resolvePanelApiPath(7, '/api/admin/users'), null);
  assert.equal(resolvePanelApiPath(7, '//evil.example/api'), null);
});

test('fragments, backslashes and control characters are rejected', () => {
  assert.equal(resolvePanelApiPath(7, '/processes#frag'), null);
  assert.equal(resolvePanelApiPath(7, '/a\\b'), null);
  assert.equal(resolvePanelApiPath(7, '/a\nb'), null);
});

test('oversized paths and invalid instance ids are rejected', () => {
  assert.equal(resolvePanelApiPath(7, '/' + 'a'.repeat(PANEL_API_MAX_PATH_CHARS)), null);
  assert.equal(resolvePanelApiPath(0, '/processes'), null);
  assert.equal(resolvePanelApiPath(-1, '/processes'), null);
  assert.equal(resolvePanelApiPath(1.5, '/processes'), null);
});
