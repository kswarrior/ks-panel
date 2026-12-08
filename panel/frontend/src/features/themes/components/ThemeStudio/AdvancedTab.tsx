import React, { useMemo, useState } from 'react';
import GlassCard from '@/shared/components/ui/Card';
import { ColorField, Label, Select, Text } from '@/theme/studioControls';
import { useThemeStore } from '@/shared/stores/themeStore';
import { validateThemePayload } from '@/features/themes/api/themes';
import {
  auditThemeContrast,
  validateTheme,
  type ThemeIssue,
} from '@/features/themes/runtime/themeRuntime';
import type {
  Theme,
  ThemeSchemeName,
  ThemeSettingDef,
  ThemeSettingType,
  ThemeSettingValue,
} from '@/features/themes/types/theme';

interface AdvancedTabProps {
  draft: Theme;
}

const SCHEME_SECTIONS = [
  { key: 'background', field: 'color', label: 'Page background' },
  { key: 'card', field: 'background', label: 'Card background' },
  { key: 'card', field: 'text_color', label: 'Card text' },
  { key: 'typography', field: 'body_color', label: 'Body text' },
  { key: 'typography', field: 'heading_color', label: 'Heading text' },
  { key: 'accent', field: 'primary', label: 'Accent' },
] as const;

const SETTING_TYPES: Array<{ label: string; value: ThemeSettingType }> = [
  { label: 'Text', value: 'text' },
  { label: 'Colour', value: 'color' },
  { label: 'Number', value: 'number' },
  { label: 'Boolean', value: 'boolean' },
  { label: 'Select', value: 'select' },
  { label: 'Range', value: 'range' },
];

const SLOT_OPTIONS: Record<string, Array<{ label: string; value: string }>> = {
  button: [
    { label: 'Default', value: 'default' },
    { label: 'Pill', value: 'pill' },
    { label: 'Sharp', value: 'sharp' },
  ],
  card: [
    { label: 'Default', value: 'default' },
    { label: 'Flat', value: 'flat' },
    { label: 'Solid', value: 'solid' },
  ],
  header: [
    { label: 'Default', value: 'default' },
    { label: 'Minimal', value: 'minimal' },
    { label: 'Bordered', value: 'bordered' },
  ],
  sidebar: [
    { label: 'Default', value: 'default' },
    { label: 'Compact', value: 'compact' },
    { label: 'Rail', value: 'rail' },
  ],
  background: [
    { label: 'Theme', value: 'theme' },
    { label: 'Solid', value: 'solid' },
    { label: 'Aurora', value: 'aurora' },
  ],
};

function defaultForType(type: ThemeSettingType): ThemeSettingValue {
  if (type === 'number' || type === 'range') return 0;
  if (type === 'boolean') return false;
  return '';
}

function parseOptions(raw: string): Array<{ label: string; value: string }> {
  return raw
    .split(',')
    .map((part) => part.trim())
    .filter(Boolean)
    .map((part) => {
      const [label, value] = part.split(':').map((s) => s.trim());
      return value ? { label, value } : { label: part, value: part };
    });
}

const IssueList: React.FC<{ issues: ThemeIssue[] }> = ({ issues }) => {
  if (issues.length === 0) return null;
  return (
    <ul className="space-y-1 text-xs">
      {issues.map((issue, i) => (
        <li
          key={`${issue.path}-${i}`}
          className={issue.level === 'error' ? 'text-red-300' : 'text-amber-300'}
        >
          <span className="font-mono text-gray-500">{issue.path || 'theme'}: </span>
          {issue.message}
        </li>
      ))}
    </ul>
  );
};

