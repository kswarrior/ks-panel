// Offline Monaco editor for the built-in Files page. One editor + one model
// per open tab preserves undo history and cursor state across file switches.
// Workers are bundled by Vite (?worker), same-origin, no CDN/CSP exception.
import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import * as monaco from 'monaco-editor/esm/vs/editor/editor.api';
import 'monaco-editor/esm/vs/editor/editor.all';
import 'monaco-editor/esm/vs/language/json/monaco.contribution';
import 'monaco-editor/esm/vs/basic-languages/javascript/javascript.contribution';
import 'monaco-editor/esm/vs/basic-languages/typescript/typescript.contribution';
import 'monaco-editor/esm/vs/basic-languages/html/html.contribution';
import 'monaco-editor/esm/vs/basic-languages/css/css.contribution';
import 'monaco-editor/esm/vs/basic-languages/scss/scss.contribution';
import 'monaco-editor/esm/vs/basic-languages/less/less.contribution';
import 'monaco-editor/esm/vs/basic-languages/yaml/yaml.contribution';
import 'monaco-editor/esm/vs/basic-languages/markdown/markdown.contribution';
import 'monaco-editor/esm/vs/basic-languages/xml/xml.contribution';
import 'monaco-editor/esm/vs/basic-languages/go/go.contribution';
import 'monaco-editor/esm/vs/basic-languages/rust/rust.contribution';
import 'monaco-editor/esm/vs/basic-languages/java/java.contribution';
import 'monaco-editor/esm/vs/basic-languages/python/python.contribution';
import 'monaco-editor/esm/vs/basic-languages/php/php.contribution';
import 'monaco-editor/esm/vs/basic-languages/shell/shell.contribution';
import 'monaco-editor/esm/vs/basic-languages/sql/sql.contribution';
import 'monaco-editor/esm/vs/basic-languages/ini/ini.contribution';
import 'monaco-editor/esm/vs/basic-languages/dockerfile/dockerfile.contribution';
import 'monaco-editor/esm/vs/basic-languages/cpp/cpp.contribution';
import 'monaco-editor/esm/vs/basic-languages/csharp/csharp.contribution';
import 'monaco-editor/esm/vs/basic-languages/kotlin/kotlin.contribution';
import 'monaco-editor/esm/vs/basic-languages/lua/lua.contribution';
import 'monaco-editor/esm/vs/basic-languages/ruby/ruby.contribution';
import editorWorker from 'monaco-editor/esm/vs/editor/editor.worker?worker';
import jsonWorker from 'monaco-editor/esm/vs/language/json/json.worker?worker';
import { EDITOR_LANGUAGES } from '@/features/instances/lib/fileLanguages';

let monacoReady = false;
function installMonacoOnce(): void {
  if (monacoReady) return;
  monacoReady = true;
  (self as unknown as { MonacoEnvironment: { getWorker: (_: unknown, label: string) => Worker } }).MonacoEnvironment = {
    getWorker(_: unknown, label: string) {
      if (label === 'json') return new jsonWorker();
      return new editorWorker();
    },
  };
  monaco.editor.defineTheme('ks-files-dark', {
    base: 'vs-dark',
    inherit: true,
    rules: [],
    colors: {
      'editor.background': '#090b0f',
      'editor.lineHighlightBackground': '#ffffff0d',
      'editorLineNumber.foreground': '#4b5563',
      'editorLineNumber.activeForeground': '#9ca3af',
    },
  });
  registerKeyValueLanguage('properties', ['.properties', '.props'], ['#', '!', ';']);
  registerKeyValueLanguage('toml', ['.toml'], ['#']);
  registerNginxLanguage();
}

// Properties/TOML share a simple #-comment key=value monarch grammar. Both
// are registered explicitly because monaco 0.52 ships no contribution for
// them (INI is close but does not highlight TOML tables/dotted keys).
function registerKeyValueLanguage(id: string, extensions: string[], comments: string[]): void {
  if (monaco.languages.getLanguages().some((l) => l.id === id)) return;
  monaco.languages.register({ id, extensions });
  const commentPattern = new RegExp(`[${comments.map((c) => `\\${c}`).join('')}].*$`);
  monaco.languages.setMonarchTokensProvider(id, {
    tokenizer: {
      root: [
        [commentPattern, 'comment'],
        [/^\s*\[[^\]]+\]/, 'type'],
        [/[A-Za-z0-9_.-]+(?=\s*=)/, 'key'],
        [/=/, 'operator'],
        [/"(?:[^"\\]|\\.)*"/, 'string'],
        [/'(?:[^'\\]|\\.)*'/, 'string'],
        [/\b(?:true|false)\b/, 'keyword'],
        [/-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/, 'number'],
      ],
    },
  });
}

