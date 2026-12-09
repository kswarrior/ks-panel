import React, { Suspense, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  cancelFileJob,
  chmodPath,
  classifyEntry,
  copyPath,
  deletePath,
  downloadPath,
  entryNameError,
  fetchDiskUsage,
  fetchFileBlob,
  formatBytes,
  getFileJob,
  isAbortError,
  joinPath,
  listFiles,
  makeDir,
  MAX_EDITOR_BYTES,
  readFileForEditor,
  readFileText,
  renamePath,
  searchFiles,
  startArchiveJob,
  startExtractJob,
  statPath,
  uploadFile,
  uploadFromUrl,
  writeFile,
  type DiskUsage,
  type FileEntry,
  type FileJob,
  type FileKind,
  type SearchHit,
  type UploadProgress,
} from '@/features/instances/api/instanceFiles';
import { languageForFile } from '@/features/instances/lib/fileLanguages';
import type { FileEditorTab } from '@/features/instances/components/FileCodeEditor';
import {
  DEFAULT_FILES_PAGE_POLICY,
  filesPolicyBlockReason,
  type FilesPagePolicy,
} from '@/features/instances/utils/instanceControls';
import { useConfirm } from '@/shared/stores/confirmStore';

const FileCodeEditor = React.lazy(() => import('@/features/instances/components/FileCodeEditor'));

function toast(message: string, type: 'success' | 'error' | 'info' = 'info') {
  window.dispatchEvent(new CustomEvent('ks-toast', { detail: { message, type } }));
}

function errText(e: unknown, fallback: string) {
  return e instanceof Error && e.message ? e.message : fallback;
}

function dirname(path: string): string {
  const i = path.lastIndexOf('/');
  return i <= 0 ? '/' : path.slice(0, i);
}

function basename(path: string): string {
  const clean = path.replace(/\/+$/, '');
  const i = clean.lastIndexOf('/');
  return i < 0 ? clean : clean.slice(i + 1);
}

// normalizeLocalPath mirrors normalizeControlRootPath for paths coming from
// the UI (breadcrumbs, listings, search hits) so root comparisons are stable.
function normalizeLocalPath(path: string): string {
  const raw = String(path || '').trim();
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

function fmtDate(ts: number): string {
  if (!ts) return '—';
  const d = new Date(ts * 1000);
  if (Number.isNaN(d.getTime())) return '—';
  return d.toLocaleString(undefined, { year: 'numeric', month: 'short', day: '2-digit', hour: '2-digit', minute: '2-digit' });
}

const ICON_PATHS: Record<FileKind, React.ReactNode> = {
  folder: <path d="M4 20h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.93a2 2 0 0 1-1.66-.9l-.82-1.2A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13c0 1.1.9 2 2 2Z" />,
  image: <><rect x="3" y="3" width="18" height="18" rx="2" /><circle cx="9" cy="9" r="2" /><path d="m21 15-5-5L5 21" /></>,
  code: <><polyline points="16 18 22 12 16 6" /><polyline points="8 6 2 12 8 18" /></>,
  text: <><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z" /><polyline points="14 2 14 8 20 8" /><line x1="16" y1="13" x2="8" y2="13" /><line x1="16" y1="17" x2="8" y2="17" /></>,
  archive: <><rect x="3" y="3" width="18" height="18" rx="2" /><line x1="12" y1="3" x2="12" y2="9" /><line x1="10" y1="6" x2="14" y2="6" /><line x1="10" y1="9" x2="14" y2="9" /></>,
  binary: <><circle cx="12" cy="12" r="9" /><path d="M8 12h8" /><path d="M12 8v8" /></>,
};

const ICON_TONE: Record<FileKind, string> = {
  folder: 'text-amber-300',
  image: 'text-fuchsia-300',
  code: 'text-sky-300',
  text: 'text-gray-300',
  archive: 'text-orange-300',
  binary: 'text-gray-500',
};

const FileGlyph: React.FC<{ kind: FileKind }> = ({ kind }) => (
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" className={`h-4 w-4 shrink-0 ${ICON_TONE[kind]}`} aria-hidden="true">
    {ICON_PATHS[kind]}
  </svg>
);

const button = 'inline-flex items-center justify-center gap-1.5 rounded-lg border border-white/10 bg-white/[0.04] px-2.5 py-1.5 text-xs font-medium text-gray-300 transition hover:bg-white/10 hover:text-white disabled:cursor-not-allowed disabled:opacity-40';
const iconButton = 'inline-flex h-7 w-7 items-center justify-center rounded-md border border-transparent text-gray-500 transition hover:border-white/10 hover:bg-white/10 hover:text-white disabled:opacity-30';

const icon = (path: React.ReactNode) => (
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-3.5 w-3.5" aria-hidden="true">{path}</svg>
);

function uniqueName(name: string, used: Set<string>): string {
  if (!used.has(name)) return name;
  const m = name.match(/^(.*?)(\.[^.]*)?$/);
  const stem = m?.[1] || name;
  const ext = m?.[2] || '';
  for (let i = 1; i < 1000; i++) {
    const candidate = `${stem} (${i})${ext}`;
    if (!used.has(candidate)) return candidate;
  }
  return `${stem}-${Date.now()}${ext}`;
}

function cleanRelPath(input: string): string {
  return String(input || '')
    .split('/')
    .filter((s) => s && s !== '.' && s !== '..')
    .join('/');
}

function sleep(ms: number) {
  return new Promise((resolve) => window.setTimeout(resolve, ms));
}

interface PromptState {
  title: string;
  label: string;
  initial: string;
  placeholder?: string;
  actionLabel: string;
  validate?: (value: string) => string;
  onSubmit: (value: string) => Promise<void> | void;
}

const PromptModal: React.FC<{ state: PromptState; onClose: () => void }> = ({ state, onClose }) => {
  const [value, setValue] = useState(state.initial);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const inputRef = useRef<HTMLInputElement | null>(null);
  useEffect(() => { inputRef.current?.focus(); inputRef.current?.select(); }, []);
  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = value.trim();
    const problem = state.validate?.(trimmed) || (!trimmed ? 'Value is required' : '');
    if (problem) { setError(problem); return; }
    setBusy(true);
    setError('');
    try {
      await state.onSubmit(trimmed);
      onClose();
    } catch (err) {
      setError(errText(err, 'Action failed'));
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="fixed inset-0 z-[90] flex items-center justify-center bg-black/60 p-4 backdrop-blur-sm" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose(); }}>
      <form onSubmit={submit} className="w-full max-w-md rounded-xl border border-white/10 bg-neutral-900 p-5 shadow-2xl">
        <h3 className="text-sm font-semibold text-white">{state.title}</h3>
        <label className="mt-4 block text-[11px] uppercase tracking-wide text-gray-500">{state.label}</label>
        <input
          ref={inputRef}
          value={value}
          onChange={(e) => { setValue(e.target.value); setError(''); }}
          placeholder={state.placeholder}
          className="mt-1.5 w-full rounded-lg border border-white/10 bg-black/30 px-3 py-2 text-sm text-white outline-none focus:border-sky-400/60"
        />
        {error && <p className="mt-2 text-xs text-red-300">{error}</p>}
        <div className="mt-5 flex justify-end gap-2">
          <button type="button" className={button} onClick={onClose} disabled={busy}>Cancel</button>
          <button type="submit" className="inline-flex items-center rounded-lg border border-sky-400/40 bg-sky-500/20 px-3 py-1.5 text-xs font-semibold text-sky-100 transition hover:bg-sky-500/30 disabled:opacity-40" disabled={busy}>
            {busy ? 'Working…' : state.actionLabel}
          </button>
        </div>
      </form>
    </div>
  );
};

const ImageModal: React.FC<{ name: string; path: string; url: string; onClose: () => void }> = ({ name, path, url, onClose }) => (
  <div className="fixed inset-0 z-[80] flex items-center justify-center bg-black/75 p-4 backdrop-blur-sm">
    <div className="flex h-[88vh] w-full max-w-5xl flex-col overflow-hidden rounded-xl border border-white/10 bg-neutral-900 shadow-2xl">
      <div className="flex items-center gap-2 border-b border-white/10 px-4 py-3">
        <FileGlyph kind="image" />
        <div className="min-w-0 flex-1">
          <div className="truncate text-sm font-medium text-white">{name}</div>
          <div className="truncate text-[11px] text-gray-500">{path}</div>
        </div>
        <button type="button" className={button} onClick={onClose}>Close</button>
      </div>
      <div className="flex flex-1 items-center justify-center overflow-auto bg-[repeating-conic-gradient(#1f1f1f_0_25%,#151515_0_50%)] bg-[length:20px_20px] p-6">
        <img src={url} alt={name} className="max-h-full max-w-full rounded-lg shadow-xl" />
      </div>
    </div>
  </div>
);

interface ReportItem { name: string; ok: boolean; message?: string }

