// Unit tests for the Files-page action policy (instanceControls.ts). esbuild
// bundles the TS module (aliases resolved) to a temp ESM file, then the
// built-in node test runner exercises the same helpers the SPA uses.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { buildSync } from 'esbuild';

const dir = mkdtempSync(join(tmpdir(), 'ks-panel-files-policy-'));
const outfile = join(dir, 'instanceControls.mjs');
buildSync({
  entryPoints: ['src/features/instances/utils/instanceControls.ts'],
  outfile,
  bundle: true,
  format: 'esm',
  platform: 'neutral',
  logLevel: 'silent',
  alias: { '@': './src' },
});
const {
  DEFAULT_FILES_PAGE_POLICY,
  controlPageFilesPolicy,
  filesPolicyBlockReason,
  resolveInstanceControls,
} = await import(pathToFileURL(outfile).href);

test.after(() => rmSync(dir, { recursive: true, force: true }));

test('defaults allow every action and block nothing', () => {
  const policy = controlPageFilesPolicy(resolveInstanceControls(''), 'files');
  assert.deepEqual(policy, DEFAULT_FILES_PAGE_POLICY);
  assert.equal(filesPolicyBlockReason(policy, '/srv/app.php'), null);
});

test('read-only forces mutations off but keeps download and search', () => {
  const controls = resolveInstanceControls(`
instance_controls:
  shortcuts:
    files:
      read_only: true
      allow_download: false
      allow_search: true
`);
  const policy = controlPageFilesPolicy(controls, 'files');
  assert.equal(policy.readOnly, true);
  for (const key of ['allowUpload', 'allowUrlUpload', 'allowMkdir', 'allowWrite', 'allowRename', 'allowCopy', 'allowDelete', 'allowChmod', 'allowArchive', 'allowExtract']) {
    assert.equal(policy[key], false, `${key} should be forced off`);
  }
  assert.equal(policy.allowDownload, false, 'explicit download opt-out wins');
  assert.equal(policy.allowSearch, true);
});

test('per-action toggles and blocked formats/names respect the scope', () => {
  const controls = resolveInstanceControls(`
instance_controls:
  shortcuts:
    files:
      allow_upload: false
      allow_delete: false
      blocked_ext: ".PHP, exe"
      blocked_names: "authorized_keys"
      blocked_scope: "/mc"
`);
  const policy = controlPageFilesPolicy(controls, 'files');
  assert.equal(policy.allowUpload, false);
  assert.equal(policy.allowDelete, false);
  assert.equal(policy.allowRename, true);
  assert.match(filesPolicyBlockReason(policy, '/mc/plugin.php'), /\.php/);
  assert.match(filesPolicyBlockReason(policy, '/mc/tool.EXE'), /\.exe/);
  assert.match(filesPolicyBlockReason(policy, '/mc/authorized_keys'), /authorized_keys/);
  assert.equal(filesPolicyBlockReason(policy, '/var/plugin.php'), null);
  assert.equal(filesPolicyBlockReason(policy, '/mc/notes.txt'), null);
});

test('extension lists are normalized for storage and matching', () => {
  const controls = resolveInstanceControls(`
instance_controls:
  shortcuts:
    files:
      blocked_ext: [PHP, ".Sh", " php "]
`);
  const policy = controlPageFilesPolicy(controls, 'files');
  assert.deepEqual(policy.blockedExtensions, ['php', 'sh']);
  assert.match(filesPolicyBlockReason(policy, '/a.php'), /\.php/);
});