function registerNginxLanguage(): void {
  if (monaco.languages.getLanguages().some((l) => l.id === 'nginx')) return;
  monaco.languages.register({ id: 'nginx', extensions: ['.nginx'], filenames: ['nginx.conf'] });
  monaco.languages.setMonarchTokensProvider('nginx', {
    tokenizer: {
      root: [
        [/#.*$/, 'comment'],
        [/\$[A-Za-z0-9_]+/, 'variable'],
        [/"(?:[^"\\]|\\.)*"/, 'string'],
        [/'[^']*'/, 'string'],
        [/[{};]/, 'delimiter'],
        [/\b(?:server|location|upstream|events|http|stream|map|if|return|proxy_pass|listen|root|index|include|ssl_certificate|ssl_certificate_key|add_header|try_files|rewrite|set|deny|allow)\b/, 'keyword'],
        [/\b\d+(?:\.\d+)?[kmgKMG]?\b/, 'number'],
        [/[A-Za-z_][A-Za-z0-9_.-]*/, 'attribute.name'],
      ],
    },
  });
}

export interface FileEditorTab {
  id: string;
  path: string;
  name: string;
  language: string;
  content: string;
  savedContent: string;
  readOnly: boolean;
  modTime: number;
}

export interface FileCodeEditorProps {
  scope: string;
  tabs: FileEditorTab[];
  activeId: string | null;
  saving: boolean;
  /** 'overlay' (default) is the legacy full-screen modal; 'page' renders the
   *  editor inline inside the dedicated /files/edit/<path> route page. */
  variant?: 'overlay' | 'page';
  onActivate: (id: string) => void;
  onClose: (id: string) => void;
  onChange: (id: string, value: string) => void;
  onSave: (id: string) => void;
  onReload: (id: string) => void;
  onDownload: (tab: FileEditorTab) => void;
  onToggleReadOnly: (id: string, readOnly: boolean) => void;
  onLanguageChange: (id: string, language: string) => void;
  onCloseAll: () => void;
  onToast: (message: string, type?: 'success' | 'error' | 'info') => void;
}

const toolbarBtn =
  'inline-flex items-center gap-1 rounded-md border border-white/10 bg-white/[0.04] px-2 py-1 text-[11px] font-medium text-gray-300 transition hover:bg-white/10 hover:text-white disabled:cursor-not-allowed disabled:opacity-40';
const toolbarIcon =
  'inline-flex h-6 w-6 items-center justify-center rounded text-gray-400 transition hover:bg-white/10 hover:text-white disabled:opacity-30';

function icon(path: React.ReactNode) {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="h-3.5 w-3.5" aria-hidden="true">
      {path}
    </svg>
  );
}

