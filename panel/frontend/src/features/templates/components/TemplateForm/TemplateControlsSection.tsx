import React, { useState } from 'react';
import type {
  ControlPageConfig,
  ControlPageKey,
  InstanceControls,
  OverviewDefaultTab,
} from '@/features/instances/utils/instanceControls';
import {
  CONTROL_PAGE_KEYS,
  DEFAULT_CONTROL_PAGES,
  DEFAULT_INSTANCE_CONTROLS,
  controlPageLabel,
  controlPageSlug,
  isControlPageCustom,
  normalizeControlPageSlug,
} from '@/features/instances/utils/instanceControls';
import { BUILTIN_PAGE_SLUGS, normalizePageSlug } from '@/shared/utils/instancePages';
import { sanitizeSvgIcon } from '@/shared/utils/sanitizeSvgIcon';
import { COLOR_SWATCHES, ICON_PRESETS } from '@/features/instances/types/instanceForm';
import Modal from '@/shared/components/ui/Modal';

export interface ControlsSectionProps {
  controls: InstanceControls;
  onUpdate: (patch: Partial<InstanceControls>) => void;
  onReset?: () => void;
  sectionCls: string;
  labelCls: string;
  /** Enabled page paths of the form being edited (template or instance).
   *  When provided, the More-link field warns if the entered slug matches
   *  neither a built-in nor one of these paths — such a value silently
   *  falls back to Overview at runtime. */
  pageSlugs?: string[];
}

const MiniToggle: React.FC<{ checked: boolean; onChange: (v: boolean) => void; label: string; hint?: string }> = ({
  checked,
  onChange,
  label,
  hint,
}) => (
  <label className="flex items-start justify-between gap-3 py-1.5 cursor-pointer" title={hint}>
    <span className="min-w-0">
      <span className="block text-sm text-gray-200">{label}</span>
      {hint && <span className="block text-[11px] text-gray-500 mt-0.5">{hint}</span>}
    </span>
    <button
      type="button"
      onClick={(e) => {
        e.preventDefault();
        onChange(!checked);
      }}
      className={`relative w-9 h-5 rounded-full transition shrink-0 mt-0.5 ${checked ? 'bg-green-600' : 'bg-neutral-700'}`}
      aria-pressed={checked}
      aria-label={label}
    >
      <span className={`absolute top-0.5 left-0.5 w-4 h-4 bg-white rounded-full transition ${checked ? 'translate-x-4' : ''}`} />
    </button>
  </label>
);

type FilesActionField =
  | 'allow_upload'
  | 'allow_url_upload'
  | 'allow_download'
  | 'allow_mkdir'
  | 'allow_write'
  | 'allow_rename'
  | 'allow_copy'
  | 'allow_delete'
  | 'allow_chmod'
  | 'allow_archive'
  | 'allow_extract'
  | 'allow_search';

const FILES_ACTION_TOGGLES: Array<{ field: FilesActionField; label: string; hint: string }> = [
  { field: 'allow_upload', label: 'Upload files / folders', hint: 'Browser upload, folder upload and drag & drop' },
  { field: 'allow_url_upload', label: 'Upload from URL', hint: 'Fetch a remote URL into the current folder' },
  { field: 'allow_download', label: 'Download', hint: 'File and folder downloads (preview stays available)' },
  { field: 'allow_mkdir', label: 'New folder', hint: 'Create folders' },
  { field: 'allow_write', label: 'Create / edit files', hint: 'New empty file and saving edits in the code editor' },
  { field: 'allow_rename', label: 'Rename / move', hint: 'Rename entries, drag-move and cut / paste' },
  { field: 'allow_copy', label: 'Copy', hint: 'Copy entries and paste them elsewhere' },
  { field: 'allow_delete', label: 'Delete', hint: 'Delete files and folders (with confirmation)' },
  { field: 'allow_chmod', label: 'Permissions', hint: 'Change file mode (chmod)' },
  { field: 'allow_archive', label: 'Archive', hint: 'Compress files or folders' },
  { field: 'allow_extract', label: 'Extract', hint: 'Unpack zip / tar archives' },
  { field: 'allow_search', label: 'Search', hint: 'Search inside the current folder' },
];

