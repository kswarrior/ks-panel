export interface KspmFile {
  path: string;
  data: string | Uint8Array;
}

const textEncoder = new TextEncoder();
const CRC_TABLE = (() => {
  const table = new Uint32Array(256);
  for (let n = 0; n < 256; n++) {
    let c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    table[n] = c >>> 0;
  }
  return table;
})();

export function crc32(data: Uint8Array): number {
  let crc = 0xffffffff;
  for (let i = 0; i < data.length; i++) crc = (crc >>> 8) ^ CRC_TABLE[(crc ^ data[i]) & 0xff];
  return (crc ^ 0xffffffff) >>> 0;
}

function encodePath(path: string): Uint8Array {
  if (typeof path !== 'string') throw new Error('package path must be a string');
  if (!path || path.startsWith('/') || path.includes('\\') || /^[a-zA-Z]:/.test(path)) {
    throw new Error(`invalid package path: ${path}`);
  }
  const parts = path.split('/');
  for (const part of parts) {
    if (!part || part === '.' || part === '..') throw new Error(`invalid package path: ${path}`);
  }
  const bytes = textEncoder.encode(path);
  if (bytes.length > 512) throw new Error(`package path too long: ${path}`);
  return bytes;
}

function concat(chunks: Uint8Array[], total: number): Uint8Array {
  const out = new Uint8Array(total);
  let offset = 0;
  for (const chunk of chunks) {
    out.set(chunk, offset);
    offset += chunk.length;
  }
  return out;
}

function u16(view: DataView, offset: number, value: number): void {
  view.setUint16(offset, value, true);
}

function u32(view: DataView, offset: number, value: number): void {
  view.setUint32(offset, value >>> 0, true);
}

export function createStoredZip(files: KspmFile[]): Uint8Array {
  if (files.length > 0xffff) throw new Error('too many package entries');
  const seen = new Set<string>();
  const entries = files.map((file) => {
    const name = encodePath(file.path);
    const key = new TextDecoder().decode(name);
    if (seen.has(key)) throw new Error(`duplicate package path: ${file.path}`);
    seen.add(key);
    const data = typeof file.data === 'string' ? textEncoder.encode(file.data) : file.data;
    if (!(data instanceof Uint8Array)) throw new Error(`invalid data for package path: ${file.path}`);
    if (data.length > 0xffffffff) throw new Error(`package entry too large: ${file.path}`);
    return { name, data, crc: crc32(data) };
  }).sort((a, b) => {
    const an = new TextDecoder().decode(a.name);
    const bn = new TextDecoder().decode(b.name);
    return an < bn ? -1 : an > bn ? 1 : 0;
  });

  const chunks: Uint8Array[] = [];
  const central: Uint8Array[] = [];
  let offset = 0;
  let centralSize = 0;
  const dosTime = 0;
  const dosDate = (1 << 5) | 1;

  for (const entry of entries) {
    const local = new Uint8Array(30 + entry.name.length);
    const lv = new DataView(local.buffer);
    u32(lv, 0, 0x04034b50);
    u16(lv, 4, 20);
    u16(lv, 6, 0x0800);
    u16(lv, 8, 0);
    u16(lv, 10, dosTime);
    u16(lv, 12, dosDate);
    u32(lv, 14, entry.crc);
    u32(lv, 18, entry.data.length);
    u32(lv, 22, entry.data.length);
    u16(lv, 26, entry.name.length);
    u16(lv, 28, 0);
    local.set(entry.name, 30);

    const cd = new Uint8Array(46 + entry.name.length);
    const cv = new DataView(cd.buffer);
    u32(cv, 0, 0x02014b50);
    u16(cv, 4, 20);
    u16(cv, 6, 20);
    u16(cv, 8, 0x0800);
    u16(cv, 10, 0);
    u16(cv, 12, dosTime);
    u16(cv, 14, dosDate);
    u32(cv, 16, entry.crc);
    u32(cv, 20, entry.data.length);
    u32(cv, 24, entry.data.length);
    u16(cv, 28, entry.name.length);
    u16(cv, 30, 0);
    u16(cv, 32, 0);
    u16(cv, 34, 0);
    u16(cv, 36, 0);
    u32(cv, 38, 0);
    u32(cv, 42, offset);
    cd.set(entry.name, 46);

    chunks.push(local, entry.data);
    central.push(cd);
    centralSize += cd.length;
    offset += local.length + entry.data.length;
  }

  const eocd = new Uint8Array(22);
  const ev = new DataView(eocd.buffer);
  u32(ev, 0, 0x06054b50);
  u16(ev, 4, 0);
  u16(ev, 6, 0);
  u16(ev, 8, entries.length);
  u16(ev, 10, entries.length);
  u32(ev, 12, centralSize);
  u32(ev, 16, offset);
  u16(ev, 20, 0);

  return concat([...chunks, ...central, eocd], offset + centralSize + eocd.length);
}

export function buildKspm(
  manifest: Record<string, unknown>,
  files: Record<string, string | Uint8Array> = {},
): Uint8Array {
  const entries: KspmFile[] = [
    { path: 'manifest.json', data: JSON.stringify(manifest, null, 2) + '\n' },
  ];
  for (const [path, data] of Object.entries(files)) entries.push({ path, data });
  return createStoredZip(entries);
}