function fmtBytes(n: number): string {
  if (!Number.isFinite(n) || n < 0) return '—';
  if (n < 1024) return `${n} B`;
  const units = ['KB', 'MB', 'GB'];
  let v = n / 1024;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(v >= 10 ? 0 : 1)} ${units[i]}`;
}

function modelUri(scope: string, path: string): monaco.Uri {
  return monaco.Uri.from({ scheme: 'file', authority: 'ks-files', path: `/${scope}${path.startsWith('/') ? path : `/${path}`}` });
}

const FileCodeEditor: React.FC<FileCodeEditorProps> = ({
  scope,
  tabs,
  activeId,
  saving,
  variant = 'overlay',
  onActivate,
  onClose,
  onChange,
  onSave,
  onReload,
  onDownload,
  onToggleReadOnly,
  onLanguageChange,
  onCloseAll,
  onToast,
}) => {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const editorRef = useRef<monaco.editor.IStandaloneCodeEditor | null>(null);
  const modelsRef = useRef<Map<string, monaco.editor.ITextModel>>(new Map());
  const viewStatesRef = useRef<Map<string, monaco.editor.ICodeEditorViewState | null>>(new Map());
  const applyingRef = useRef(false);
  const tabsRef = useRef(tabs);
  const activeRef = useRef(activeId);
  const onSaveRef = useRef(onSave);
  const onChangeRef = useRef(onChange);
  tabsRef.current = tabs;
  activeRef.current = activeId;
  onSaveRef.current = onSave;
  onChangeRef.current = onChange;

  const [wrap, setWrap] = useState<boolean>(() => localStorage.getItem('ks-files-wrap') !== 'off');
  const [tabSize, setTabSize] = useState<number>(() => Number(localStorage.getItem('ks-files-tabsize')) || 2);
  const [cursor, setCursor] = useState({ line: 1, col: 1, selected: 0 });

  const activeTab = useMemo(() => tabs.find((t) => t.id === activeId) || null, [tabs, activeId]);
  const dirtyTabs = useMemo(() => tabs.filter((t) => t.content !== t.savedContent), [tabs]);

  useEffect(() => {
    installMonacoOnce();
    const host = hostRef.current;
    if (!host) return;
    const editor = monaco.editor.create(host, {
      theme: 'ks-files-dark',
      automaticLayout: true,
      fontSize: 13,
      fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace',
      minimap: { enabled: false },
      scrollBeyondLastLine: false,
      padding: { top: 8 },
      lineNumbers: 'on',
      renderLineHighlight: 'all',
      tabSize: 2,
      insertSpaces: true,
      wordWrap: 'on',
      stickyScroll: { enabled: false },
      fixedOverflowWidgets: true,
      ariaLabel: 'File editor',
    });
    editorRef.current = editor;
    const changeSub = editor.onDidChangeModelContent(() => {
      if (applyingRef.current) return;
      const model = editor.getModel();
      const id = model ? modelIdFromUri(model.uri) : '';
      if (!id) return;
      onChangeRef.current(id, model!.getValue());
    });
    const cursorSub = editor.onDidChangeCursorSelection((e) => {
      setCursor({
        line: e.selection.positionLineNumber,
        col: e.selection.positionColumn,
        selected: e.selection.isEmpty() ? 0 : modelRangeLength(e.selection, editor.getModel()),
      });
    });
    editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyS, () => {
      const id = activeRef.current;
      if (id) onSaveRef.current(id);
    });
    editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyMod.Shift | monaco.KeyCode.KeyS, () => {
      for (const t of tabsRef.current) {
        if (t.content !== t.savedContent) onSaveRef.current(t.id);
      }
    });
    return () => {
      changeSub.dispose();
      cursorSub.dispose();
      editor.dispose();
      editorRef.current = null;
      for (const m of modelsRef.current.values()) {
        try {
          m.dispose();
        } catch {
          /* already disposed */
        }
      }
      modelsRef.current.clear();
      viewStatesRef.current.clear();
    };
    // Mount-only: models are synchronised by the effects below.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  function modelIdFromUri(uri: monaco.Uri): string {
    for (const [id, model] of modelsRef.current) {
      if (model.uri.toString() === uri.toString()) return id;
    }
    return '';
  }

  function modelRangeLength(sel: monaco.Selection, model: monaco.editor.ITextModel | null): number {
    if (!model) return 0;
    return model.getValueInRange(sel).length;
  }

  // Create/dispose models to match the open tab set, then sync content for
  // externally-changed files (reload) without resetting the cursor mid-typing.
  useEffect(() => {
    installMonacoOnce();
    const wanted = new Set(tabs.map((t) => t.id));
    for (const [id, model] of Array.from(modelsRef.current.entries())) {
      if (!wanted.has(id)) {
        modelsRef.current.delete(id);
        viewStatesRef.current.delete(id);
        try {
          model.dispose();
        } catch {
          /* already disposed */
        }
      }
    }
    for (const tab of tabs) {
      let model = modelsRef.current.get(tab.id);
      if (!model) {
        model = monaco.editor.createModel(tab.content, tab.language, modelUri(scope, tab.path));
        modelsRef.current.set(tab.id, model);
      } else {
        if (model.getValue() !== tab.content) {
          applyingRef.current = true;
          try {
            model.setValue(tab.content);
          } finally {
            applyingRef.current = false;
          }
        }
        if (model.getLanguageId() !== tab.language) {
          monaco.editor.setModelLanguage(model, tab.language);
        }
      }
    }
  }, [scope, tabs]);

  // Switch the editor to the active tab, preserving per-tab view state.
  useEffect(() => {
    const editor = editorRef.current;
    if (!editor) return;
    if (!activeId) {
      editor.setModel(null);
      return;
    }
    const model = modelsRef.current.get(activeId);
    if (!model) return;
    const current = editor.getModel();
    if (current && current !== model) {
      const currentId = modelIdFromUri(current.uri);
      if (currentId) viewStatesRef.current.set(currentId, editor.saveViewState());
    }
    if (current === model) return;
    editor.setModel(model);
    const saved = viewStatesRef.current.get(activeId);
    if (saved) editor.restoreViewState(saved);
    editor.focus();
  }, [activeId, tabs]);

  useEffect(() => {
    const editor = editorRef.current;
    if (!editor) return;
    editor.updateOptions({
      readOnly: !!activeTab?.readOnly,
      wordWrap: wrap ? 'on' : 'off',
      tabSize,
    });
    localStorage.setItem('ks-files-wrap', wrap ? 'on' : 'off');
    localStorage.setItem('ks-files-tabsize', String(tabSize));
  }, [activeTab?.readOnly, wrap, tabSize]);

  useEffect(() => {
    if (dirtyTabs.length === 0) return;
    const handler = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = '';
    };
    window.addEventListener('beforeunload', handler);
    return () => window.removeEventListener('beforeunload', handler);
  }, [dirtyTabs.length]);

  const runAction = useCallback((id: string, fallbackMessage: string) => {
    const editor = editorRef.current;
    const action = editor?.getAction(id);
    if (action) {
      void action.run();
    } else {
      onToast(fallbackMessage, 'error');
    }
  }, [onToast]);

  const pasteFromClipboard = useCallback(async () => {
    const editor = editorRef.current;
    if (!editor || !navigator.clipboard?.readText) {
      onToast('Clipboard paste is unavailable in this browser', 'error');
      return;
    }
    try {
      const text = await navigator.clipboard.readText();
      if (!text) return;
      const sel = editor.getSelection();
      if (!sel) return;
      editor.executeEdits('clipboard', [{ range: sel, text, forceMoveMarkers: true }]);
      editor.focus();
    } catch {
      onToast('Clipboard permission denied — use Ctrl/Cmd+V inside the editor', 'error');
    }
  }, [onToast]);

  const dirty = !!activeTab && activeTab.content !== activeTab.savedContent;
  const overlay = variant === 'overlay';

  return (
    <div className={overlay ? 'fixed inset-0 z-[80] flex items-center justify-center bg-black/75 p-2 backdrop-blur-sm sm:p-4' : 'w-full'}>
      <div className={`flex w-full flex-col overflow-hidden rounded-xl border border-white/10 bg-neutral-900 shadow-2xl ${overlay ? 'h-[92vh] max-w-6xl' : 'h-[calc(100dvh-9rem)] min-h-[420px]'}`}>
        <div className="flex flex-wrap items-center gap-2 border-b border-white/10 px-3 py-2">
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-2">
              <span className="truncate text-sm font-medium text-white">{activeTab?.name || 'Editor'}</span>
              {dirty && <span className="rounded-full border border-amber-400/30 bg-amber-400/10 px-2 py-0.5 text-[10px] text-amber-200">Unsaved</span>}
              {activeTab?.readOnly && <span className="rounded-full border border-white/10 bg-white/5 px-2 py-0.5 text-[10px] text-gray-400">Read-only</span>}
            </div>
            <div className="truncate text-[11px] text-gray-500">{activeTab?.path || ''}</div>
          </div>
          <select
            value={activeTab?.language || 'plaintext'}
            onChange={(e) => activeTab && onLanguageChange(activeTab.id, e.target.value)}
            className="h-7 rounded-md border border-white/10 bg-black/30 px-1.5 text-[11px] text-gray-300 outline-none focus:border-sky-400/50"
            title="Language mode"
            aria-label="Language mode"
          >
            {EDITOR_LANGUAGES.map((l) => <option key={l.id} value={l.id}>{l.label}</option>)}
          </select>
          <button type="button" className={toolbarBtn} onClick={() => activeTab && onSave(activeTab.id)} disabled={!activeTab || !dirty || saving || activeTab.readOnly}>
            {icon(<><path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2Z" /><polyline points="17 21 17 13 7 13 7 21" /><polyline points="7 3 7 8 15 8" /></>)}
            {saving ? 'Saving…' : 'Save'}
          </button>
          {dirtyTabs.length > 1 && (
            <button type="button" className={toolbarBtn} onClick={() => dirtyTabs.forEach((t) => onSave(t.id))} disabled={saving}>
              Save all ({dirtyTabs.length})
            </button>
          )}
          <button type="button" className={toolbarBtn} onClick={() => activeTab && onReload(activeTab.id)} disabled={!activeTab} title="Reload from disk">
            {icon(<><path d="M3 12a9 9 0 1 0 3-6.7L3 8" /><path d="M3 3v5h5" /></>)} Reload
          </button>
          <button type="button" className={toolbarBtn} onClick={() => activeTab && onDownload(activeTab)} disabled={!activeTab} title="Download">
            {icon(<><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" /><polyline points="7 10 12 15 17 10" /><line x1="12" y1="15" x2="12" y2="3" /></>)}
          </button>
          <button type="button" className={toolbarBtn} onClick={onCloseAll} title="Close editor">
            {icon(<><line x1="18" y1="6" x2="6" y2="18" /><line x1="6" y1="6" x2="18" y2="18" /></>)}
          </button>
        </div>

        <div className="flex items-center overflow-x-auto border-b border-white/10 bg-black/20">
          {tabs.map((tab) => {
            const tabDirty = tab.content !== tab.savedContent;
            return (
              <div
                key={tab.id}
                className={`group flex shrink-0 items-center gap-1 border-r border-white/10 px-2.5 py-1.5 text-[11px] ${tab.id === activeId ? 'bg-white/[0.06] text-white' : 'text-gray-400 hover:bg-white/[0.03] hover:text-gray-200'}`}
              >
                <button type="button" onClick={() => onActivate(tab.id)} className="flex items-center gap-1.5" title={tab.path}>
                  {tabDirty && <span className="h-1.5 w-1.5 rounded-full bg-amber-300" aria-label="Unsaved" />}
                  <span className="max-w-[160px] truncate">{tab.name}</span>
                </button>
                <button type="button" className={`${toolbarIcon} h-4 w-4 opacity-60 group-hover:opacity-100`} onClick={() => onClose(tab.id)} aria-label={`Close ${tab.name}`} title="Close">
                  {icon(<><line x1="18" y1="6" x2="6" y2="18" /><line x1="6" y1="6" x2="18" y2="18" /></>)}
                </button>
              </div>
            );
          })}
        </div>

        <div className="flex flex-wrap items-center gap-1 border-b border-white/10 px-2 py-1">
          <button type="button" className={toolbarIcon} onClick={() => runAction('actions.find', 'Find is unavailable')} title="Find (Ctrl/Cmd+F)" aria-label="Find">
            {icon(<><circle cx="11" cy="11" r="7" /><line x1="21" y1="21" x2="16.65" y2="16.65" /></>)}
          </button>
          <button type="button" className={toolbarIcon} onClick={() => runAction('editor.action.startFindReplaceAction', 'Replace is unavailable')} title="Find and replace (Ctrl/Cmd+H)" aria-label="Find and replace">
            {icon(<><path d="M4 7V5h16v2" /><path d="M9 19h6" /><path d="m15 5-4 14" /></>)}
          </button>
          <span className="mx-1 h-4 w-px bg-white/10" />
          <button type="button" className={toolbarBtn} onClick={() => setWrap((v) => !v)} title="Toggle word wrap">
            {wrap ? 'Wrap on' : 'Wrap off'}
          </button>
          <label className="ml-1 flex items-center gap-1 text-[11px] text-gray-400">
            Tab
            <select
              value={tabSize}
              onChange={(e) => setTabSize(Number(e.target.value) || 2)}
              className="rounded border border-white/10 bg-black/30 px-1 py-0.5 text-[11px] text-gray-300 outline-none"
              aria-label="Indentation size"
            >
              <option value={2}>2</option>
              <option value={4}>4</option>
              <option value={8}>8</option>
            </select>
          </label>
          <button
            type="button"
            className={toolbarBtn}
            onClick={() => activeTab && onToggleReadOnly(activeTab.id, !activeTab.readOnly)}
            disabled={!activeTab}
            title="Toggle read-only"
          >
            {activeTab?.readOnly ? 'Unlock' : 'Lock'}
          </button>
          <button type="button" className={toolbarBtn} onClick={pasteFromClipboard} disabled={!activeTab || activeTab.readOnly} title="Paste from clipboard">
            Paste
          </button>
          {activeTab && (
            <span className="ml-auto text-[10px] text-gray-500">
              {activeTab.content === activeTab.savedContent ? 'Saved' : 'Modified'} · {activeTab.content.length.toLocaleString()} chars
            </span>
          )}
        </div>

        <div ref={hostRef} className="min-h-0 flex-1" />

        <div className="flex items-center justify-between gap-2 border-t border-white/10 px-3 py-1.5 font-mono text-[10px] text-gray-500">
          <span>Ln {cursor.line}, Col {cursor.col}{cursor.selected > 0 ? ` · ${cursor.selected} selected` : ''}</span>
          <span>{activeTab?.language || 'plaintext'} · UTF-8</span>
        </div>
      </div>
    </div>
  );
};

export default FileCodeEditor;