const CheckRow: React.FC<{ checked: boolean; onChange: (v: boolean) => void; label: string; hint?: string; disabled?: boolean }> = ({
  checked,
  onChange,
  label,
  hint,
  disabled,
}) => (
  <label
    className={`flex items-start gap-2.5 py-1.5 ${disabled ? 'opacity-40 cursor-not-allowed' : 'cursor-pointer'}`}
    title={hint}
  >
    <input
      type="checkbox"
      checked={checked}
      disabled={disabled}
      onChange={(e) => onChange(e.target.checked)}
      className="mt-1 h-4 w-4 shrink-0 accent-emerald-500"
    />
    <span className="min-w-0">
      <span className="block text-sm text-gray-200">{label}</span>
      {hint && <span className="block text-[11px] text-gray-500 mt-0.5">{hint}</span>}
    </span>
  </label>
);

const ConfigGearButton: React.FC<{ open: boolean; onToggle: () => void; label: string }> = ({
  open,
  onToggle,
  label,
}) => (
  <button
    type="button"
    onClick={onToggle}
    aria-expanded={open}
    aria-label={label}
    title={label}
    className={`shrink-0 mt-1 p-1.5 rounded-md border transition ${
      open
        ? 'border-sky-500/50 bg-sky-500/15 text-sky-300'
        : 'border-white/10 bg-white/[0.03] text-gray-400 hover:text-gray-200 hover:border-white/25'
    }`}
  >
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      className="w-4 h-4"
      aria-hidden="true"
    >
      <circle cx="12" cy="12" r="3" />
      <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z" />
    </svg>
  </button>
);

const TabRow: React.FC<{
  checked: boolean;
  onChange: (v: boolean) => void;
  label: string;
  hint?: string;
  hasConfig?: boolean;
  configOpen?: boolean;
  onToggleConfig?: () => void;
  configLabel?: string;
  children?: React.ReactNode;
}> = ({
  checked,
  onChange,
  label,
  hint,
  hasConfig,
  configOpen,
  onToggleConfig,
  configLabel,
  children,
}) => (
  <div className="py-1 border-b border-white/5 last:border-0 min-w-0">
    <div className="flex items-start gap-2 min-w-0">
      <label className="flex items-start gap-2.5 py-1.5 cursor-pointer flex-1 min-w-0" title={hint}>
        <input
          type="checkbox"
          checked={checked}
          onChange={(e) => onChange(e.target.checked)}
          className="mt-1 h-4 w-4 shrink-0 accent-emerald-500"
        />
        <span className="min-w-0">
          <span className={`block text-sm ${checked ? 'text-gray-200' : 'text-gray-400'}`}>{label}</span>
          {hint && <span className="block text-[11px] text-gray-500 mt-0.5">{hint}</span>}
        </span>
      </label>
      {hasConfig && onToggleConfig && (
        <ConfigGearButton
          open={!!configOpen}
          onToggle={onToggleConfig}
          label={configLabel || `Configure ${label}`}
        />
      )}
    </div>
    {hasConfig && configOpen && (
      <div className="ml-6 mt-1 mb-1.5 rounded-md border border-white/10 bg-black/30 px-3 py-1 divide-y divide-white/5 min-w-0 max-w-full overflow-x-clip">
        {children}
      </div>
    )}
  </div>
);

function pageIconNode(raw: string): React.ReactNode {
  const safe = sanitizeSvgIcon(raw);
  if (!safe) {
    return (
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" aria-hidden="true">
        <rect x="3" y="3" width="18" height="18" rx="2" />
        <path d="M3 9h18" />
        <path d="M9 21V9" />
      </svg>
    );
  }
  if (safe.trim().toLowerCase().startsWith('<svg')) {
    return <span className="flex items-center justify-center [&>svg]:w-4 [&>svg]:h-4 [&>svg]:block" dangerouslySetInnerHTML={{ __html: safe }} />;
  }
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" aria-hidden="true">
      <g dangerouslySetInnerHTML={{ __html: safe }} />
    </svg>
  );
}

