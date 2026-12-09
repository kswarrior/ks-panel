import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { buildSync } from 'esbuild';

const dir = mkdtempSync(join(tmpdir(), 'ks-panel-kspm-'));
const outfile = join(dir, 'kspm.mjs');
buildSync({
  entryPoints: ['src/shared/lib/kspm.ts'],
  outfile,
  bundle: true,
  format: 'esm',
  platform: 'neutral',
  logLevel: 'silent',
});
const { crc32, createStoredZip, buildKspm } = await import(pathToFileURL(outfile).href);

test.after(() => rmSync(dir, { recursive: true, force: true }));

function readEntries(zip) {
  const view = new DataView(zip.buffer, zip.byteOffset, zip.byteLength);
  let eocd = -1;
  for (let i = zip.length - 22; i >= 0; i--) {
    if (view.getUint32(i, true) === 0x06054b50) { eocd = i; break; }
  }
  assert.notEqual(eocd, -1);
  const count = view.getUint16(eocd + 10, true);
  let offset = view.getUint32(eocd + 16, true);
  const out = new Map();
  for (let i = 0; i < count; i++) {
    assert.equal(view.getUint32(offset, true), 0x02014b50);
    const method = view.getUint16(offset + 10, true);
    const size = view.getUint32(offset + 24, true);
    const nameLen = view.getUint16(offset + 28, true);
    const localOffset = view.getUint32(offset + 42, true);
    const name = new TextDecoder().decode(zip.subarray(offset + 46, offset + 46 + nameLen));
    assert.equal(view.getUint32(localOffset, true), 0x04034b50);
    assert.equal(view.getUint16(localOffset + 8, true), method);
    const localNameLen = view.getUint16(localOffset + 26, true);
    const dataOffset = localOffset + 30 + localNameLen;
    out.set(name, zip.subarray(dataOffset, dataOffset + size));
    offset += 46 + nameLen;
  }
  return out;
}

test('crc32 matches the standard check value', () => {
  assert.equal(crc32(new TextEncoder().encode('123456789')), 0xcbf43926);
});

test('createStoredZip writes a readable manifest-only archive', () => {
  const zip = createStoredZip([{ path: 'manifest.json', data: '{"name":"x"}' }]);
  assert.deepEqual(Array.from(zip.subarray(0, 4)), [0x50, 0x4b, 0x03, 0x04]);
  const entries = readEntries(zip);
  assert.equal(entries.size, 1);
  assert.equal(new TextDecoder().decode(entries.get('manifest.json')), '{"name":"x"}');
});

test('buildKspm adds manifest and entrypoint files deterministically', () => {
  const zip = buildKspm(
    { name: 'Demo', slug: 'demo', entrypoints: { backend: 'backend/main.js' } },
    { 'backend/main.js': 'ks.log("ok");', 'frontend/bundle.js': new Uint8Array([1, 2, 3]) },
  );
  const entries = readEntries(zip);
  assert.deepEqual([...entries.keys()], ['backend/main.js', 'frontend/bundle.js', 'manifest.json']);
  assert.equal(new TextDecoder().decode(entries.get('backend/main.js')), 'ks.log("ok");');
  assert.deepEqual(Array.from(entries.get('frontend/bundle.js')), [1, 2, 3]);
  assert.equal(JSON.parse(new TextDecoder().decode(entries.get('manifest.json'))).slug, 'demo');
});

test('unsafe and duplicate paths are rejected', () => {
  assert.throws(() => createStoredZip([{ path: '../manifest.json', data: 'x' }]));
  assert.throws(() => createStoredZip([{ path: '/manifest.json', data: 'x' }]));
  assert.throws(() => createStoredZip([{ path: 'a\\b.js', data: 'x' }]));
  assert.throws(() => createStoredZip([
    { path: 'manifest.json', data: 'x' },
    { path: 'manifest.json', data: 'y' },
  ]));
});