const ReportModal: React.FC<{ title: string; items: ReportItem[]; onClose: () => void }> = ({ title, items, onClose }) => {
  const failed = items.filter((i) => !i.ok).length;
  return (
    <div className="fixed inset-0 z-[90] flex items-center justify-center bg-black/60 p-4 backdrop-blur-sm" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose(); }}>
      <div className="flex max-h-[80vh] w-full max-w-lg flex-col overflow-hidden rounded-xl border border-white/10 bg-neutral-900 shadow-2xl">
        <div className="flex items-center justify-between border-b border-white/10 px-4 py-3">
          <div>
            <h3 className="text-sm font-semibold text-white">{title}</h3>
            <p className="text-[11px] text-gray-500">{items.length - failed} succeeded · {failed} failed</p>
          </div>
          <button type="button" className={button} onClick={onClose}>Close</button>
        </div>
        <div className="overflow-y-auto p-2">
          {items.map((item) => (
            <div key={item.name} className="flex items-start gap-2 rounded-lg px-2 py-1.5 text-xs hover:bg-white/[0.03]">
              <span className={item.ok ? 'text-emerald-300' : 'text-red-300'}>{item.ok ? '✓' : '✕'}</span>
              <div className="min-w-0 flex-1">
                <div className="truncate text-gray-200">{item.name}</div>
                {item.message && <div className="text-[11px] text-red-300/80">{item.message}</div>}
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
};

interface UploadItem {
  id: string;
  file: File;
  target: string;
  baseDir: string;
  status: 'queued' | 'uploading' | 'done' | 'error' | 'cancelled';
  loaded: number;
  total: number;
  speed: number;
  error?: string;
}

interface ActiveJob extends FileJob {
  label: string;
  targetDir: string;
}

async function entryFiles(entry: any, prefix: string, out: Array<{ file: File; rel: string }>): Promise<void> {
  if (!entry) return;
  if (entry.isFile) {
    const file: File = await new Promise((resolve, reject) => entry.file(resolve, reject));
    out.push({ file, rel: `${prefix}${file.name}` });
    return;
  }
  if (!entry.isDirectory) return;
  const reader = entry.createReader();
  for (;;) {
    const batch: any[] = await new Promise((resolve, reject) => reader.readEntries(resolve, reject));
    if (!batch.length) break;
    for (const child of batch) await entryFiles(child, `${prefix}${entry.name}/`, out);
  }
}

async function filesFromDrop(dt: DataTransfer): Promise<Array<{ file: File; rel: string }>> {
  const entries = Array.from(dt.items || [])
    .map((item) => (typeof item.webkitGetAsEntry === 'function' ? item.webkitGetAsEntry() : null))
    .filter(Boolean) as any[];
  const out: Array<{ file: File; rel: string }> = [];
  if (entries.length > 0) {
    for (const entry of entries) await entryFiles(entry, '', out);
    if (out.length > 0) return out;
  }
  return Array.from(dt.files || []).map((file) => ({ file, rel: (file as any).webkitRelativePath || file.name }));
}

async function runLimited<T>(items: T[], limit: number, fn: (item: T) => Promise<void>): Promise<ReportItem[]> {
  const results = new Array<ReportItem>(items.length);
  let next = 0;
  const worker = async () => {
    for (;;) {
      const idx = next++;
      if (idx >= items.length) return;
      try {
        await fn(items[idx]);
        results[idx] = { name: String(items[idx]), ok: true };
      } catch (e) {
        results[idx] = { name: String(items[idx]), ok: false, message: errText(e, 'failed') };
      }
    }
  };
  await Promise.all(Array.from({ length: Math.min(limit, items.length) }, worker));
  return results;
}

const InstanceFiles: React.FC<{
  instanceId: number;
  /** Configured Files root (instance_controls.shortcuts.files.root). */
  filesRoot?: string;
  /** When true, navigation and API calls stay inside filesRoot. */
  filesRootLock?: boolean;
  /** Per-action allow-list + blocked formats/names (instance_controls.shortcuts.files). */
  filesPolicy?: FilesPagePolicy;
}> = ({ instanceId, filesRoot, filesRootLock, filesPolicy }) => {
  const confirm = useConfirm();
  const policy = filesPolicy ?? DEFAULT_FILES_PAGE_POLICY;
  const canUpload = !policy.readOnly && policy.allowUpload;
  const canUrlUpload = canUpload && policy.allowUrlUpload;
  const canDownload = policy.allowDownload;
  const canMkdir = !policy.readOnly && policy.allowMkdir;
  const canWrite = !policy.readOnly && policy.allowWrite;
  const canRename = !policy.readOnly && policy.allowRename;
  const canCopy = !policy.readOnly && policy.allowCopy;
  const canDelete = !policy.readOnly && policy.allowDelete;
  const canChmod = !policy.readOnly && policy.allowChmod;
  const canArchive = !policy.readOnly && policy.allowArchive;
  const canExtract = !policy.readOnly && policy.allowExtract;
  const canSearch = policy.allowSearch;
  // root = directory the page opens in; root_lock confines navigation to it.
  // A root of "/" (or no root) covers the whole filesystem, so the lock has
  // nothing to clamp.
  const filesRootDir = filesRoot ? normalizeLocalPath(filesRoot) : '';
  const lockedRoot = filesRootLock && filesRootDir !== '' && filesRootDir !== '/' ? filesRootDir : '';
  const filesFloor = lockedRoot || '/';
  const withinFilesRoot = useCallback(
    (path: string) => lockedRoot === '' || normalizeLocalPath(path) === lockedRoot || normalizeLocalPath(path).startsWith(`${lockedRoot}/`),
    [lockedRoot],
  );
  const [dir, setDir] = useState(filesRootDir || '/');
  const [entries, setEntries] = useState<FileEntry[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [prompt, setPrompt] = useState<PromptState | null>(null);
  const [query, setQuery] = useState('');
  const [searching, setSearching] = useState(false);
  const [searchResult, setSearchResult] = useState<{ entries: SearchHit[]; truncated: boolean } | null>(null);
  const [sortKey, setSortKey] = useState<'name' | 'size' | 'mod_time'>('name');
  const [sortDir, setSortDir] = useState<'asc' | 'desc'>('asc');
  const [showHidden, setShowHidden] = useState(true);
  const [limit, setLimit] = useState(200);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [clipboard, setClipboard] = useState<{ mode: 'copy' | 'cut'; dir: string; names: string[] } | null>(null);
  const [dropTarget, setDropTarget] = useState<string | null>(null);
  const [externalDrag, setExternalDrag] = useState(false);
  const [usage, setUsage] = useState<DiskUsage | null>(null);
  const [usageTick, setUsageTick] = useState(0);
  const [imagePreview, setImagePreview] = useState<{ name: string; path: string; url: string } | null>(null);
  const [editorLoading, setEditorLoading] = useState(false);
  const [tabs, setTabs] = useState<FileEditorTab[]>([]);
  const [activeTab, setActiveTab] = useState<string | null>(null);
  const [savingIds, setSavingIds] = useState<Set<string>>(new Set());
  const [jobs, setJobs] = useState<ActiveJob[]>([]);
  const [uploadQueue, setUploadQueue] = useState<UploadItem[]>([]);
  const [showUploads, setShowUploads] = useState(false);
  const [report, setReport] = useState<{ title: string; items: ReportItem[] } | null>(null);
  const [ctxMenu, setCtxMenu] = useState<{ x: number; y: number; name: string } | null>(null);

  const fileInput = useRef<HTMLInputElement | null>(null);
  const folderInput = useRef<HTMLInputElement | null>(null);
  const imageUrls = useRef<string[]>([]);
  const mountedRef = useRef(true);
  const dirRef = useRef(dir);
  const tabsRef = useRef(tabs);
  const uploadControllers = useRef<Map<string, AbortController>>(new Map());
  const startingUploads = useRef<Set<string>>(new Set());
  const dragPayload = useRef<{ dir: string; names: string[] } | null>(null);
  const dragDepth = useRef(0);
  dirRef.current = dir;
  tabsRef.current = tabs;

  const load = useCallback(async (target: string) => {
    setLoading(true);
    setError('');
    try {
      const rows = await listFiles(instanceId, target);
      if (!mountedRef.current) return;
      setEntries(rows);
      setSelected(new Set());
      setUsageTick((t) => t + 1);
    } catch (e) {
      if (!mountedRef.current) return;
      setError(errText(e, 'Failed to list files'));
      setEntries([]);
    } finally {
      if (mountedRef.current) setLoading(false);
    }
  }, [instanceId]);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      imageUrls.current.forEach((u) => URL.revokeObjectURL(u));
      uploadControllers.current.forEach((c) => c.abort());
    };
  }, []);

  useEffect(() => { void load(dir); }, [dir, load]);

  // Config arrives with the instance snapshot; if the root moved while the
  // page was mounted, snap back inside the new subtree.
  useEffect(() => {
    if (lockedRoot !== '' && !withinFilesRoot(dirRef.current)) {
      setDir(lockedRoot);
    }
  }, [lockedRoot, withinFilesRoot]);

  useEffect(() => {
    let alive = true;
    fetchDiskUsage(instanceId, dir)
      .then((u) => { if (alive) setUsage(u); })
      .catch((e) => { if (alive) setUsage({ supported: false, reason: errText(e, 'usage unavailable') }); });
    return () => { alive = false; };
  }, [dir, instanceId, usageTick]);

  useEffect(() => {
    const q = query.trim();
    if (!canSearch || q.length < 2) {
      setSearchResult(null);
      setSearching(false);
      return;
    }
    let alive = true;
    setSearching(true);
    const timer = window.setTimeout(async () => {
      try {
        const res = await searchFiles(instanceId, dir, q);
        if (alive) setSearchResult(res);
      } catch (e) {
        if (alive) { setSearchResult(null); toast(errText(e, 'Search failed'), 'error'); }
      } finally {
        if (alive) setSearching(false);
      }
    }, 320);
    return () => { alive = false; window.clearTimeout(timer); };
  }, [query, dir, instanceId, canSearch]);

  // A live policy update (instance snapshot refresh) must also lock any open
  // editor tabs; the backend rejects saves regardless.
  useEffect(() => {
    if (canWrite) return;
    setTabs((prev) => (prev.some((t) => !t.readOnly) ? prev.map((t) => (t.readOnly ? t : { ...t, readOnly: true })) : prev));
  }, [canWrite]);

  useEffect(() => {
    if (!ctxMenu) return;
    const close = () => setCtxMenu(null);
    window.addEventListener('click', close);
    window.addEventListener('scroll', close, true);
    return () => {
      window.removeEventListener('click', close);
      window.removeEventListener('scroll', close, true);
    };
  }, [ctxMenu]);

  const navigate = (target: string) => {
    const next = target || '/';
    setQuery('');
    setSearchResult(null);
    setSelected(new Set());
    setLimit(200);
    setDir(withinFilesRoot(next) ? next : filesFloor);
  };

  const visibleEntries = useMemo(() => {
    const rows = entries.filter((e) => showHidden || !e.name.startsWith('.'));
    rows.sort((a, b) => {
      if (a.is_dir !== b.is_dir) return a.is_dir ? -1 : 1;
      let r = 0;
      if (sortKey === 'size') r = a.size - b.size;
      else if (sortKey === 'mod_time') r = a.mod_time - b.mod_time;
      else r = a.name.localeCompare(b.name, undefined, { sensitivity: 'base', numeric: true });
      return sortDir === 'asc' ? r : -r;
    });
    return rows;
  }, [entries, showHidden, sortKey, sortDir]);

  const shownEntries = useMemo(() => visibleEntries.slice(0, limit), [visibleEntries, limit]);
  const selectedEntries = useMemo(() => entries.filter((e) => selected.has(e.name)), [entries, selected]);

  const crumbs = useMemo(() => {
    const dirParts = normalizeLocalPath(dir).split('/').filter(Boolean);
    const rows: Array<{ label: string; path: string }> = [];
    let start = 0;
    if (lockedRoot !== '') {
      // Locked: the first crumb is the root itself — nothing above it is
      // reachable (and the backend rejects paths outside it).
      const rootParts = lockedRoot.split('/').filter(Boolean);
      start = rootParts.length;
      rows.push({ label: rootParts[rootParts.length - 1] || lockedRoot, path: lockedRoot });
    } else {
      rows.push({ label: '/', path: '/' });
    }
    for (let i = start; i < dirParts.length; i++) {
      rows.push({ label: dirParts[i], path: `/${dirParts.slice(0, i + 1).join('/')}` });
    }
    return rows;
  }, [dir, lockedRoot]);

  const toggleSort = (key: 'name' | 'size' | 'mod_time') => {
    if (sortKey === key) setSortDir((d) => (d === 'asc' ? 'desc' : 'asc'));
    else { setSortKey(key); setSortDir('asc'); }
  };

  const toggleSelected = (name: string) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(name)) next.delete(name);
      else next.add(name);
      return next;
    });
  };

  const allVisibleSelected = shownEntries.length > 0 && shownEntries.every((e) => selected.has(e.name));
  const toggleSelectAll = () => {
    setSelected((prev) => {
      if (allVisibleSelected) {
        const next = new Set(prev);
        for (const e of shownEntries) next.delete(e.name);
        return next;
      }
      const next = new Set(prev);
      for (const e of shownEntries) next.add(e.name);
      return next;
    });
  };

  const openEditorTab = useCallback(async (path: string, name: string, size: number, modTime: number) => {
    const existing = tabsRef.current.find((t) => t.id === path);
    if (existing) { setActiveTab(existing.id); return; }
    setEditorLoading(true);
    try {
      const content = await readFileForEditor(instanceId, path, size);
      const tab: FileEditorTab = {
        id: path,
        path,
        name,
        language: languageForFile(name),
        content,
        savedContent: content,
        readOnly: !canWrite || filesPolicyBlockReason(policy, path) !== null,
        modTime,
      };
      setTabs((prev) => (prev.some((t) => t.id === path) ? prev : [...prev, tab]));
      setActiveTab(path);
    } catch (e) {
      toast(errText(e, 'Failed to open file'), 'error');
    } finally {
      setEditorLoading(false);
    }
  }, [instanceId, canWrite, policy]);

  const openEntry = async (entry: FileEntry, path = joinPath(dir, entry.name)) => {
    if (entry.is_dir) { navigate(path); return; }
    const kind = classifyEntry(entry);
    if (kind === 'image') {
      setEditorLoading(true);
      try {
        const blob = await fetchFileBlob(instanceId, path);
        const url = URL.createObjectURL(blob);
        imageUrls.current.push(url);
        setImagePreview({ name: entry.name, path, url });
      } catch (e) {
        toast(errText(e, 'Failed to open image'), 'error');
      } finally {
        setEditorLoading(false);
      }
      return;
    }
    if (entry.size > MAX_EDITOR_BYTES || kind === 'archive') {
      if (!canDownload) { toast('Downloads are disabled for this Files page', 'error'); return; }
      try {
        await downloadPath(instanceId, path, false);
      } catch (e) {
        toast(errText(e, 'Download failed'), 'error');
      }
      return;
    }
    if (kind === 'text' || kind === 'code' || kind === 'binary' || languageForFile(entry.name) !== 'plaintext') {
      await openEditorTab(path, entry.name, entry.size, entry.mod_time);
      return;
    }
    if (!canDownload) { toast('Downloads are disabled for this Files page', 'error'); return; }
    try {
      await downloadPath(instanceId, path, false);
    } catch (e) {
      toast(errText(e, 'Download failed'), 'error');
    }
  };

  const closeTab = async (id: string) => {
    const tab = tabsRef.current.find((t) => t.id === id);
    if (tab && tab.content !== tab.savedContent) {
      const ok = await confirm({ title: 'Discard unsaved changes?', message: `${tab.name} has unsaved edits.`, confirmLabel: 'Discard', tone: 'danger' });
      if (!ok) return;
    }
    const remaining = tabsRef.current.filter((t) => t.id !== id);
    setTabs(remaining);
    setActiveTab((current) => {
      if (current !== id) return current;
      const idx = tabsRef.current.findIndex((t) => t.id === id);
      return remaining[Math.min(idx, remaining.length - 1)]?.id ?? null;
    });
  };

  const closeAllTabs = async () => {
    if (tabsRef.current.some((t) => t.content !== t.savedContent)) {
      const ok = await confirm({ title: 'Discard unsaved changes?', message: 'One or more files have unsaved edits.', confirmLabel: 'Discard', tone: 'danger' });
      if (!ok) return;
    }
    setTabs([]);
    setActiveTab(null);
  };

  const saveTab = useCallback(async (id: string) => {
    if (!canWrite) { toast('Editing is disabled for this Files page', 'error'); return; }
    const tab = tabsRef.current.find((t) => t.id === id);
    if (!tab || tab.readOnly || tab.content === tab.savedContent) return;
    const blocked = filesPolicyBlockReason(policy, tab.path);
    if (blocked) { toast(blocked, 'error'); return; }
    setSavingIds((prev) => new Set(prev).add(id));
    const contentToSave = tab.content;
    let modTime = tab.modTime;
    try {
      const st = await statPath(instanceId, tab.path);
      if (tab.modTime && st.mod_time && st.mod_time !== tab.modTime) {
        const ok = await confirm({
          title: 'File changed on disk',
          message: `${tab.name} was modified outside the editor since you opened it. Overwrite those changes?`,
          confirmLabel: 'Overwrite',
          tone: 'danger',
        });
        if (!ok) return;
      }
      await writeFile(instanceId, tab.path, contentToSave);
      modTime = st.mod_time || modTime;
      setTabs((prev) => prev.map((t) => (t.id === id ? { ...t, savedContent: contentToSave, modTime } : t)));
      toast(`${tab.name} saved`, 'success');
      void load(dirRef.current);
    } catch (e) {
      toast(errText(e, 'Failed to save file'), 'error');
    } finally {
      setSavingIds((prev) => {
        const next = new Set(prev);
        next.delete(id);
        return next;
      });
    }
  }, [confirm, instanceId, canWrite, policy]);

  const reloadTab = async (id: string) => {
    const tab = tabsRef.current.find((t) => t.id === id);
    if (!tab) return;
    if (tab.content !== tab.savedContent) {
      const ok = await confirm({ title: 'Discard local edits?', message: `Reload ${tab.name} from disk?`, confirmLabel: 'Reload', tone: 'danger' });
      if (!ok) return;
    }
    setEditorLoading(true);
    try {
      const st = await statPath(instanceId, tab.path);
      const content = await readFileForEditor(instanceId, tab.path, st.size);
      setTabs((prev) => prev.map((t) => (t.id === id ? { ...t, content, savedContent: content, modTime: st.mod_time || t.modTime } : t)));
      toast(`${tab.name} reloaded`, 'success');
    } catch (e) {
      toast(errText(e, 'Failed to reload file'), 'error');
    } finally {
      setEditorLoading(false);
    }
  };

  const onEditorChange = (id: string, value: string) => {
    setTabs((prev) => prev.map((t) => (t.id === id ? (t.content === value ? t : { ...t, content: value }) : t)));
  };

  const enqueueUploads = useCallback(async (incoming: Array<{ file: File; rel: string }>, baseDir: string) => {
    if (incoming.length === 0) return;
    if (!canUpload) { toast('Uploads are disabled for this Files page', 'error'); return; }
    const accepted: Array<{ file: File; rel: string }> = [];
    const blocked: string[] = [];
    for (const item of incoming) {
      const target = joinPath(baseDir, cleanRelPath(item.rel) || item.file.name);
      if (filesPolicyBlockReason(policy, target)) blocked.push(basename(target));
      else accepted.push(item);
    }
    if (blocked.length > 0) {
      toast(`Blocked by policy: ${blocked.slice(0, 3).join(', ')}${blocked.length > 3 ? ` +${blocked.length - 3} more` : ''}`, 'error');
    }
    if (accepted.length === 0) return;
    const existing = new Set((baseDir === dirRef.current ? entries : []).map((e) => e.name));
    const topNames = accepted.map((i) => basename(cleanRelPath(i.rel)));
    const collisions = topNames.filter((n) => existing.has(n));
    let overwrite = false;
    if (collisions.length > 0) {
      overwrite = await confirm({
        title: 'Replace existing files?',
        message: `${collisions.length} file(s) already exist in ${baseDir}. Overwrite them? Choose Cancel to keep both (auto-renamed).`,
        confirmLabel: 'Overwrite',
        tone: 'danger',
      });
    }
    const used = new Set(existing);
    const items: UploadItem[] = accepted.map(({ file, rel }, index) => {
      const cleanRel = cleanRelPath(rel) || file.name;
      const parentRel = cleanRel.includes('/') ? cleanRel.slice(0, cleanRel.lastIndexOf('/') + 1) : '';
      let name = basename(cleanRel);
      if (!overwrite && existing.has(name) && parentRel === '') {
        name = uniqueName(name, used);
      }
      used.add(name);
      return {
        id: `${Date.now()}-${index}-${Math.random().toString(36).slice(2, 8)}`,
        file,
        target: joinPath(baseDir, `${parentRel}${name}`),
        baseDir,
        status: 'queued',
        loaded: 0,
        total: file.size,
        speed: 0,
      };
    });
    setUploadQueue((prev) => [...prev, ...items]);
    setShowUploads(true);
  }, [confirm, entries, canUpload, policy]);

  const startUploads = useCallback((incoming: File[] | FileList | null) => {
    if (!incoming) return;
    void (async () => {
      const files = Array.from(incoming).map((file) => ({ file, rel: (file as any).webkitRelativePath || file.name }));
      await enqueueUploads(files, dirRef.current);
    })();
    if (fileInput.current) fileInput.current.value = '';
    if (folderInput.current) folderInput.current.value = '';
  }, [enqueueUploads]);

  const runUpload = useCallback((item: UploadItem) => {
    if (!canUpload) {
      setUploadQueue((prev) => prev.map((i) => (i.id === item.id ? { ...i, status: 'error', error: 'Uploads are disabled by policy' } : i)));
      return;
    }
    const blockedReason = filesPolicyBlockReason(policy, item.target);
    if (blockedReason) {
      setUploadQueue((prev) => prev.map((i) => (i.id === item.id ? { ...i, status: 'error', error: blockedReason } : i)));
      return;
    }
    if (startingUploads.current.has(item.id) || uploadControllers.current.has(item.id)) return;
    startingUploads.current.add(item.id);
    const controller = new AbortController();
    uploadControllers.current.set(item.id, controller);
    const started = performance.now();
    setUploadQueue((prev) => prev.map((i) => (i.id === item.id ? { ...i, status: 'uploading', error: undefined } : i)));
    void (async () => {
      try {
        const parent = dirname(item.target);
        if (parent !== '/') await makeDir(instanceId, parent).catch(() => undefined);
        await uploadFile(instanceId, item.target, item.file, (p: UploadProgress) => {
          const elapsed = Math.max(0.001, (performance.now() - started) / 1000);
          setUploadQueue((prev) => prev.map((i) => (i.id === item.id ? { ...i, loaded: p.loaded, total: p.total || i.file.size, speed: p.loaded / elapsed } : i)));
        }, controller.signal);
        setUploadQueue((prev) => prev.map((i) => (i.id === item.id ? { ...i, status: 'done', loaded: i.file.size, total: i.file.size } : i)));
        if (item.baseDir === dirRef.current) void load(dirRef.current);
      } catch (e) {
        if (isAbortError(e) || controller.signal.aborted) {
          setUploadQueue((prev) => prev.map((i) => (i.id === item.id ? { ...i, status: 'cancelled' } : i)));
        } else {
          setUploadQueue((prev) => prev.map((i) => (i.id === item.id ? { ...i, status: 'error', error: errText(e, 'upload failed') } : i)));
        }
      } finally {
        uploadControllers.current.delete(item.id);
        startingUploads.current.delete(item.id);
      }
    })();
  }, [instanceId, load, canUpload, policy]);

  useEffect(() => {
    const running = uploadQueue.filter((i) => i.status === 'uploading').length;
    const capacity = 3 - running;
    if (capacity <= 0) return;
    const next = uploadQueue.filter((i) => i.status === 'queued').slice(0, capacity);
    for (const item of next) runUpload(item);
  }, [uploadQueue, runUpload]);

  const cancelUpload = (id: string) => {
    uploadControllers.current.get(id)?.abort();
    setUploadQueue((prev) => prev.map((i) => (i.id === id ? (i.status === 'uploading' ? i : { ...i, status: 'cancelled' }) : i)));
  };

  const retryUpload = (id: string) => {
    setUploadQueue((prev) => prev.map((i) => (i.id === id ? { ...i, status: 'queued', loaded: 0, speed: 0, error: undefined } : i)));
  };

  const removeUpload = (id: string) => {
    uploadControllers.current.get(id)?.abort();
    setUploadQueue((prev) => prev.filter((i) => i.id !== id));
  };

  const cancelAllUploads = () => {
    uploadControllers.current.forEach((c) => c.abort());
    setUploadQueue((prev) => prev.map((i) => (i.status === 'uploading' || i.status === 'queued' ? { ...i, status: 'cancelled' } : i)));
  };

  const askCreate = (folder: boolean) => {
    if (folder ? !canMkdir : !canWrite) {
      toast(folder ? 'Creating folders is disabled for this Files page' : 'Creating files is disabled for this Files page', 'error');
      return;
    }
    setPrompt({
      title: folder ? 'New folder' : 'New file',
      label: 'Name',
      initial: '',
      placeholder: folder ? 'my-folder' : 'notes.txt',
      actionLabel: 'Create',
      validate: (v) => entryNameError(v) || filesPolicyBlockReason(policy, joinPath(dir, v)) || '',
      onSubmit: async (name) => {
        const path = joinPath(dir, name);
        if (folder) await makeDir(instanceId, path);
        else await writeFile(instanceId, path, '');
        toast(folder ? 'Folder created' : 'File created', 'success');
        await load(dir);
      },
    });
  };

  const askRename = (entry: FileEntry) => {
    if (!canRename) { toast('Renaming is disabled for this Files page', 'error'); return; }
    setPrompt({
      title: 'Rename',
      label: 'New name',
      initial: entry.name,
      actionLabel: 'Rename',
      validate: (v) => entryNameError(v) || filesPolicyBlockReason(policy, joinPath(dir, v)) || '',
      onSubmit: async (name) => {
        if (name === entry.name) return;
        await renamePath(instanceId, joinPath(dir, entry.name), joinPath(dir, name));
        toast('Renamed', 'success');
        await load(dir);
      },
    });
  };

  const askCopy = (entry: FileEntry) => {
    if (!canCopy) { toast('Copying is disabled for this Files page', 'error'); return; }
    setPrompt({
      title: 'Copy to',
      label: 'Destination path',
      initial: `${dir === '/' ? '' : dir}/${entry.name.replace(/(\.[^./]+)?$/, ' (copy)$1')}`,
      actionLabel: 'Copy',
      validate: (v) => (v.startsWith('/') ? filesPolicyBlockReason(policy, v) || '' : 'Use an absolute path'),
      onSubmit: async (to) => {
        await copyPath(instanceId, joinPath(dir, entry.name), to);
        toast('Copied', 'success');
        await load(dir);
      },
    });
  };

  const askChmod = (entry: FileEntry) => {
    if (!canChmod) { toast('Changing permissions is disabled for this Files page', 'error'); return; }
    setPrompt({
      title: 'Permissions',
      label: 'Mode (octal)',
      initial: entry.mode || '644',
      placeholder: '755',
      actionLabel: 'Apply',
      validate: (v) => (/^[0-7]{3,4}$/.test(v) ? '' : 'Use 3 or 4 octal digits'),
      onSubmit: async (mode) => {
        await chmodPath(instanceId, joinPath(dir, entry.name), mode);
        toast('Permissions updated', 'success');
        await load(dir);
      },
    });
  };

  const remove = async (entry: FileEntry) => {
    if (!canDelete) { toast('Deleting is disabled for this Files page', 'error'); return; }
    const ok = await confirm({
      title: `Delete ${entry.is_dir ? 'folder' : 'file'}?`,
      message: `${entry.name}${entry.is_dir ? ' and everything inside it' : ''} will be permanently deleted.`,
      confirmLabel: 'Delete',
      tone: 'danger',
    });
    if (!ok) return;
    try {
      await deletePath(instanceId, joinPath(dir, entry.name));
      toast('Deleted', 'success');
      await load(dir);
    } catch (e) {
      toast(errText(e, 'Delete failed'), 'error');
    }
  };

  const pollJob = useCallback(async (jobId: string, label: string, targetDir: string) => {
    let delay = 600;
    for (;;) {
      await sleep(delay);
      delay = Math.min(2500, Math.round(delay * 1.35));
      if (!mountedRef.current) return;
      let job: FileJob;
      try {
        job = await getFileJob(instanceId, jobId);
      } catch (e) {
        setJobs((prev) => prev.map((j) => (j.id === jobId ? { ...j, state: 'error', error: errText(e, 'status check failed') } : j)));
        toast(`${label}: ${errText(e, 'status check failed')}`, 'error');
        return;
      }
      setJobs((prev) => prev.map((j) => (j.id === jobId ? { ...j, ...job, label, targetDir } : j)));
      if (job.state === 'running') continue;
      if (job.state === 'done') toast(`${label} complete`, 'success');
      else if (job.state === 'cancelled') toast(`${label} cancelled`, 'info');
      else toast(`${label} failed: ${job.error || 'unknown error'}`, 'error');
      if (targetDir === dirRef.current) void load(dirRef.current);
      return;
    }
  }, [instanceId, load]);

  const startArchive = async (names: string[], destName: string) => {
    if (!canArchive) { toast('Archiving is disabled for this Files page', 'error'); return; }
    const blocked = filesPolicyBlockReason(policy, joinPath(dir, destName));
    if (blocked) { toast(blocked, 'error'); return; }
    try {
      const job = await startArchiveJob(instanceId, dir, names, joinPath(dir, destName));
      setJobs((prev) => [...prev, { ...job, label: `Archive ${destName}`, targetDir: dir }]);
      void pollJob(job.id, `Archive ${destName}`, dir);
    } catch (e) {
      toast(errText(e, 'Failed to start archive'), 'error');
    }
  };

  const extract = async (entry: FileEntry) => {
    if (!canExtract) { toast('Extracting is disabled for this Files page', 'error'); return; }
    try {
      const path = joinPath(dir, entry.name);
      const job = await startExtractJob(instanceId, path);
      setJobs((prev) => [...prev, { ...job, label: `Extract ${entry.name}`, targetDir: dir }]);
      void pollJob(job.id, `Extract ${entry.name}`, dir);
    } catch (e) {
      toast(errText(e, 'Extract failed'), 'error');
    }
  };

  const archiveFolder = () => {
    if (!canArchive) { toast('Archiving is disabled for this Files page', 'error'); return; }
    setPrompt({
      title: 'Archive current folder',
      label: 'Archive name',
      initial: `${basename(dir) === '' || basename(dir) === '/' ? 'archive' : basename(dir)}.tar.gz`,
      actionLabel: 'Archive',
      validate: (v) => (/\.(zip|tar\.gz)$/i.test(v) ? filesPolicyBlockReason(policy, joinPath(dir, v)) || '' : 'Name must end with .zip or .tar.gz'),
      onSubmit: async (name) => { await startArchive([], name); },
    });
  };

  const askUploadUrl = () => {
    if (!canUrlUpload) { toast('Upload from URL is disabled for this Files page', 'error'); return; }
    setPrompt({
      title: 'Upload from URL',
      label: 'Remote URL',
      initial: '',
      placeholder: 'https://example.com/file.zip',
      actionLabel: 'Download',
      validate: (v) => {
        if (!/^https?:\/\//i.test(v)) return 'Enter an http(s) URL';
        try {
          const name = decodeURIComponent(new URL(v).pathname.split('/').filter(Boolean).pop() || '');
          if (name) return filesPolicyBlockReason(policy, joinPath(dir, name)) || '';
        } catch { /* URL validation above already rejects malformed input */ }
        return '';
      },
      onSubmit: async (url) => {
        await uploadFromUrl(instanceId, dir, url);
        toast('Downloaded to current folder', 'success');
        await load(dir);
      },
    });
  };

  const downloadEntry = async (entry: FileEntry) => {
    if (!canDownload) { toast('Downloads are disabled for this Files page', 'error'); return; }
    try {
      await downloadPath(instanceId, joinPath(dir, entry.name), entry.is_dir);
    } catch (e) {
      toast(errText(e, 'Download failed'), 'error');
    }
  };

  const copyText = async (text: string, label: string) => {
    try {
      await navigator.clipboard.writeText(text);
      toast(`${label} copied`, 'success');
    } catch {
      try {
        const ta = document.createElement('textarea');
        ta.value = text;
        document.body.appendChild(ta);
        ta.select();
        document.execCommand('copy');
        ta.remove();
        toast(`${label} copied`, 'success');
      } catch {
        toast('Clipboard unavailable', 'error');
      }
    }
  };

  const copyContents = async (entry: FileEntry) => {
    const path = joinPath(dir, entry.name);
    try {
      if (entry.size > MAX_EDITOR_BYTES) { toast('File is too large to copy as text', 'error'); return; }
      const text = await readFileText(instanceId, path);
      await copyText(text, 'Contents');
    } catch (e) {
      toast(errText(e, 'Copy failed'), 'error');
    }
  };

  const setInternalClipboard = (mode: 'copy' | 'cut', names: string[]) => {
    if (names.length === 0) return;
    if (mode === 'cut' ? !canRename : !canCopy) {
      toast(mode === 'cut' ? 'Cutting is disabled for this Files page' : 'Copying is disabled for this Files page', 'error');
      return;
    }
    setClipboard({ mode, dir, names });
    toast(`${names.length} item${names.length === 1 ? '' : 's'} ${mode === 'cut' ? 'cut' : 'copied'} — use Paste`, 'info');
  };

  const moveEntries = async (sourceDir: string, names: string[], destDir: string) => {
    if (sourceDir === destDir) return;
    if (!canRename) { toast('Moving is disabled for this Files page', 'error'); return; }
    const valid = names.filter((name) => {
      const source = joinPath(sourceDir, name);
      return !(destDir === source || destDir.startsWith(`${source}/`));
    });
    if (valid.length !== names.length) toast('Cannot move a folder into itself', 'error');
    const blocked = valid.filter((name) => filesPolicyBlockReason(policy, joinPath(destDir, name)));
    if (blocked.length > 0) {
      toast(`Blocked by policy: ${blocked.slice(0, 3).join(', ')}${blocked.length > 3 ? ` +${blocked.length - 3} more` : ''}`, 'error');
      return;
    }
    if (valid.length === 0) return;
    const results = await Promise.allSettled(valid.map((name) => renamePath(instanceId, joinPath(sourceDir, name), joinPath(destDir, name))));
    const reportItems: ReportItem[] = results.map((r, i) => ({
      name: valid[i],
      ok: r.status === 'fulfilled',
      message: r.status === 'rejected' ? errText(r.reason, 'move failed') : undefined,
    }));
    const failures = reportItems.filter((r) => !r.ok);
    if (failures.length) setReport({ title: `Move to ${destDir}`, items: reportItems });
    else toast(`Moved ${valid.length} item${valid.length === 1 ? '' : 's'} to ${destDir}`, 'success');
    await load(dirRef.current);
  };

  const pasteClipboardTo = async (destDir: string) => {
    if (!clipboard) return;
    if (clipboard.mode === 'cut' ? !canRename : !canCopy) {
      toast(clipboard.mode === 'cut' ? 'Moving is disabled for this Files page' : 'Copying is disabled for this Files page', 'error');
      return;
    }
    const names = clipboard.names.filter((name) => {
      const source = joinPath(clipboard.dir, name);
      if (source === joinPath(destDir, name)) return false;
      return !(destDir === source || destDir.startsWith(`${source}/`));
    });
    if (names.length === 0) {
      if (clipboard.mode === 'cut' && clipboard.dir === destDir) setClipboard(null);
      toast('Nothing to paste here', 'info');
      return;
    }
    const blocked = names.filter((name) => filesPolicyBlockReason(policy, joinPath(destDir, name)));
    if (blocked.length > 0) {
      toast(`Blocked by policy: ${blocked.slice(0, 3).join(', ')}${blocked.length > 3 ? ` +${blocked.length - 3} more` : ''}`, 'error');
      return;
    }
    const results = await Promise.allSettled(names.map((name) => {
      const from = joinPath(clipboard.dir, name);
      const to = joinPath(destDir, name);
      return clipboard.mode === 'cut' ? renamePath(instanceId, from, to) : copyPath(instanceId, from, to);
    }));
    const reportItems: ReportItem[] = results.map((r, i) => ({
      name: names[i],
      ok: r.status === 'fulfilled',
      message: r.status === 'rejected' ? errText(r.reason, 'paste failed') : undefined,
    }));
    const failures = reportItems.filter((r) => !r.ok);
    if (failures.length) setReport({ title: `Paste into ${destDir}`, items: reportItems });
    else toast(`Pasted ${names.length} item${names.length === 1 ? '' : 's'} into ${destDir}`, 'success');
    if (clipboard.mode === 'cut' && failures.length === 0) setClipboard(null);
    await load(dirRef.current);
  };

  const pasteClipboard = () => pasteClipboardTo(dir);

  const bulkDelete = async () => {
    if (selectedEntries.length === 0) return;
    if (!canDelete) { toast('Deleting is disabled for this Files page', 'error'); return; }
    const ok = await confirm({
      title: `Delete ${selectedEntries.length} item${selectedEntries.length === 1 ? '' : 's'}?`,
      message: 'Everything selected will be permanently deleted.',
      confirmLabel: 'Delete',
      tone: 'danger',
    });
    if (!ok) return;
    const items = await runLimited(selectedEntries.map((e) => e.name), 4, async (name) => {
      await deletePath(instanceId, joinPath(dir, name));
    });
    const failures = items.filter((i) => !i.ok);
    if (failures.length) setReport({ title: 'Delete', items });
    else toast(`Deleted ${items.length} item${items.length === 1 ? '' : 's'}`, 'success');
    await load(dir);
  };

  const bulkChmod = () => {
    if (selectedEntries.length === 0) return;
    if (!canChmod) { toast('Changing permissions is disabled for this Files page', 'error'); return; }
    setPrompt({
      title: `Permissions for ${selectedEntries.length} item(s)`,
      label: 'Mode (octal)',
      initial: '644',
      placeholder: '755',
      actionLabel: 'Apply',
      validate: (v) => (/^[0-7]{3,4}$/.test(v) ? '' : 'Use 3 or 4 octal digits'),
      onSubmit: async (mode) => {
        const items = await runLimited(selectedEntries.map((e) => e.name), 4, async (name) => {
          await chmodPath(instanceId, joinPath(dir, name), mode);
        });
        const failures = items.filter((i) => !i.ok);
        if (failures.length) setReport({ title: 'Permissions', items });
        else toast('Permissions updated', 'success');
        await load(dir);
      },
    });
  };

  const bulkArchive = () => {
    if (selectedEntries.length === 0) return;
    if (!canArchive) { toast('Archiving is disabled for this Files page', 'error'); return; }
    setPrompt({
      title: `Archive ${selectedEntries.length} item(s)`,
      label: 'Archive name',
      initial: `${basename(dir) || 'archive'}.tar.gz`,
      actionLabel: 'Archive',
      validate: (v) => (/\.(zip|tar\.gz)$/i.test(v) ? filesPolicyBlockReason(policy, joinPath(dir, v)) || '' : 'Name must end with .zip or .tar.gz'),
      onSubmit: async (name) => { await startArchive(selectedEntries.map((e) => e.name), name); },
    });
  };

  const bulkCopyMove = (mode: 'copy' | 'move') => {
    if (selectedEntries.length === 0) return;
    if (mode === 'move' ? !canRename : !canCopy) {
      toast(mode === 'move' ? 'Moving is disabled for this Files page' : 'Copying is disabled for this Files page', 'error');
      return;
    }
    setPrompt({
      title: mode === 'move' ? 'Move selected items to' : 'Copy selected items to',
      label: 'Destination folder',
      initial: dir,
      actionLabel: mode === 'move' ? 'Move' : 'Copy',
      validate: (v) => (v.startsWith('/') ? '' : 'Use an absolute path'),
      onSubmit: async (dest) => {
        const blocked = selectedEntries.filter((e) => filesPolicyBlockReason(policy, joinPath(dest, e.name)));
        if (blocked.length > 0) {
          throw new Error(`Blocked by policy: ${blocked.slice(0, 3).map((e) => e.name).join(', ')}${blocked.length > 3 ? ` +${blocked.length - 3} more` : ''}`);
        }
        const items = await runLimited(selectedEntries.map((e) => e.name), 4, async (name) => {
          const from = joinPath(dir, name);
          const to = joinPath(dest, name);
          if (mode === 'move') await renamePath(instanceId, from, to);
          else await copyPath(instanceId, from, to);
        });
        const failures = items.filter((i) => !i.ok);
        if (failures.length) setReport({ title: mode === 'move' ? 'Move' : 'Copy', items });
        else toast(`${mode === 'move' ? 'Moved' : 'Copied'} ${items.length} item${items.length === 1 ? '' : 's'}`, 'success');
        await load(dir);
      },
    });
  };

  const bulkDownload = async () => {
    if (!canDownload) { toast('Downloads are disabled for this Files page', 'error'); return; }
    const items: ReportItem[] = [];
    for (const entry of selectedEntries) {
      try {
        await downloadPath(instanceId, joinPath(dir, entry.name), entry.is_dir);
        items.push({ name: entry.name, ok: true });
        await sleep(250);
      } catch (e) {
        items.push({ name: entry.name, ok: false, message: errText(e, 'download failed') });
      }
    }
    const failures = items.filter((i) => !i.ok);
    if (failures.length) setReport({ title: 'Download', items });
    else toast(`Started ${items.length} download${items.length === 1 ? '' : 's'}`, 'success');
  };

  const onRowDragStart = (e: React.DragEvent, entry: FileEntry) => {
    const names = selected.has(entry.name) ? selectedEntries.map((x) => x.name) : [entry.name];
    const payload = { dir, names };
    dragPayload.current = payload;
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData('application/x-ks-files', JSON.stringify(payload));
    e.dataTransfer.setData('text/plain', joinPath(dir, entry.name));
  };

  const onDirDrop = async (e: React.DragEvent, destDir: string) => {
    e.preventDefault();
    e.stopPropagation();
    setDropTarget(null);
    const internal = e.dataTransfer.getData('application/x-ks-files');
    if (internal) {
      try {
        const payload = JSON.parse(internal) as { dir: string; names: string[] };
        dragPayload.current = null;
        await moveEntries(payload.dir, payload.names, destDir);
      } catch {
        toast('Move failed: invalid drag payload', 'error');
      }
      return;
    }
    if (!canUpload) { toast('Uploads are disabled for this Files page', 'error'); return; }
    const files = await filesFromDrop(e.dataTransfer);
    if (files.length > 0) await enqueueUploads(files, destDir);
  };

  const onExternalDragEnter = (e: React.DragEvent) => {
    if (!canUpload || !e.dataTransfer.types.includes('Files')) return;
    dragDepth.current += 1;
    setExternalDrag(true);
  };

  const onExternalDragLeave = () => {
    dragDepth.current = Math.max(0, dragDepth.current - 1);
    if (dragDepth.current === 0) setExternalDrag(false);
  };

  const onContainerDrop = async (e: React.DragEvent) => {
    e.preventDefault();
    dragDepth.current = 0;
    setExternalDrag(false);
    setDropTarget(null);
    if (e.dataTransfer.getData('application/x-ks-files')) {
      const payload = dragPayload.current;
      dragPayload.current = null;
      if (payload) await moveEntries(payload.dir, payload.names, dir);
      return;
    }
    if (!canUpload) { toast('Uploads are disabled for this Files page', 'error'); return; }
    const files = await filesFromDrop(e.dataTransfer);
    if (files.length > 0) await enqueueUploads(files, dir);
  };

  const usageTotal = usage?.quota_bytes || usage?.total_bytes || 0;
  const usageUsed = usage?.used_bytes || 0;
  const usagePct = usageTotal > 0 ? Math.min(100, Math.round((usageUsed / usageTotal) * 100)) : 0;

  const searchActive = query.trim().length >= 2;

  return (
    <div
      className="ks-card ks-form-card relative rounded-xl overflow-hidden"
      onDragEnter={onExternalDragEnter}
      onDragLeave={onExternalDragLeave}
      onDragOver={(e) => { if (e.dataTransfer.types.includes('Files') || e.dataTransfer.types.includes('application/x-ks-files')) e.preventDefault(); }}
      onDrop={onContainerDrop}
    >
      <div className="flex flex-wrap items-center gap-2 border-b border-white/10 px-3 py-2.5">
        <button
          type="button"
          className={iconButton}
          onClick={() => navigate(dirname(dir))}
          disabled={normalizeLocalPath(dir) === filesFloor}
          title={lockedRoot !== '' ? `Up one level (locked to ${lockedRoot})` : 'Up one level'}
          aria-label="Up one level"
        >
          {icon(<><path d="m12 19-7-7 7-7" /><path d="M19 12H5" /></>)}
        </button>
        {lockedRoot !== '' && (
          <span
            className="inline-flex items-center gap-1 rounded border border-amber-400/30 bg-amber-500/10 px-1.5 py-0.5 text-[10px] font-medium text-amber-200"
            title={`Root locked to ${lockedRoot}`}
          >
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-3 w-3" aria-hidden="true">
              <rect x="3" y="11" width="18" height="10" rx="2" />
              <path d="M7 11V7a5 5 0 0 1 10 0v4" />
            </svg>
            root
          </span>
        )}
        <div
          className="flex min-w-0 flex-1 items-center gap-1 overflow-x-auto text-xs text-gray-400"
          onDragOver={(e) => { if (e.dataTransfer.types.includes('application/x-ks-files')) e.preventDefault(); }}
          onDrop={(e) => void onDirDrop(e, dir)}
        >
          {crumbs.map((c, i) => (
            <React.Fragment key={c.path}>
              {i > 0 && <span className="text-gray-700">/</span>}
              <button
                type="button"
                onClick={() => navigate(c.path)}
                onDragOver={(e) => { if (e.dataTransfer.types.includes('application/x-ks-files')) { e.preventDefault(); e.stopPropagation(); setDropTarget(c.path); } }}
                onDragLeave={() => setDropTarget((t) => (t === c.path ? null : t))}
                onDrop={(e) => void onDirDrop(e, c.path)}
                className={`shrink-0 rounded px-1.5 py-1 hover:bg-white/10 hover:text-white ${i === crumbs.length - 1 ? 'text-white' : ''} ${dropTarget === c.path ? 'bg-sky-500/20 ring-1 ring-sky-400/40' : ''}`}
              >
                {c.label}
              </button>
            </React.Fragment>
          ))}
        </div>
        <label className="flex items-center gap-1.5 text-[11px] text-gray-500" title="Show dotfiles">
          <input type="checkbox" checked={showHidden} onChange={(e) => setShowHidden(e.target.checked)} className="h-3 w-3 accent-sky-500" />
          Hidden
        </label>
        <button type="button" className={button} onClick={() => load(dir)} disabled={loading}>
          {icon(<><path d="M3 12a9 9 0 1 0 3-6.7L3 8" /><path d="M3 3v5h5" /></>)}
          <span className="hidden sm:inline">Refresh</span>
        </button>
      </div>

      <div className="flex flex-wrap items-center gap-2 border-b border-white/10 px-3 py-2">
        {canSearch && (
          <div className="relative min-w-[180px] flex-1">
            <span className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-gray-500">{icon(<><circle cx="11" cy="11" r="7" /><line x1="21" y1="21" x2="16.65" y2="16.65" /></>)}</span>
            <input
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search this folder…"
              className="w-full rounded-lg border border-white/10 bg-black/20 py-1.5 pl-8 pr-3 text-xs text-white outline-none placeholder:text-gray-600 focus:border-sky-400/50"
            />
            {query && (
              <button type="button" onClick={() => setQuery('')} className="absolute right-1.5 top-1/2 -translate-y-1/2 rounded p-1 text-gray-500 hover:text-white" aria-label="Clear search">
                {icon(<><line x1="18" y1="6" x2="6" y2="18" /><line x1="6" y1="6" x2="18" y2="18" /></>)}
              </button>
            )}
          </div>
        )}
        {canWrite && <button type="button" className={button} onClick={() => askCreate(false)}>{icon(<><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z" /><polyline points="14 2 14 8 20 8" /><line x1="12" y1="18" x2="12" y2="12" /><line x1="9" y1="15" x2="15" y2="15" /></>)} <span className="hidden sm:inline">New file</span></button>}
        {canMkdir && <button type="button" className={button} onClick={() => askCreate(true)}>{icon(<><path d="M4 20h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.93a2 2 0 0 1-1.66-.9l-.82-1.2A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13c0 1.1.9 2 2 2Z" /><line x1="12" y1="10" x2="12" y2="16" /><line x1="9" y1="13" x2="15" y2="13" /></>)} <span className="hidden sm:inline">New folder</span></button>}
        {canUpload && <button type="button" className={button} onClick={() => fileInput.current?.click()}>{icon(<><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" /><polyline points="17 8 12 3 7 8" /><line x1="12" y1="3" x2="12" y2="15" /></>)} <span className="hidden sm:inline">Upload</span></button>}
        {canUpload && <button type="button" className={button} onClick={() => folderInput.current?.click()} title="Upload a folder">{icon(<><path d="M4 20h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.93a2 2 0 0 1-1.66-.9l-.82-1.2A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13c0 1.1.9 2 2 2Z" /><polyline points="12 11 12 17" /><polyline points="9 14 12 11 15 14" /></>)} <span className="hidden md:inline">Folder</span></button>}
        {canUrlUpload && <button type="button" className={button} onClick={askUploadUrl}>{icon(<><path d="M10 13a5 5 0 0 0 7.07 0l3-3a5 5 0 0 0-7.07-7.07l-1.5 1.5" /><path d="M14 11a5 5 0 0 0-7.07 0l-3 3a5 5 0 0 0 7.07 7.07l1.5-1.5" /></>)} <span className="hidden md:inline">From URL</span></button>}
        {canArchive && dir !== '/' && <button type="button" className={button} onClick={archiveFolder}>{icon(<><rect x="3" y="3" width="18" height="18" rx="2" /><line x1="12" y1="3" x2="12" y2="9" /><line x1="10" y1="6" x2="14" y2="6" /></>)} <span className="hidden md:inline">Archive</span></button>}
        {clipboard && (clipboard.mode === 'cut' ? canRename : canCopy) && (
          <button type="button" className={button} onClick={() => void pasteClipboard()} title={`Paste ${clipboard.names.length} item(s) from ${clipboard.dir}`}>
            {icon(<><rect x="9" y="9" width="13" height="13" rx="2" /><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1" /></>)} Paste ({clipboard.names.length})
          </button>
        )}
        <input ref={fileInput} type="file" multiple className="hidden" onChange={(e) => startUploads(e.target.files)} />
        <input ref={folderInput} type="file" multiple className="hidden" {...({ webkitdirectory: '', directory: '' } as any)} onChange={(e) => startUploads(e.target.files)} />
      </div>
      {policy.readOnly && (
        <div className="flex items-center gap-2 border-b border-amber-400/20 bg-amber-500/[0.08] px-3 py-1.5 text-[11px] text-amber-200">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-3.5 w-3.5" aria-hidden="true">
            <rect x="3" y="11" width="18" height="10" rx="2" />
            <path d="M7 11V7a5 5 0 0 1 10 0v4" />
          </svg>
          Read-only mode — uploads, edits, renames, copies, archives and deletes are disabled. Browsing and previews stay available.
        </div>
      )}

      {selected.size > 0 && (
        <div className="flex flex-wrap items-center gap-1.5 border-b border-sky-400/20 bg-sky-500/[0.08] px-3 py-1.5 text-[11px] text-sky-100">
          <span className="mr-1 font-semibold">{selected.size} selected</span>
          {canDownload && <button type="button" className={button} onClick={() => void bulkDownload()}>Download</button>}
          {canCopy && <button type="button" className={button} onClick={() => bulkCopyMove('copy')}>Copy to…</button>}
          {canRename && <button type="button" className={button} onClick={() => bulkCopyMove('move')}>Move to…</button>}
          {canArchive && <button type="button" className={button} onClick={() => bulkArchive()}>Archive</button>}
          {canChmod && <button type="button" className={button} onClick={bulkChmod}>Permissions</button>}
          {canCopy && <button type="button" className={button} onClick={() => setInternalClipboard('copy', selectedEntries.map((e) => e.name))}>Copy</button>}
          {canRename && <button type="button" className={button} onClick={() => setInternalClipboard('cut', selectedEntries.map((e) => e.name))}>Cut</button>}
          {canDelete && <button type="button" className={`${button} hover:text-red-200`} onClick={() => void bulkDelete()}>Delete</button>}
          <button type="button" className={`${button} ml-auto`} onClick={() => setSelected(new Set())}>Clear</button>
        </div>
      )}

      {(jobs.length > 0 || (uploadQueue.length > 0 && showUploads)) && (
        <div className="space-y-2 border-b border-white/10 bg-black/20 px-3 py-2">
          {jobs.map((job) => {
            const pct = job.total > 0 ? Math.min(100, Math.round((job.processed / job.total) * 100)) : 0;
            const active = job.state === 'running';
            return (
              <div key={job.id} className="rounded-lg border border-white/10 bg-white/[0.03] px-2.5 py-1.5">
                <div className="flex items-center gap-2 text-[11px]">
                  <span className="truncate text-gray-200">{job.label}</span>
                  <span className="ml-auto shrink-0 text-gray-500">
                    {job.state === 'running' ? (job.indeterminate ? `${job.processed} files · ${formatBytes(job.bytes)}` : `${pct}%`) : job.state}
                  </span>
                  {active && <button type="button" className={iconButton} onClick={() => void cancelFileJob(instanceId, job.id)} title="Cancel">✕</button>}
                  {!active && <button type="button" className={iconButton} onClick={() => setJobs((prev) => prev.filter((j) => j.id !== job.id))} title="Dismiss">✕</button>}
                </div>
                <div className="mt-1 h-1 overflow-hidden rounded bg-white/10">
                  <div className={`h-full ${job.state === 'error' ? 'bg-red-400/70' : job.state === 'cancelled' ? 'bg-gray-400/50' : 'bg-sky-400/80'} ${job.indeterminate && active ? 'animate-pulse' : ''}`} style={{ width: job.indeterminate && active ? '100%' : `${job.state === 'done' ? 100 : pct}%` }} />
                </div>
                {job.error && <div className="mt-1 text-[10px] text-red-300">{job.error}</div>}
              </div>
            );
          })}
          {uploadQueue.length > 0 && showUploads && (
            <div className="rounded-lg border border-white/10 bg-white/[0.03]">
              <div className="flex items-center gap-2 border-b border-white/10 px-2.5 py-1.5 text-[11px]">
                <span className="font-medium text-gray-200">Uploads</span>
                <span className="text-gray-500">
                  {uploadQueue.filter((i) => i.status === 'done').length}/{uploadQueue.length} done
                  {uploadQueue.some((i) => i.status === 'error') ? ` · ${uploadQueue.filter((i) => i.status === 'error').length} failed` : ''}
                </span>
                <button type="button" className={`${button} ml-auto`} onClick={cancelAllUploads}>Cancel all</button>
                <button type="button" className={button} onClick={() => setUploadQueue((prev) => prev.filter((i) => i.status === 'uploading' || i.status === 'queued'))}>Clear done</button>
                <button type="button" className={iconButton} onClick={() => setShowUploads(false)} title="Hide uploads">✕</button>
              </div>
              <div className="max-h-52 overflow-y-auto">
                {uploadQueue.map((item) => {
                  const pct = item.total > 0 ? Math.min(100, Math.round((item.loaded / item.total) * 100)) : 0;
                  return (
                    <div key={item.id} className="flex items-center gap-2 border-b border-white/[0.04] px-2.5 py-1.5 text-[11px] last:border-0">
                      <div className="min-w-0 flex-1">
                        <div className="flex items-center gap-2">
                          <span className="truncate text-gray-200" title={item.target}>{basename(item.target)}</span>
                          <span className="shrink-0 text-gray-500">
                            {item.status === 'uploading' ? `${pct}% · ${formatBytes(item.loaded)}/${formatBytes(item.total)}${item.speed > 0 ? ` · ${formatBytes(item.speed)}/s` : ''}` : item.status}
                          </span>
                        </div>
                        <div className="mt-0.5 h-1 overflow-hidden rounded bg-white/10">
                          <div className={`h-full ${item.status === 'error' ? 'bg-red-400/70' : item.status === 'done' ? 'bg-emerald-400/70' : item.status === 'cancelled' ? 'bg-gray-400/50' : 'bg-sky-400/80'}`} style={{ width: item.status === 'done' ? '100%' : `${pct}%` }} />
                        </div>
                        {item.error && <div className="text-[10px] text-red-300">{item.error}</div>}
                      </div>
                      {(item.status === 'uploading' || item.status === 'queued') && (
                        <button type="button" className={iconButton} onClick={() => cancelUpload(item.id)} title="Cancel">✕</button>
                      )}
                      {(item.status === 'error' || item.status === 'cancelled') && (
                        <button type="button" className={button} onClick={() => retryUpload(item.id)}>Retry</button>
                      )}
                      {item.status !== 'uploading' && <button type="button" className={iconButton} onClick={() => removeUpload(item.id)} title="Remove">✕</button>}
                    </div>
                  );
                })}
              </div>
            </div>
          )}
        </div>
      )}

      <div className="relative">
        {externalDrag && (
          <div className="pointer-events-none absolute inset-0 z-10 flex items-center justify-center rounded-lg border-2 border-dashed border-sky-400/60 bg-sky-500/10 text-xs font-medium text-sky-100">
            Drop files or folders to upload
          </div>
        )}
        {searchActive && (
          <div className="border-b border-white/10 bg-black/20">
            <div className="flex items-center justify-between px-3 py-1.5 text-[11px] text-gray-500">
              <span>{searching ? 'Searching…' : `${searchResult?.entries.length ?? 0} result${(searchResult?.entries.length ?? 0) === 1 ? '' : 's'}`}</span>
              {searchResult?.truncated && <span className="text-amber-300">limited results</span>}
            </div>
            <div className="max-h-56 overflow-y-auto">
              {(searchResult?.entries ?? []).map((hit) => {
                const kind = classifyEntry({ name: hit.name, is_dir: hit.is_dir });
                const hitPath = joinPath(dir, hit.path);
                return (
                  <button
                    key={hit.path}
                    type="button"
                    onClick={() => {
                      if (hit.is_dir) navigate(hitPath);
                      else void openEntry({ name: hit.name, size: hit.size, mode: '', is_dir: false, mod_time: hit.mod_time }, hitPath);
                    }}
                    className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs text-gray-300 hover:bg-white/[0.06]"
                  >
                    <FileGlyph kind={kind} />
                    <span className="truncate">{hit.path}</span>
                    {!hit.is_dir && <span className="ml-auto shrink-0 text-[10px] text-gray-500">{formatBytes(hit.size)}</span>}
                  </button>
                );
              })}
              {!searching && searchResult && searchResult.entries.length === 0 && <p className="px-3 py-3 text-xs text-gray-500">No matches.</p>}
            </div>
          </div>
        )}

        {loading ? (
          <div className="space-y-2 p-4">
            {Array.from({ length: 6 }).map((_, i) => <div key={i} className="h-8 animate-pulse rounded bg-white/[0.05]" />)}
          </div>
        ) : error ? (
          <div className="p-8 text-center">
            <p className="text-sm text-red-300">{error}</p>
            <button type="button" className={`${button} mt-3`} onClick={() => load(dir)}>Retry</button>
          </div>
        ) : visibleEntries.length === 0 ? (
          <div className="p-10 text-center text-sm text-gray-500">This folder is empty.</div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[680px] text-left text-xs">
              <thead>
                <tr className="border-b border-white/10 text-[10px] uppercase tracking-wide text-gray-500">
                  <th className="w-8 px-2 py-2"><input type="checkbox" checked={allVisibleSelected} onChange={toggleSelectAll} aria-label="Select all" className="h-3 w-3 accent-sky-500" /></th>
                  {([['name', 'Name'], ['size', 'Size'], ['mod_time', 'Modified']] as const).map(([key, label]) => (
                    <th key={key} className={`px-3 py-2 font-medium ${key === 'mod_time' ? 'hidden md:table-cell' : ''}`}>
                      <button type="button" onClick={() => toggleSort(key)} className="inline-flex items-center gap-1 hover:text-white">
                        {label}{sortKey === key ? (sortDir === 'asc' ? ' ▲' : ' ▼') : ''}
                      </button>
                    </th>
                  ))}
                  <th className="hidden px-3 py-2 font-medium lg:table-cell">Mode</th>
                  <th className="px-3 py-2 text-right font-medium">Actions</th>
                </tr>
              </thead>
              <tbody>
                {shownEntries.map((entry) => {
                  const kind = classifyEntry(entry);
                  const isArchive = kind === 'archive';
                  const isSelected = selected.has(entry.name);
                  return (
                    <tr
                      key={entry.name}
                      draggable={canRename}
                      onDragStart={(e) => onRowDragStart(e, entry)}
                      onDragEnd={() => { setDropTarget(null); dragPayload.current = null; }}
                      onContextMenu={(e) => {
                        e.preventDefault();
                        if (!selected.has(entry.name)) setSelected(new Set([entry.name]));
                        setCtxMenu({ x: Math.min(e.clientX, window.innerWidth - 230), y: Math.min(e.clientY, window.innerHeight - 330), name: entry.name });
                      }}
                      onDragOver={(e) => {
                        if (!entry.is_dir) return;
                        if (e.dataTransfer.types.includes('application/x-ks-files') || e.dataTransfer.types.includes('Files')) {
                          e.preventDefault();
                          e.stopPropagation();
                          setDropTarget(entry.name);
                        }
                      }}
                      onDragLeave={() => setDropTarget((t) => (t === entry.name ? null : t))}
                      onDrop={(e) => { if (entry.is_dir) void onDirDrop(e, joinPath(dir, entry.name)); }}
                      className={`group border-b border-white/[0.04] last:border-0 hover:bg-white/[0.04] ${isSelected ? 'bg-sky-500/[0.08]' : ''} ${dropTarget === entry.name ? 'ring-1 ring-inset ring-sky-400/60' : ''}`}
                    >
                      <td className="px-2 py-1.5"><input type="checkbox" checked={isSelected} onChange={() => toggleSelected(entry.name)} aria-label={`Select ${entry.name}`} className="h-3 w-3 accent-sky-500" /></td>
                      <td className="max-w-[360px] px-3 py-1.5">
                        <button type="button" onClick={() => openEntry(entry)} className="flex min-w-0 items-center gap-2 text-left text-gray-200 hover:text-white" title={entry.name}>
                          <FileGlyph kind={kind} />
                          <span className="truncate">{entry.name}</span>
                        </button>
                      </td>
                      <td className="whitespace-nowrap px-3 py-1.5 tabular-nums text-gray-500">{entry.is_dir ? '—' : formatBytes(entry.size)}</td>
                      <td className="hidden whitespace-nowrap px-3 py-1.5 text-gray-500 md:table-cell">{fmtDate(entry.mod_time)}</td>
                      <td className="hidden px-3 py-1.5 font-mono text-[11px] text-gray-500 lg:table-cell">{entry.mode || '—'}</td>
                      <td className="whitespace-nowrap px-3 py-1.5">
                        <div className="flex items-center justify-end gap-0.5 opacity-70 transition group-hover:opacity-100">
                          {isArchive && canExtract && (
                            <button type="button" className={iconButton} onClick={() => void extract(entry)} title="Extract archive" aria-label="Extract archive">
                              {icon(<><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" /><polyline points="7 10 12 15 17 10" /><line x1="12" y1="15" x2="12" y2="3" /></>)}
                            </button>
                          )}
                          {canDownload && (
                            <button type="button" className={iconButton} onClick={() => void downloadEntry(entry)} title="Download" aria-label="Download">
                              {icon(<><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" /><polyline points="7 10 12 15 17 10" /><line x1="12" y1="15" x2="12" y2="3" /></>)}
                            </button>
                          )}
                          {canRename && (
                            <button type="button" className={iconButton} onClick={() => askRename(entry)} title="Rename" aria-label="Rename">
                              {icon(<><path d="M12 20h9" /><path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4Z" /></>)}
                            </button>
                          )}
                          {canChmod && (
                            <button type="button" className={iconButton} onClick={() => askChmod(entry)} title="Permissions" aria-label="Permissions">
                              {icon(<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z" />)}
                            </button>
                          )}
                          {canDelete && (
                            <button type="button" className={`${iconButton} hover:text-red-300`} onClick={() => void remove(entry)} title="Delete" aria-label="Delete">
                              {icon(<><path d="M3 6h18" /><path d="M8 6V4h8v2" /><path d="M19 6l-1 14H6L5 6" /></>)}
                            </button>
                          )}
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
            {visibleEntries.length > shownEntries.length && (
              <div className="border-t border-white/10 p-2 text-center">
                <button type="button" className={button} onClick={() => setLimit((n) => n + 200)}>
                  Show {Math.min(200, visibleEntries.length - shownEntries.length)} more ({shownEntries.length}/{visibleEntries.length})
                </button>
              </div>
            )}
          </div>
        )}
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 border-t border-white/10 px-3 py-2 text-[11px] text-gray-500">
        <span>
          {selected.size > 0 ? `${selected.size} selected · ` : ''}
          {visibleEntries.length} item{visibleEntries.length === 1 ? '' : 's'}{dir !== '/' ? ` in ${dir}` : ''}
          {uploadQueue.some((i) => i.status === 'uploading') ? ' · uploading…' : ''}
        </span>
        {usage?.supported && usageTotal > 0 ? (
          <span className="flex min-w-[180px] items-center gap-2" title={usage.mount ? `Mounted at ${usage.mount}` : undefined}>
            <span className="h-1.5 w-24 overflow-hidden rounded-full bg-white/10">
              <span className={`block h-full ${usagePct > 90 ? 'bg-red-400/80' : usagePct > 75 ? 'bg-amber-400/80' : 'bg-emerald-400/70'}`} style={{ width: `${usagePct}%` }} />
            </span>
            <span>{formatBytes(usageUsed)} / {formatBytes(usageTotal)} used · {formatBytes(usage.free_bytes || 0)} free</span>
          </span>
        ) : usage && !usage.supported ? (
          <span title={usage.reason}>Disk usage unavailable</span>
        ) : (
          <span>Click a text file to edit · images preview · drag to move</span>
        )}
      </div>

      {editorLoading && <div className="pointer-events-none absolute inset-x-0 top-0 h-0.5 animate-pulse bg-sky-400/70" />}
      {prompt && <PromptModal state={prompt} onClose={() => setPrompt(null)} />}
      {report && <ReportModal title={report.title} items={report.items} onClose={() => setReport(null)} />}
      {imagePreview && <ImageModal name={imagePreview.name} path={imagePreview.path} url={imagePreview.url} onClose={() => setImagePreview(null)} />}

      {ctxMenu && (() => {
        const entry = entries.find((e) => e.name === ctxMenu.name);
        if (!entry) return null;
        const item = (label: string, fn: () => void, danger = false) => (
          <button type="button" onClick={() => { setCtxMenu(null); fn(); }} className={`block w-full px-3 py-1.5 text-left text-[11px] hover:bg-white/10 ${danger ? 'text-red-300' : 'text-gray-300'}`}>{label}</button>
        );
        return (
          <div className="fixed z-[95] w-56 overflow-hidden rounded-lg border border-white/10 bg-neutral-900 py-1 shadow-2xl" style={{ left: ctxMenu.x, top: ctxMenu.y }} onClick={(e) => e.stopPropagation()}>
            {item(entry.is_dir ? 'Open folder' : 'Open', () => void openEntry(entry))}
            {canDownload && item('Download', () => void downloadEntry(entry))}
            {canRename && item('Rename…', () => askRename(entry))}
            {canCopy && item('Copy', () => setInternalClipboard('copy', selected.has(entry.name) ? selectedEntries.map((e) => e.name) : [entry.name]))}
            {canRename && item('Cut', () => setInternalClipboard('cut', selected.has(entry.name) ? selectedEntries.map((e) => e.name) : [entry.name]))}
            {clipboard && (clipboard.mode === 'cut' ? canRename : canCopy) && item(`Paste into ${entry.is_dir ? entry.name : dir}`, () => {
              void pasteClipboardTo(entry.is_dir ? joinPath(dir, entry.name) : dir);
            })}
            {item('Copy path', () => void copyText(joinPath(dir, entry.name), 'Path'))}
            {!entry.is_dir && item('Copy contents', () => void copyContents(entry))}
            {!entry.is_dir && canArchive && item('Archive…', () => {
              setPrompt({
                title: `Archive ${entry.name}`,
                label: 'Archive name',
                initial: `${entry.name}.tar.gz`,
                actionLabel: 'Archive',
                validate: (v) => (/\.(zip|tar\.gz)$/i.test(v) ? filesPolicyBlockReason(policy, joinPath(dir, v)) || '' : 'Name must end with .zip or .tar.gz'),
                onSubmit: async (name) => { await startArchive([entry.name], name); },
              });
            })}
            {canChmod && item('Permissions…', () => askChmod(entry))}
            {canDelete && item('Delete', () => void remove(entry), true)}
          </div>
        );
      })()}

      {tabs.length > 0 && (
        <Suspense fallback={<div className="fixed inset-0 z-[80] flex items-center justify-center bg-black/70 text-sm text-gray-300">Loading editor…</div>}>
          <FileCodeEditor
            scope={String(instanceId)}
            tabs={tabs}
            activeId={activeTab}
            saving={savingIds.size > 0}
            onActivate={setActiveTab}
            onClose={(id) => void closeTab(id)}
            onChange={onEditorChange}
            onSave={(id) => void saveTab(id)}
            onReload={(id) => void reloadTab(id)}
            onDownload={(tab) => {
              if (!canDownload) { toast('Downloads are disabled for this Files page', 'error'); return; }
              void downloadPath(instanceId, tab.path, false).catch((e) => toast(errText(e, 'Download failed'), 'error'));
            }}
            onToggleReadOnly={(id, readOnly) => {
              if (canWrite === false && readOnly === false) { toast('Editing is disabled for this Files page', 'error'); return; }
              setTabs((prev) => prev.map((t) => (t.id === id ? { ...t, readOnly } : t)));
            }}
            onLanguageChange={(id, language) => setTabs((prev) => prev.map((t) => (t.id === id ? { ...t, language } : t)))}
            onCloseAll={() => void closeAllTabs()}
            onToast={toast}
          />
        </Suspense>
      )}
    </div>
  );
};

export default InstanceFiles;