const PageIdentityFields: React.FC<{
  cfg: ControlPageConfig;
  defaultSlug: string;
  defaultLabel: string;
  custom: boolean;
  duplicateSlug: boolean;
  onPatch: (patch: Partial<ControlPageConfig>) => void;
  onOpenIcon: () => void;
  onReset: () => void;
}> = ({ cfg, defaultSlug, defaultLabel, custom, duplicateSlug, onPatch, onOpenIcon, onReset }) => (
  <div className="py-2 space-y-2 min-w-0">
    <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
      <label className="block min-w-0">
        <span className="block text-[11px] uppercase tracking-wide text-gray-500 mb-1">URL path</span>
        <span className="flex items-center gap-1 min-w-0">
          <span className="text-gray-500 text-sm font-mono shrink-0">/</span>
          <input
            value={cfg.slug}
            onChange={(e) => onPatch({ slug: e.target.value })}
            placeholder={defaultSlug}
            aria-label="Control page URL path"
            title="URL path segment of the page, e.g. files"
            className="glass-field font-mono flex-1 min-w-0"
          />
        </span>
      </label>
      <label className="block min-w-0">
        <span className="block text-[11px] uppercase tracking-wide text-gray-500 mb-1">Display name</span>
        <input
          value={cfg.label}
          onChange={(e) => onPatch({ label: e.target.value })}
          placeholder={defaultLabel}
          aria-label="Control page display name"
          title="Name shown in the floating menu and page switcher"
          className="glass-field w-full min-w-0"
        />
      </label>
    </div>
    <div className="flex items-center justify-between gap-2 flex-wrap">
      <button
        type="button"
        onClick={onOpenIcon}
        className="inline-flex items-center gap-2 px-2 py-1.5 rounded-md border border-white/10 bg-white/[0.03] text-gray-300 hover:text-white hover:border-white/25 transition"
        title="Choose the page icon and tint"
      >
        <span
          className="flex items-center justify-center w-6 h-6 rounded-md border border-white/10"
          style={{ color: cfg.icon_color || '#94a3b8' }}
        >
          {pageIconNode(cfg.icon_svg)}
        </span>
        <span className="text-xs">{cfg.icon_svg || cfg.icon_color ? 'Custom icon' : 'Default icon'}</span>
      </button>
      {custom && (
        <button
          type="button"
          onClick={onReset}
          className="text-[11px] text-gray-400 hover:text-white underline"
          title="Reset this page to its built-in name, path and icon"
        >
          Reset page
        </button>
      )}
    </div>
    {duplicateSlug && (
      <p className="text-[11px] text-amber-300 bg-amber-950/30 border border-amber-700/30 rounded-md px-2.5 py-1.5">
        Another control page already uses <code className="font-mono">/{normalizeControlPageSlug(cfg.slug) || defaultSlug}</code>. Each page needs its own path.
      </p>
    )}
    <p className="text-[11px] text-gray-500">
      Instances open this page at <code className="font-mono text-gray-400 break-all">/{normalizeControlPageSlug(cfg.slug) || defaultSlug}</code>.
    </p>
  </div>
);

