import React, { Suspense, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  MAX_EDITOR_BYTES,
  downloadPath,
  formatBytes,
  normalizeLocalPath,
  readFileForEditor,
  statPath,
  writeFile,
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

const button =
  'inline-flex items-center justify-center gap-1.5 rounded-lg border border-white/10 bg-white/[0.04] px-2.5 py-1.5 text-xs font-medium text-gray-300 transition hover:bg-white/10 hover:text-white disabled:cursor-not-allowed disabled:opacity-40';

const icon = (path: React.ReactNode) => (
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-3.5 w-3.5" aria-hidden="true">
    {path}
  </svg>
);

export interface InstanceFileEditProps {
  instanceId: number;
  /** Absolute path of the file to edit, decoded from the URL. */
  filePath: string;
  /** URL of the Files listing (alias-aware) used by Back/Close. */
  filesBasePath: string;
  filesRoot?: string;
  filesRootLock?: boolean;
  filesPolicy?: FilesPagePolicy;
}

const InstanceFileEdit: React.FC<InstanceFileEditProps> = ({
  instanceId,
  filePath,
  filesBasePath,
  filesRoot,
  filesRootLock,
  filesPolicy,
}) => {
  const confirm = useConfirm();
  const navigate = useNavigate();
  const policy = filesPolicy ?? DEFAULT_FILES_PAGE_POLICY;
  const canWrite = !policy.readOnly && policy.allowWrite;

  const target = useMemo(() => normalizeLocalPath(filePath), [filePath]);
  const rootDir = filesRoot ? normalizeLocalPath(filesRoot) : '';
  const lockedRoot = filesRootLock && rootDir !== '' && rootDir !== '/' ? rootDir : '';
  const outsideRoot = lockedRoot !== '' && target !== lockedRoot && !target.startsWith(`${lockedRoot}/`);
  const blockedReason = useMemo(() => filesPolicyBlockReason(policy, target), [policy, target]);
  const backHref = `${filesBasePath}?dir=${encodeURIComponent(dirname(target))}`;

  const [tab, setTab] = useState<FileEditorTab | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [saving, setSaving] = useState(false);
  const tabRef = useRef(tab);
  tabRef.current = tab;

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      if (outsideRoot) {
        throw new Error(`This file is outside this instance's Files root (${lockedRoot}).`);
      }
      const st = await statPath(instanceId, target);
      if (st.is_dir) throw new Error('This path is a folder, not a file.');
      const content = await readFileForEditor(instanceId, target, st.size);
      const name = basename(target);
      setTab({
        id: target,
        path: target,
        name,
        language: languageForFile(name),
        content,
        savedContent: content,
        readOnly: !canWrite || blockedReason !== null,
        modTime: st.mod_time,
      });
    } catch (e) {
      setTab(null);
      setError(errText(e, 'Failed to open file'));
    } finally {
      setLoading(false);
    }
  }, [blockedReason, canWrite, instanceId, lockedRoot, outsideRoot, target]);

  useEffect(() => {
    void load();
  }, [load]);

  const back = useCallback(async () => {
    const current = tabRef.current;
    if (current && current.content !== current.savedContent) {
      const ok = await confirm({
        title: 'Discard unsaved changes?',
        message: `${current.name} has unsaved edits.`,
        confirmLabel: 'Discard',
        tone: 'danger',
      });
      if (!ok) return;
    }
    navigate(backHref);
  }, [backHref, confirm, navigate]);

  const save = useCallback(async () => {
    const current = tabRef.current;
    if (!current || !canWrite || current.readOnly || current.content === current.savedContent) return;
    const blocked = filesPolicyBlockReason(policy, current.path);
    if (blocked) {
      toast(blocked, 'error');
      return;
    }
    setSaving(true);
    const contentToSave = current.content;
    let modTime = current.modTime;
    try {
      const st = await statPath(instanceId, current.path);
      if (current.modTime && st.mod_time && st.mod_time !== current.modTime) {
        const ok = await confirm({
          title: 'File changed on disk',
          message: `${current.name} was modified outside the editor since you opened it. Overwrite those changes?`,
          confirmLabel: 'Overwrite',
          tone: 'danger',
        });
        if (!ok) return;
      }
      await writeFile(instanceId, current.path, contentToSave);
      modTime = st.mod_time || modTime;
      setTab((prev) => (prev ? { ...prev, savedContent: contentToSave, modTime } : prev));
      toast(`${current.name} saved`, 'success');
    } catch (e) {
      toast(errText(e, 'Failed to save file'), 'error');
    } finally {
      setSaving(false);
    }
  }, [confirm, instanceId, canWrite, policy]);

  const reload = useCallback(async () => {
    const current = tabRef.current;
    if (!current) return;
    if (current.content !== current.savedContent) {
      const ok = await confirm({
        title: 'Discard local edits?',
        message: `Reload ${current.name} from disk?`,
        confirmLabel: 'Reload',
        tone: 'danger',
      });
      if (!ok) return;
    }
    try {
      const st = await statPath(instanceId, current.path);
      const content = await readFileForEditor(instanceId, current.path, st.size);
      setTab((prev) => (prev ? { ...prev, content, savedContent: content, modTime: st.mod_time || prev.modTime } : prev));
      toast(`${current.name} reloaded`, 'success');
    } catch (e) {
      toast(errText(e, 'Failed to reload file'), 'error');
    }
  }, [confirm, instanceId]);

  const toggleReadOnly = (id: string, readOnly: boolean) => {
    if (!readOnly && (!canWrite || blockedReason)) {
      toast(blockedReason || 'Editing is disabled for this Files page', 'error');
      return;
    }
    setTab((prev) => (prev && prev.id === id ? { ...prev, readOnly } : prev));
  };

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <button type="button" className={button} onClick={() => void back()}>
          {icon(<><path d="m12 19-7-7 7-7" /><path d="M19 12H5" /></>)}
          Back to Files
        </button>
        <div className="min-w-0 flex-1">
          <div className="truncate text-sm font-medium text-white">{basename(target)}</div>
          <div className="truncate text-[11px] text-gray-500">{target}</div>
        </div>
      </div>

      {policy.readOnly && (
        <div className="rounded-lg border border-amber-400/20 bg-amber-500/[0.08] px-3 py-1.5 text-[11px] text-amber-200">
          Read-only mode — saving is disabled for this Files page.
        </div>
      )}
      {blockedReason && (
        <div className="rounded-lg border border-red-400/20 bg-red-500/[0.08] px-3 py-1.5 text-[11px] text-red-200">
          {blockedReason}
        </div>
      )}

      {loading ? (
        <div className="ks-card ks-form-card rounded-xl flex items-center gap-4 animate-pulse">
          <div className="w-9 h-9 rounded-lg bg-neutral-800 shrink-0" />
          <div className="h-5 w-1/3 bg-neutral-800 rounded" />
        </div>
      ) : error ? (
        <div className="ks-card ks-form-card rounded-xl text-center text-gray-400">
          <p className="text-sm text-red-300">{error}</p>
          <div className="mt-3 flex flex-wrap items-center justify-center gap-2">
            <button type="button" className={button} onClick={() => void load()}>Retry</button>
            <button type="button" className={button} onClick={() => void back()}>Back to Files</button>
            {policy.allowDownload && (
              <button
                type="button"
                className={button}
                onClick={() => void downloadPath(instanceId, target, false).catch((e) => toast(errText(e, 'Download failed'), 'error'))}
              >
                {icon(<><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" /><polyline points="7 10 12 15 17 10" /><line x1="12" y1="15" x2="12" y2="3" /></>)}
                Download ({formatBytes(MAX_EDITOR_BYTES)} limit)
              </button>
            )}
          </div>
        </div>
      ) : tab ? (
        <Suspense fallback={<div className="ks-card ks-form-card rounded-xl py-16 text-center text-sm text-gray-400">Loading editor…</div>}>
          <FileCodeEditor
            variant="page"
            scope={String(instanceId)}
            tabs={[tab]}
            activeId={tab.id}
            saving={saving}
            onActivate={() => undefined}
            onClose={() => void back()}
            onChange={(id, value) => setTab((prev) => (prev && prev.id === id ? { ...prev, content: value } : prev))}
            onSave={() => void save()}
            onReload={() => void reload()}
            onDownload={(current) => {
              if (!policy.allowDownload) {
                toast('Downloads are disabled for this Files page', 'error');
                return;
              }
              void downloadPath(instanceId, current.path, false).catch((e) => toast(errText(e, 'Download failed'), 'error'));
            }}
            onToggleReadOnly={toggleReadOnly}
            onLanguageChange={(id, language) => setTab((prev) => (prev && prev.id === id ? { ...prev, language } : prev))}
            onCloseAll={() => void back()}
            onToast={toast}
          />
        </Suspense>
      ) : null}
    </div>
  );
};

export default InstanceFileEdit;
