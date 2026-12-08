import React from 'react';
import GlassCard from '@/shared/components/ui/Card';
import { Label, Select } from '@/theme/studioControls';
import { useThemeStore } from '@/shared/stores/themeStore';
import type { ThemeSettingDef, ThemeSettingValue } from '@/features/themes/types/theme';

const inputCls =
  'w-full bg-black/30 backdrop-blur-md text-white placeholder-gray-500 ' +
  'border border-white/10 rounded-md px-3 py-2 text-sm ' +
  'focus:outline-none focus:ring-2 focus:ring-white/60 focus:border-white/40 transition-colors';

function defaultsOf(schema: ThemeSettingDef[]): Record<string, ThemeSettingValue> {
  const out: Record<string, ThemeSettingValue> = {};
  for (const def of schema) out[def.key] = def.default;
  return out;
}

/**
 * Per-user controls for the theme active on this route. Rendered on the
 * Themes page (and safe to drop anywhere) only when the resolved theme
 * declares settings_schema or safe mode is active. Values are clamped by the
 * shared runtime + server; global themes persist to /api/me/theme-settings,
 * LOCAL themes to localStorage.
 */
const ThemeSettingsPanel: React.FC = () => {
  const theme = useThemeStore((s) => s.active());
  const stored = useThemeStore((s) => s.settingsFor(theme.id));
  const setThemeSetting = useThemeStore((s) => s.setThemeSetting);
  const resetThemeSettings = useThemeStore((s) => s.resetThemeSettings);
  const safeMode = useThemeStore((s) => s.safeMode);
  const safeModeReason = useThemeStore((s) => s.safeModeReason);
  const disableSafeMode = useThemeStore((s) => s.disableSafeMode);
  const schemePreference = useThemeStore((s) => s.schemePreference);
  const setSchemePreference = useThemeStore((s) => s.setSchemePreference);

  const schema = theme.settings_schema || [];
  if (schema.length === 0 && !safeMode) return null;

  const values = { ...defaultsOf(schema), ...stored };

  return (
    <GlassCard variant="form" className="space-y-4 mb-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-sm font-semibold text-gray-100">Customize “{theme.name}”</h2>
          <p className="text-xs text-gray-400">
            Personal settings for the theme currently applied here. They never change the shared theme.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <span className="text-xs text-gray-400">Colour scheme</span>
          <select
            value={schemePreference}
            onChange={(e) => setSchemePreference(e.target.value as 'light' | 'dark' | 'system')}
            className="glass-field text-xs"
            aria-label="Colour scheme preference"
          >
            <option value="system">System</option>
            <option value="light">Light</option>
            <option value="dark">Dark</option>
          </select>
        </div>
      </div>

      {safeMode && (
        <div className="rounded-lg border border-amber-400/30 bg-amber-500/10 p-3 space-y-2">
          <p className="text-xs text-amber-200">
            Safe theme mode is ON. The built-in default is painted and custom CSS, schemes, settings and variants are skipped.
            {safeModeReason ? ` Reason: ${safeModeReason}` : ''}
          </p>
          <button
            type="button"
            onClick={() => disableSafeMode()}
            className="px-3 py-1.5 rounded text-xs border border-amber-300/40 text-amber-100 hover:bg-amber-400/10 transition"
          >
            Disable safe mode and re-enable themes
          </button>
        </div>
      )}

      {schema.length > 0 && (
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          {schema.map((def) => {
            const value = values[def.key];
            if (def.type === 'boolean') {
              return (
                <label key={def.key} className="flex items-center justify-between gap-3 rounded-lg border border-white/10 bg-black/20 px-3 py-2">
                  <span className="text-sm text-gray-200">{def.label || def.key}</span>
                  <input
                    type="checkbox"
                    checked={!!value}
                    onChange={(e) => setThemeSetting(theme.id, def.key, e.target.checked)}
                    className="h-4 w-4 accent-white"
                  />
                </label>
              );
            }
            if (def.type === 'select') {
              return (
                <Select
                  key={def.key}
                  label={def.label || def.key}
                  value={String(value ?? '')}
                  options={(def.options || []).map((o) => ({ label: o.label, value: o.value }))}
                  onChange={(v) => setThemeSetting(theme.id, def.key, v)}
                />
              );
            }
            if (def.type === 'number' || def.type === 'range') {
              return (
                <div key={def.key}>
                  <div className="flex items-center justify-between mb-1">
                    <span className="text-sm font-medium text-gray-200">{def.label || def.key}</span>
                    <span className="text-xs text-gray-400 tabular-nums">{String(value ?? '')}</span>
                  </div>
                  <input
                    type="range"
                    min={def.min ?? 0}
                    max={def.max ?? 100}
                    step={def.step ?? 1}
                    value={Number(value ?? def.default)}
                    onChange={(e) => setThemeSetting(theme.id, def.key, Number(e.target.value))}
                    className="w-full accent-white"
                  />
                </div>
              );
            }
            if (def.type === 'color') {
              return (
                <div key={def.key}>
                  <Label label={def.label || def.key} />
                  <div className="flex items-center gap-2">
                    <input
                      type="color"
                      value={/^#[0-9a-f]{6}$/i.test(String(value)) ? String(value) : '#000000'}
                      onChange={(e) => setThemeSetting(theme.id, def.key, e.target.value)}
                      className="h-9 w-12 rounded border border-white/10 bg-transparent"
                      aria-label={`${def.label || def.key} colour`}
                    />
                    <input
                      value={String(value ?? '')}
                      onChange={(e) => setThemeSetting(theme.id, def.key, e.target.value)}
                      className={`${inputCls} font-mono text-xs`}
                    />
                  </div>
                </div>
              );
            }
            return (
              <div key={def.key}>
                <Label label={def.label || def.key} hint={def.description} />
                <input
                  value={String(value ?? '')}
                  onChange={(e) => setThemeSetting(theme.id, def.key, e.target.value)}
                  className={inputCls}
                />
              </div>
            );
          })}
        </div>
      )}

      {schema.length > 0 && (
        <button
          type="button"
          onClick={() => resetThemeSettings(theme.id)}
          className="text-xs text-gray-400 hover:text-white transition-colors"
        >
          Reset to theme defaults
        </button>
      )}
    </GlassCard>
  );
};

export default ThemeSettingsPanel;