export const TemplateControlsSection: React.FC<ControlsSectionProps> = ({
  controls,
  onUpdate,
  onReset,
  sectionCls,
  labelCls,
  pageSlugs,
}) => {
  const c = controls;
  const powerCount = [c.allow_start, c.allow_stop, c.allow_restart, c.allow_kill].filter(Boolean).length;
  const tabCount = [c.show_details_tab, c.show_monitoring_tab, c.show_manage_tab, c.show_activity_tab].filter(Boolean).length;
  const [openPageConfig, setOpenPageConfig] = useState<ControlPageKey | null>(null);
  const [iconPage, setIconPage] = useState<ControlPageKey | null>(null);
  const togglePageConfig = (page: ControlPageKey) =>
    setOpenPageConfig((prev) => (prev === page ? null : page));

  const updatePage = (key: ControlPageKey, patch: Partial<ControlPageConfig>) => {
    const current = c.shortcuts?.[key] ?? DEFAULT_CONTROL_PAGES[key];
    onUpdate({ shortcuts: { ...c.shortcuts, [key]: { ...current, ...patch } } });
  };

  const resetPage = (key: ControlPageKey) => updatePage(key, { ...DEFAULT_CONTROL_PAGES[key] });

  const pageConfig = (key: ControlPageKey): ControlPageConfig => c.shortcuts?.[key] ?? DEFAULT_CONTROL_PAGES[key];

  const pageRow = (
    key: ControlPageKey,
    checked: boolean,
    onChange: (v: boolean) => void,
    hint: string,
    extras?: React.ReactNode,
  ) => {
    const cfg = pageConfig(key);
    const dup = CONTROL_PAGE_KEYS.some(
      (other) => other !== key && controlPageSlug(c, other) === controlPageSlug(c, key),
    );
    return (
      <TabRow
        checked={checked}
        onChange={onChange}
        label={controlPageLabel(c, key)}
        hint={hint}
        hasConfig
        configOpen={openPageConfig === key}
        onToggleConfig={() => togglePageConfig(key)}
        configLabel={`Configure ${controlPageLabel(c, key)} page — name, path, icon${
          key === 'automation' ? ' and run limits' : ''
        }`}
      >
        <PageIdentityFields
          cfg={cfg}
          defaultSlug={DEFAULT_CONTROL_PAGES[key].slug}
          defaultLabel={DEFAULT_CONTROL_PAGES[key].label}
          custom={isControlPageCustom(c, key)}
          duplicateSlug={dup}
          onPatch={(patch) => updatePage(key, patch)}
          onOpenIcon={() => setIconPage(key)}
          onReset={() => resetPage(key)}
        />
        {extras}
      </TabRow>
    );
  };

  // More-link validation: normalized slug resolves at runtime only when it
  // is a built-in, an enabled page path, or a configured control-page alias
  // — anything else falls back to Overview, which is exactly the "I typed
  // ks but still get overview" trap. Surface it here instead of failing
  // silently.
  const moreSlug = normalizePageSlug(c.more_page);
  const moreKnown =
    moreSlug === '' ||
    moreSlug === '.' ||
    (BUILTIN_PAGE_SLUGS as string[]).includes(moreSlug) ||
    CONTROL_PAGE_KEYS.some((key) => controlPageSlug(c, key) === moreSlug) ||
    (pageSlugs ?? []).some((s) => normalizePageSlug(s) === moreSlug);

  const iconCfg = iconPage ? pageConfig(iconPage) : null;

  return (
    <div className="space-y-4">
      <div className={sectionCls}>
        <div className="flex items-center justify-between gap-2 flex-wrap">
          <div>
            <h4 className="text-sm font-semibold uppercase tracking-wide text-gray-400 mb-1">Instance Controls · Floating menu</h4>
            <p className="text-xs text-gray-500">What the draggable Instance controls menu may show for instances of this template.</p>
          </div>
          {onReset && (
            <button type="button" onClick={onReset} className="text-xs text-sky-300 hover:text-sky-200 underline" title="Reset all controls to allow-all">
              Reset to allow all
            </button>
          )}
        </div>

        <MiniToggle
          checked={c.show_info_row}
          onChange={(v) => onUpdate({ show_info_row: v })}
          label="Show status info row"
          hint="Uptime / status + type badge + live stats box at the top of the menu"
        />

        <div className="rounded-md border border-white/10 bg-black/20 px-3 py-1 mt-1">
          <p className={labelCls}>Live stats (checkboxes)</p>
          <CheckRow checked={c.show_cpu} disabled={!c.show_info_row} onChange={(v) => onUpdate({ show_cpu: v })} label="CPU" hint="Live CPU % in the info row" />
          <CheckRow checked={c.show_ram} disabled={!c.show_info_row} onChange={(v) => onUpdate({ show_ram: v })} label="RAM" hint="Live memory usage in the info row" />
          <CheckRow checked={c.show_disk} disabled={!c.show_info_row} onChange={(v) => onUpdate({ show_disk: v })} label="Disk" hint="Live disk usage in the info row" />
        </div>

        <div className="rounded-md border border-white/10 bg-black/20 px-3 py-1">
          <p className={labelCls}>Power buttons (checkboxes · {powerCount} of 4 allowed)</p>
          <CheckRow checked={c.allow_start} onChange={(v) => onUpdate({ allow_start: v })} label="Start" hint="Show Start when stopped / errored" />
          <CheckRow checked={c.allow_stop} onChange={(v) => onUpdate({ allow_stop: v })} label="Stop" hint="Graceful stop while running" />
          <CheckRow checked={c.allow_restart} onChange={(v) => onUpdate({ allow_restart: v })} label="Restart" hint="Restart while running" />
          <CheckRow checked={c.allow_kill} onChange={(v) => onUpdate({ allow_kill: v })} label="Kill" hint="Force-stop (confirm dialog) while running" />
        </div>

        <MiniToggle
          checked={c.allow_template_actions}
          onChange={(v) => onUpdate({ allow_template_actions: v })}
          label="Template actions"
          hint="Run/Stop selector for template-defined actions at the bottom of the menu"
        />
      </div>

      <div className={sectionCls}>
        <h4 className="text-sm font-semibold uppercase tracking-wide text-gray-400 mb-1">Control Pages</h4>
        <p className="text-xs text-gray-500">Which control pages instances of this template expose as real pages. Every page has a gear to rename it, change its URL path, pick its icon/tint, and configure its options. Terminal, Files, Ports, Automation, Users, Databases and SFTP are separate native pages.</p>
        <div className="rounded-md border border-white/10 bg-black/20 px-3 py-1 mt-2">
          <p className={labelCls}>Visible tabs (checkboxes · {tabCount} of 4 on)</p>
          {pageRow(
            'details',
            c.show_details_tab,
            (v) => onUpdate({ show_details_tab: v }),
            'Tiles: container, node, template, external ID, lifecycle',
            <>
              <MiniToggle checked={c.allow_external_id_copy} onChange={(v) => onUpdate({ allow_external_id_copy: v })} label="External ID copy" hint="Click the External ID tile to copy the driver-side ID" />
              <MiniToggle checked={c.allow_node_link} onChange={(v) => onUpdate({ allow_node_link: v })} label="Node link" hint="Click the Node tile to open its node" />
              <MiniToggle checked={c.allow_template_link} onChange={(v) => onUpdate({ allow_template_link: v })} label="Template link" hint="Click the Template tile to open its template" />
            </>,
          )}
          {pageRow(
            'monitoring',
            c.show_monitoring_tab,
            (v) => onUpdate({ show_monitoring_tab: v }),
            'Live CPU / RAM / disk tiles + graphs',
          )}
          {pageRow(
            'manage',
            c.show_manage_tab,
            (v) => onUpdate({ show_manage_tab: v }),
            'Rename + advanced config + danger zone',
            <>
              <MiniToggle checked={c.allow_rename} onChange={(v) => onUpdate({ allow_rename: v })} label="Rename" hint="Display-name editor" />
              <MiniToggle checked={c.allow_edit_advanced} onChange={(v) => onUpdate({ allow_edit_advanced: v })} label="Edit advanced config" hint="Ports / env / volumes editor entry" />
              <MiniToggle checked={c.allow_reinstall} onChange={(v) => onUpdate({ allow_reinstall: v })} label="Reinstall" hint="Wipe + redeploy from stored spec (confirm dialog)" />
              <MiniToggle checked={c.allow_destroy} onChange={(v) => onUpdate({ allow_destroy: v })} label="Destroy" hint="Driver destroy + remove row (confirm dialog)" />
            </>,
          )}
          {pageRow(
            'activity',
            c.show_activity_tab,
            (v) => onUpdate({ show_activity_tab: v }),
            'Per-instance audit trail',
          )}
          {pageRow(
            'terminal',
            c.show_terminal_page,
            (v) => onUpdate({ show_terminal_page: v }),
            'Live terminal consoles',
          )}
          {pageRow(
            'files',
            c.show_files_page,
            (v) => onUpdate({ show_files_page: v }),
            'File manager',
            <>
              <div className="py-2 min-w-0">
                <label className="block min-w-0">
                  <span className="block text-[11px] uppercase tracking-wide text-gray-500 mb-1">Root directory</span>
                  <input
                    value={pageConfig('files').root}
                    onChange={(e) => updatePage('files', { root: e.target.value })}
                    placeholder="/"
                    aria-label="Files root directory"
                    title="Directory the Files page opens in, e.g. /mc. Leave empty for /."
                    className="glass-field font-mono w-full min-w-0"
                  />
                </label>
                <p className="text-[11px] text-gray-500 mt-1">
                  The Files page opens here by default. Set a path like <code className="font-mono text-gray-400">/mc</code>; leave empty for <code className="font-mono text-gray-400">/</code>.
                </p>
              </div>
              <MiniToggle
                checked={pageConfig('files').root_lock}
                onChange={(v) => updatePage('files', { root_lock: v })}
                label="Lock to root"
                hint="Users cannot browse above the root directory (the up button and breadcrumbs stop at the root; the API rejects paths outside it)"
              />
              <div className="border-t border-white/5 pt-2 mt-1">
                <MiniToggle
                  checked={pageConfig('files').read_only}
                  onChange={(v) => updatePage('files', { read_only: v })}
                  label="Read-only mode"
                  hint="Master switch: browse, preview, download and search stay available; every upload, edit, rename, copy, delete, chmod, archive and extract is rejected by the API"
                />
                {pageConfig('files').read_only && (
                  <p className="pb-1 text-[11px] text-amber-300/90">Read-only mode overrides the action toggles below.</p>
                )}
              </div>
              <div className="border-t border-white/5 pt-2 mt-1">
                <p className={labelCls}>Allowed actions</p>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-x-4">
                  {FILES_ACTION_TOGGLES.map(({ field, label, hint }) => (
                    <MiniToggle
                      key={field}
                      checked={Boolean(pageConfig('files')[field])}
                      onChange={(v) => updatePage('files', { [field]: v } as Partial<ControlPageConfig>)}
                      label={label}
                      hint={hint}
                    />
                  ))}
                </div>
              </div>
              <div className="border-t border-white/5 pt-2 mt-1 space-y-2">
                <p className={labelCls}>Blocked file types &amp; names</p>
                <label className="block min-w-0">
                  <span className="block text-[11px] uppercase tracking-wide text-gray-500 mb-1">Blocked extensions</span>
                  <input
                    value={pageConfig('files').blocked_ext}
                    onChange={(e) => updatePage('files', { blocked_ext: e.target.value })}
                    placeholder="php, exe, sh"
                    aria-label="Blocked file extensions"
                    className="glass-field font-mono w-full min-w-0"
                  />
                  <span className="mt-1 block text-[11px] text-gray-500">Comma-separated, no dots. Rejects uploads, new files and rename / copy destinations with these extensions.</span>
                </label>
                <label className="block min-w-0">
                  <span className="block text-[11px] uppercase tracking-wide text-gray-500 mb-1">Blocked names</span>
                  <input
                    value={pageConfig('files').blocked_names}
                    onChange={(e) => updatePage('files', { blocked_names: e.target.value })}
                    placeholder="authorized_keys, .htaccess"
                    aria-label="Blocked file names"
                    className="glass-field font-mono w-full min-w-0"
                  />
                  <span className="mt-1 block text-[11px] text-gray-500">Comma-separated exact file names (case-insensitive). Applies to uploads, new files and rename / copy destinations.</span>
                </label>
                <label className="block min-w-0">
                  <span className="block text-[11px] uppercase tracking-wide text-gray-500 mb-1">Only inside folder</span>
                  <input
                    value={pageConfig('files').blocked_scope}
                    onChange={(e) => updatePage('files', { blocked_scope: e.target.value })}
                    placeholder="/ (all locations)"
                    aria-label="Blocked scope folder"
                    className="glass-field font-mono w-full min-w-0"
                  />
                  <span className="mt-1 block text-[11px] text-gray-500">Limit the blocks above to this folder and its subfolders. Leave empty (or <code className="font-mono text-gray-400">/</code>) to apply everywhere.</span>
                </label>
              </div>
            </>,
          )}
          {pageRow(
            'ports',
            c.show_ports_page,
            (v) => onUpdate({ show_ports_page: v }),
            'Host → container mappings + live sockets',
          )}
          {pageRow(
            'automation',
            c.show_automation_page,
            (v) => onUpdate({ show_automation_page: v }),
            'Scheduled jobs, manual runs and YAML transfer',
            <>
              <p className={`${labelCls} pt-2`}>Automation run limits</p>
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-2 pb-2">
                <label className="block min-w-0">
                  <span className="block text-[11px] text-gray-500 mb-1">Max run time (s)</span>
                  <input
                    type="number"
                    min={1}
                    max={1800}
                    value={pageConfig('automation').max_timeout_sec}
                    onChange={(e) => updatePage('automation', { max_timeout_sec: Number(e.target.value) })}
                    aria-label="Automation max run time in seconds"
                    className="glass-field w-full min-w-0"
                  />
                </label>
                <label className="block min-w-0">
                  <span className="block text-[11px] text-gray-500 mb-1">Max concurrent runs</span>
                  <input
                    type="number"
                    min={0}
                    max={64}
                    value={pageConfig('automation').max_concurrent_runs}
                    onChange={(e) => updatePage('automation', { max_concurrent_runs: Number(e.target.value) })}
                    aria-label="Automation max concurrent runs"
                    className="glass-field w-full min-w-0"
                  />
                </label>
                <label className="block min-w-0">
                  <span className="block text-[11px] text-gray-500 mb-1">Max active jobs</span>
                  <input
                    type="number"
                    min={0}
                    max={1000}
                    value={pageConfig('automation').max_active_jobs}
                    onChange={(e) => updatePage('automation', { max_active_jobs: Number(e.target.value) })}
                    aria-label="Automation max active jobs"
                    className="glass-field w-full min-w-0"
                  />
                </label>
              </div>
              <p className="text-[11px] text-gray-500 pb-2">0 concurrent runs / active jobs = unlimited. Max run time is capped at 1800 seconds by the backend.</p>
              <MiniToggle checked={pageConfig('automation').allow_edit} onChange={(v) => updatePage('automation', { allow_edit: v })} label="Allow editing jobs" hint="Create / edit / delete automation jobs from the instance page" />
              <MiniToggle checked={pageConfig('automation').allow_shell} onChange={(v) => updatePage('automation', { allow_shell: v })} label="Allow shell commands" hint="Shell steps inside automation jobs" />
              <MiniToggle checked={pageConfig('automation').allow_power} onChange={(v) => updatePage('automation', { allow_power: v })} label="Allow power steps" hint="Start / stop / restart / kill steps inside jobs" />
              <MiniToggle checked={pageConfig('automation').allow_actions} onChange={(v) => updatePage('automation', { allow_actions: v })} label="Allow template actions" hint="Run template-defined actions from jobs" />
              <MiniToggle checked={pageConfig('automation').allow_backup} onChange={(v) => updatePage('automation', { allow_backup: v })} label="Allow backups" hint="Run backup actions from jobs" />
            </>,
          )}
          {pageRow(
            'users',
            c.show_users_page,
            (v) => onUpdate({ show_users_page: v }),
            'Linked panel accounts and their instance permissions',
          )}
          {pageRow(
            'databases',
            c.show_databases_page,
            (v) => onUpdate({ show_databases_page: v }),
            'Database allocations, credentials and password rotation',
          )}
        </div>
        <div className="mt-2">
          <label className={labelCls}>Default tab (dropdown)</label>
          <select
            value={c.default_tab}
            onChange={(e) => onUpdate({ default_tab: e.target.value as OverviewDefaultTab })}
            className="glass-field w-full sm:max-w-xs"
            aria-label="Default overview tab"
          >
            <option value="details">{controlPageLabel(c, 'details')}</option>
            <option value="monitoring">{controlPageLabel(c, 'monitoring')}</option>
            <option value="manage">{controlPageLabel(c, 'manage')}</option>
            <option value="activity">{controlPageLabel(c, 'activity')}</option>
          </select>
          <p className="text-[11px] text-gray-500 mt-1">If the default tab is hidden, the page opens the first visible tab instead.</p>
        </div>
      </div>

      <div className={sectionCls}>
        <h4 className="text-sm font-semibold uppercase tracking-wide text-gray-400 mb-1">More page · More link</h4>
        <p className="text-xs text-gray-500">Which page the floating menu's More button opens. Enter its slug — the URL it is accessible at. Env variables work here too (<code className="font-mono text-gray-400">{'{{HOME_PAGE}}'}</code> / <code className="font-mono text-gray-400">{'${HOME_PAGE}'}</code>).</p>
        <div className="flex items-center gap-1.5 mt-2 min-w-0">
          <span className="text-gray-500 text-sm font-mono shrink-0">/</span>
          <input
            value={c.more_page}
            onChange={(e) => onUpdate({ more_page: e.target.value })}
            placeholder="overview"
            aria-label="More link target slug"
            title="Slug of the page the More button opens, e.g. overview or files"
            className="glass-field font-mono flex-1 min-w-0"
          />
          {c.more_page !== DEFAULT_INSTANCE_CONTROLS.more_page && (
            <button
              type="button"
              onClick={() => onUpdate({ more_page: DEFAULT_INSTANCE_CONTROLS.more_page })}
              className="text-xs text-gray-400 hover:text-white underline shrink-0"
              title="Reset to overview"
            >
              Reset
            </button>
          )}
        </div>
        <p className="text-[11px] text-gray-500 mt-1">
          More opens <code className="font-mono text-sky-300 break-all">/{(c.more_page.trim().replace(/^\/+|\/+$/g, '') || DEFAULT_INSTANCE_CONTROLS.more_page)}</code>. Use a page Path, a built-in (overview, ports, sftp, files, terminal, automation, env), or a control page path configured above. Unknown slugs fall back to Overview.
        </p>
        {!moreKnown && (
          <p className="text-[11px] text-amber-300 bg-amber-950/30 border border-amber-700/30 rounded-md px-2.5 py-1.5 mt-1.5">
            No enabled page with path <code className="font-mono">/{moreSlug}</code> here{pageSlugs ? '' : ' (page list unavailable)'} — More will fall back to Overview. Import it under Pages or use a built-in slug.
          </p>
        )}
      </div>

      <p className="text-[11px] text-gray-500">
        Empty / old templates allow everything. Saved per template and snapshotted into each new instance on deploy — existing instances keep their own copy.
        Current: {isCustomNote(c)}
      </p>

      <Modal
        open={iconPage !== null}
        onClose={() => setIconPage(null)}
        title={`Page icon${iconPage ? ` — ${controlPageLabel(c, iconPage)}` : ''}`}
        maxWidth="max-w-2xl"
        footer={
          <button
            type="button"
            onClick={() => setIconPage(null)}
            className="px-3 py-2 rounded-lg bg-white/10 hover:bg-white/20 text-sm text-white"
          >
            Done
          </button>
        }
      >
        {iconPage && iconCfg && (
          <>
            <div>
              <p className={labelCls}>Preset icons</p>
              <div className="grid grid-cols-4 sm:grid-cols-6 gap-2">
                {ICON_PRESETS.map((preset) => {
                  const selected = iconCfg.icon_svg === preset.svg;
                  return (
                    <button
                      key={preset.label}
                      type="button"
                      onClick={() => updatePage(iconPage, { icon_svg: preset.svg })}
                      className={`flex flex-col items-center gap-1 rounded-md border px-2 py-2 transition ${
                        selected
                          ? 'border-sky-400/70 bg-sky-500/15 text-sky-200'
                          : 'border-white/10 bg-white/[0.03] text-gray-300 hover:border-white/25 hover:text-white'
                      }`}
                      title={preset.label}
                    >
                      <span className="flex items-center justify-center w-5 h-5">
                        {preset.svg ? pageIconNode(preset.svg) : <span className="text-xs">—</span>}
                      </span>
                      <span className="text-[10px] leading-none truncate max-w-full">{preset.label}</span>
                    </button>
                  );
                })}
              </div>
            </div>

            <div>
              <p className={labelCls}>Tint</p>
              <div className="flex items-center gap-2 flex-wrap">
                {COLOR_SWATCHES.map((swatch) => {
                  const selected = (iconCfg.icon_color || '') === swatch.value;
                  return (
                    <button
                      key={swatch.label}
                      type="button"
                      onClick={() => updatePage(iconPage, { icon_color: swatch.value })}
                      className={`w-8 h-8 rounded-full border-2 transition ${
                        selected ? 'border-white scale-110' : 'border-white/20 hover:border-white/60'
                      }`}
                      style={{ background: swatch.value || 'repeating-conic-gradient(#555 0% 25%, #333 0% 50%) 50% / 8px 8px' }}
                      title={swatch.label}
                      aria-label={swatch.label}
                    />
                  );
                })}
                <input
                  value={iconCfg.icon_color}
                  onChange={(e) => updatePage(iconPage, { icon_color: e.target.value })}
                  placeholder="#38bdf8"
                  aria-label="Page icon tint (CSS color)"
                  className="glass-field font-mono w-28"
                />
              </div>
            </div>

            <label className="block">
              <span className={labelCls}>Custom SVG</span>
              <textarea
                value={iconCfg.icon_svg}
                onChange={(e) => updatePage(iconPage, { icon_svg: e.target.value })}
                rows={4}
                spellCheck={false}
                placeholder={'<svg viewBox="0 0 24 24">…</svg> or inner paths'}
                className="glass-field font-mono w-full text-xs"
              />
              <span className="block text-[11px] text-gray-500 mt-1">
                Leave empty for the built-in icon. Accepts a full <code className="font-mono">{'<svg>'}</code> or inner SVG markup; scripts and event handlers are stripped.
              </span>
            </label>

            <div
              className="flex items-center gap-2 rounded-md border border-white/10 bg-black/30 px-3 py-2"
              style={{ color: iconCfg.icon_color || '#94a3b8' }}
            >
              <span className="flex items-center justify-center w-7 h-7 rounded-md border border-white/15 bg-white/5">
                {pageIconNode(iconCfg.icon_svg)}
              </span>
              <span className="text-sm text-gray-200 truncate">{iconCfg.label || pageConfig(iconPage).label}</span>
              <span className="text-[11px] text-gray-500 font-mono truncate">/{(normalizeControlPageSlug(iconCfg.slug) || DEFAULT_CONTROL_PAGES[iconPage].slug)}</span>
            </div>
          </>
        )}
      </Modal>
    </div>
  );
};

function isCustomNote(c: InstanceControls): string {
  const d = DEFAULT_INSTANCE_CONTROLS;
  const off = (Object.keys(d) as (keyof InstanceControls)[])
    .filter((k) => k !== 'shortcuts')
    .filter((k) => c[k] !== d[k])
    .map(String);
  const pages = CONTROL_PAGE_KEYS.filter((key) => isControlPageCustom(c, key)).map((key) => `${key} page`);
  const all = [...off, ...pages];
  if (all.length === 0) return 'allow-all (nothing restricted)';
  return `${all.length} restriction${all.length === 1 ? '' : 's'}: ${all.join(', ')}`;
}