export const AdvancedTab: React.FC<AdvancedTabProps> = ({ draft }) => {
  const replaceDraft = useThemeStore((s) => s.replaceDraft);
  const localThemes = useThemeStore((s) => s.themes);
  const globalThemes = useThemeStore((s) => s.globalThemes);
  const [serverIssues, setServerIssues] = useState<ThemeIssue[]>([]);
  const [serverState, setServerState] = useState<'idle' | 'checking' | 'ok' | 'error'>('idle');

  const parentOptions = useMemo(() => {
    const seen = new Set<string>();
    const out = [{ label: 'No parent (standalone theme)', value: '' }];
    for (const t of [...localThemes, ...globalThemes]) {
      if (!t.id || t.id === draft.id || seen.has(t.id)) continue;
      seen.add(t.id);
      out.push({ label: `${t.name} (${t.id})`, value: t.id });
    }
    return out;
  }, [localThemes, globalThemes, draft.id]);

  const localIssues = useMemo(() => {
    const issues = validateTheme(draft, { requireId: false });
    if (draft.parent_id && ![...localThemes, ...globalThemes].some((t) => t.id === draft.parent_id)) {
      issues.push({ level: 'warning', path: 'parent_id', message: 'Parent theme not found in this library' });
    }
    return issues;
  }, [draft, localThemes, globalThemes]);

  const contrast = useMemo(() => auditThemeContrast(draft), [draft]);
  const contrastFailures = contrast.filter((c) => !c.pass && c.ratio != null);

  const update = (patch: Partial<Theme>) => replaceDraft({ ...draft, ...patch });

  const setSchemeValue = (mode: ThemeSchemeName, section: string, field: string, value: string) => {
    const schemes = { ...(draft.schemes || {}) };
    const overrides = { ...((schemes as any)[mode] || {}) };
    overrides[section] = { ...(overrides[section] || {}), [field]: value };
    (schemes as any)[mode] = overrides;
    update({ schemes });
  };

  const clearScheme = (mode: ThemeSchemeName) => {
    const schemes = { ...(draft.schemes || {}) };
    delete (schemes as any)[mode];
    update({ schemes: Object.keys(schemes).length ? schemes : undefined });
  };

  const schema: ThemeSettingDef[] = draft.settings_schema || [];
  const setSchema = (next: ThemeSettingDef[]) => update({ settings_schema: next });
  const updateSetting = (index: number, patch: Partial<ThemeSettingDef>) => {
    const next = schema.map((def, i) => (i === index ? { ...def, ...patch } : def));
    setSchema(next);
  };

  const runServerValidation = async () => {
    setServerState('checking');
    setServerIssues([]);
    try {
      const result = await validateThemePayload({
        id: draft.id || 'draft-theme',
        name: draft.name || 'Draft theme',
        description: draft.description || '',
        spec: draft,
      });
      setServerIssues([
        ...result.errors.map((message) => ({ level: 'error' as const, path: 'server', message })),
        ...result.warnings.map((message) => ({ level: 'warning' as const, path: 'server', message })),
      ]);
      setServerState(result.valid ? 'ok' : 'error');
    } catch (e: any) {
      setServerState('error');
      setServerIssues([{ level: 'error', path: 'server', message: e?.message || 'Validation request failed' }]);
    }
  };

  return (
    <div className="space-y-4">
      <GlassCard variant="form" className="space-y-4">
        <Label
          label="Inheritance"
          hint="A child theme stores only the fields it changes; everything else is resolved from this parent at render time."
        />
        <Select
          label="Parent theme"
          value={draft.parent_id || ''}
          options={parentOptions}
          onChange={(v) => update({ parent_id: v || undefined })}
        />
        {draft.parent_id && (
          <p className="text-xs text-gray-400">
            Saving stores a sparse override. Delete this theme's parent to make it standalone and store every field.
          </p>
        )}
      </GlassCard>

      <GlassCard variant="form" className="space-y-4">
        <Label label="Compatibility" hint="Checked on install and save. Older panels refuse a theme that requires a newer panel." />
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <Text
            label="Minimum panel version"
            value={draft.compatibility?.min_panel_version || ''}
            placeholder="1.0.408"
            onChange={(v) => update({ compatibility: { ...(draft.compatibility || {}), min_panel_version: v } })}
          />
          <Text
            label="Maximum tested panel version"
            value={draft.compatibility?.max_panel_version || ''}
            placeholder="2.0.0"
            onChange={(v) => update({ compatibility: { ...(draft.compatibility || {}), max_panel_version: v } })}
          />
        </div>
      </GlassCard>

      <GlassCard variant="form" className="space-y-4">
        <div className="flex items-center justify-between gap-3">
          <Label label="Colour schemes" hint="Light/dark token overlays. The user's scheme preference picks one; missing modes fall back to default." />
          <Select
            label="Default scheme"
            value={draft.default_scheme || 'system'}
            options={[
              { label: 'Follow system', value: 'system' },
              { label: 'Light', value: 'light' },
              { label: 'Dark', value: 'dark' },
            ]}
            onChange={(v) => update({ default_scheme: v as Theme['default_scheme'] })}
          />
        </div>
        {(['light', 'dark'] as const).map((mode) => (
          <div key={mode} className="rounded-lg border border-white/10 bg-black/20 p-3 space-y-3">
            <div className="flex items-center justify-between">
              <span className="text-sm font-medium text-gray-200 capitalize">{mode} scheme</span>
              <button
                type="button"
                onClick={() => clearScheme(mode)}
                className="text-xs text-gray-400 hover:text-red-300 transition-colors"
              >
                Clear
              </button>
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              {SCHEME_SECTIONS.map(({ key, field, label }) => (
                <ColorField
                  key={`${mode}-${key}-${field}`}
                  label={label}
                  value={((draft.schemes as any)?.[mode]?.[key]?.[field] as string) || ''}
                  placeholder={(draft as any)[key]?.[field] || 'inherit base theme'}
                  onChange={(v) => setSchemeValue(mode, key, field, v)}
                />
              ))}
            </div>
          </div>
        ))}
      </GlassCard>

      <GlassCard variant="form" className="space-y-4">
        <div className="flex items-center justify-between gap-3">
          <Label label="Component variants" hint="Declarative chrome options applied without touching panel components." />
          <button
            type="button"
            className="text-xs text-gray-400 hover:text-white transition-colors"
            onClick={() => update({ component_overrides: undefined })}
          >
            Reset all
          </button>
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          {Object.entries(SLOT_OPTIONS).map(([slot, options]) => (
            <Select
              key={slot}
              label={slot.charAt(0).toUpperCase() + slot.slice(1)}
              value={(draft.component_overrides as any)?.[slot] || 'default'}
              options={options}
              onChange={(v) =>
                update({
                  component_overrides: {
                    ...(draft.component_overrides || {}),
                    [slot]: v === 'default' ? undefined : (v as any),
                  },
                })
              }
            />
          ))}
        </div>
      </GlassCard>

      <GlassCard variant="form" className="space-y-4">
        <div className="flex items-center justify-between gap-3">
          <Label label="Theme settings" hint="Expose per-user controls. Each setting can emit a CSS variable or data attribute the theme stylesheet targets." />
          <button
            type="button"
            className="text-xs text-gray-400 hover:text-white transition-colors"
            onClick={() =>
              setSchema([
                ...schema,
                {
                  key: `setting_${schema.length + 1}`,
                  label: 'New setting',
                  type: 'text',
                  default: '',
                },
              ])
            }
          >
            + Add setting
          </button>
        </div>
        {schema.length === 0 && <p className="text-xs text-gray-500">No settings yet. Add one to let users tune this theme.</p>}
        {schema.map((def, index) => (
          <div key={`${def.key}-${index}`} className="rounded-lg border border-white/10 bg-black/20 p-3 space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <Text label="Key" value={def.key} onChange={(v) => updateSetting(index, { key: v })} mono />
              <Text label="Label" value={def.label} onChange={(v) => updateSetting(index, { label: v })} />
              <Select
                label="Type"
                value={def.type}
                options={SETTING_TYPES}
                onChange={(v) => updateSetting(index, { type: v as ThemeSettingType, default: defaultForType(v as ThemeSettingType) })}
              />
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <Text
                label="Default"
                value={String(def.default ?? '')}
                onChange={(v) =>
                  updateSetting(index, {
                    default:
                      def.type === 'number' || def.type === 'range'
                        ? Number(v)
                        : def.type === 'boolean'
                          ? v === 'true'
                          : v,
                  })
                }
              />
              <Text
                label="CSS variable"
                value={def.css_var || ''}
                placeholder="--my-token"
                onChange={(v) => updateSetting(index, { css_var: v || undefined })}
                mono
              />
              <Text
                label="Data attribute"
                value={def.data_attr || ''}
                placeholder="density"
                onChange={(v) => updateSetting(index, { data_attr: v || undefined })}
                mono
              />
            </div>
            {def.type === 'select' && (
              <Text
                label="Options (label:value, comma separated)"
                value={(def.options || []).map((o) => `${o.label}:${o.value}`).join(', ')}
                onChange={(v) => updateSetting(index, { options: parseOptions(v) })}
                mono
              />
            )}
            {(def.type === 'number' || def.type === 'range') && (
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <Text
                  label="Minimum"
                  value={String(def.min ?? '')}
                  onChange={(v) => updateSetting(index, { min: v === '' ? undefined : Number(v) })}
                />
                <Text
                  label="Maximum"
                  value={String(def.max ?? '')}
                  onChange={(v) => updateSetting(index, { max: v === '' ? undefined : Number(v) })}
                />
              </div>
            )}
            <button
              type="button"
              className="text-xs text-gray-400 hover:text-red-300 transition-colors"
              onClick={() => setSchema(schema.filter((_, i) => i !== index))}
            >
              Remove setting
            </button>
          </div>
        ))}
      </GlassCard>

      <GlassCard variant="form" className="space-y-4">
        <Label label="Validation & accessibility" hint="Local checks run continuously. Server validation also checks inheritance cycles and compatibility." />
        <button
          type="button"
          onClick={runServerValidation}
          disabled={serverState === 'checking'}
          className="px-3 py-1.5 rounded text-sm border border-white/15 text-gray-100 hover:bg-white/10 transition disabled:opacity-60"
        >
          {serverState === 'checking' ? 'Checking…' : 'Run server validation'}
        </button>
        {serverState === 'ok' && <p className="text-xs text-emerald-300">Theme is valid on the server.</p>}
        <IssueList issues={[...localIssues, ...serverIssues]} />
        <div>
          <p className="text-sm font-medium text-gray-200 mb-1">Contrast audit</p>
          {contrastFailures.length === 0 ? (
            <p className="text-xs text-emerald-300">All readable colour pairs meet their WCAG target.</p>
          ) : (
            <ul className="space-y-1 text-xs">
              {contrastFailures.map((c) => (
                <li key={c.id} className="text-amber-300">
                  {c.label}: {c.ratio}:1 (needs {c.required}:1)
                </li>
              ))}
            </ul>
          )}
        </div>
      </GlassCard>
    </div>
  );
};
