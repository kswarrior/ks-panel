import React, { useEffect, useRef, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { activateMod, deactivateMod, deleteMod, getEngineStatus, getMod, getModHistory, getModLogs, getModStatus, upgradeModPackage } from '@/features/mods/api/mods';
import {
  modCapabilityMeta,
  modLifecycleMeta,
  modSourceMeta,
  type Mod,
  type ModHistoryEntry,
  type ModLogEntry,
  type ModManifestV2,
  type ModRuntimeSchedule,
  type ModStatusResponse,
} from '@/shared/types/mod';
import GlassCard from '@/shared/components/ui/Card';
import ErrorState from '@/shared/components/ui/ErrorState';
import CardMenu from '@/shared/components/ui/CardMenu/CardMenu';
import Slot, { refreshSlots } from '@/shared/components/ui/Slot';
import ModSettingsCard from '@/features/mods/components/ModSettingsCard';
import { PageActionsPill } from '@/shared/components/ui/PageActionsPill';
import { useConfirm } from '@/shared/stores/confirmStore';
import { cardTimeMs } from '@/shared/utils/cardDate';

function getErrorMessage(e: any, fallback: string): string {
  const data = e?.response?.data;
  if (typeof data === 'string' && data.trim()) return data;
  if (data && typeof data === 'object') {
    if (typeof (data as any).error === 'string') return (data as any).error;
    if (typeof (data as any).message === 'string') return (data as any).message;
    try { return JSON.stringify(data); } catch { return fallback; }
  }
  if (typeof e?.message === 'string' && e.message.trim()) return e.message;
  return fallback;
}

function relativeTime(iso: string | null | undefined): string {
  if (!iso) return '';
  const d = new Date(iso as string);
  if (isNaN(d.getTime()) || d.getFullYear() <= 1) return '';
  const s = Math.floor((Date.now() - d.getTime()) / 1000);
  if (s < 60) return `${s}s ago`;
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  if (s < 86400) return `${Math.floor(s / 3600)}h ago`;
  const days = Math.floor(s / 86400);
  return days < 30 ? `${days}d ago` : days < 365 ? `${Math.floor(days / 30)}mo ago` : `${Math.floor(days / 365)}y ago`;
}

function levelColor(level: string): string {
  const l = (level || '').toLowerCase();
  return l === 'error' ? 'text-red-300' : l === 'warn' ? 'text-amber-300' : l === 'debug' ? 'text-gray-500' : 'text-gray-300';
}

const DETAIL_TABS = [
  { key: 'overview', label: 'Overview' },
  { key: 'permissions', label: 'Permissions' },
  { key: 'settings', label: 'Settings' },
  { key: 'slots', label: 'Slots' },
  { key: 'hooks', label: 'Hooks' },
  { key: 'schedules', label: 'Schedules' },
  { key: 'history', label: 'History' },
  { key: 'logs', label: 'Logs' },
  { key: 'metadata', label: 'Metadata' },
  { key: 'diagnostics', label: 'Diagnostics' },
] as const;

type DetailTab = (typeof DETAIL_TABS)[number]['key'];

const fmtDateTime = (iso: string | null | undefined): string => {
  if (!iso) return '—';
  const d = new Date(iso);
  if (isNaN(d.getTime()) || d.getFullYear() <= 1) return '—';
  return d.toLocaleString();
};

const ModDetail: React.FC = () => {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const confirm = useConfirm();
  const [mod, setMod] = useState<Mod | null>(null);
  const [logs, setLogs] = useState<ModLogEntry[]>([]);
  const [status, setStatus] = useState<ModStatusResponse | null>(null);
  const [history, setHistory] = useState<ModHistoryEntry[]>([]);
  const [runtimeSchedules, setRuntimeSchedules] = useState<ModRuntimeSchedule[]>([]);
  const [tab, setTab] = useState<DetailTab>('overview');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [toggling, setToggling] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [upgrading, setUpgrading] = useState(false);
  const upgradeRef = useRef<HTMLInputElement | null>(null);

  const numericId = id ? Number(id) : NaN;
  const validId = Number.isFinite(numericId) && numericId > 0;

  useEffect(() => {
    let cancelled = false;
    const load = async () => {
      if (!id) return;
      if (!validId) {
        setError('Invalid mod ID');
        setLoading(false);
        return;
      }
      setLoading(true);
      setError('');
      try {
        const m = await getMod(numericId);
        if (cancelled) return;
        setMod(m);
        getModLogs(numericId).then((r) => {
          if (cancelled) return;
          setLogs(r.logs || []);
        }).catch(() => {});
        getModStatus(numericId).then((s) => {
          if (!cancelled) setStatus(s);
        }).catch(() => { if (!cancelled) setStatus(null); });
        getModHistory(numericId).then((h) => {
          if (!cancelled) setHistory(h || []);
        }).catch(() => { if (!cancelled) setHistory([]); });
        getEngineStatus().then((d) => {
          if (!cancelled) setRuntimeSchedules((d.schedules || []).filter((s) => s.mod === m.slug));
        }).catch(() => { if (!cancelled) setRuntimeSchedules([]); });
      } catch (e: any) {
        if (!cancelled) setError(getErrorMessage(e, 'Failed to load mod'));
      } finally {
        if (!cancelled) setLoading(false);
      }
    };
    load();
    return () => { cancelled = true; };
  }, [id, numericId, validId]);

  const back = () => navigate('/mods');

  const handleToggle = async () => {
    if (!mod) return;
    setToggling(true);
    try {
      if (mod.active) {
        await deactivateMod(mod.id);
        setMod((p) => (p ? { ...p, active: false } : p));
        void refreshSlots();
      } else {
        const res = await activateMod(mod.id) as any;
        if (res?.pending) { alert(res.message || `${res.pending} grants still pending`); return; }
        setMod((p) => (p ? { ...p, active: true } : p));
        void refreshSlots();
      }
      getModStatus(mod.id).then(setStatus).catch(() => {});
    } catch (e: any) {
      alert(getErrorMessage(e, 'Failed to toggle mod'));
    } finally {
      setToggling(false);
    }
  };

  const handleUpgradeFile = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file || !mod) return;
    setUpgrading(true);
    try {
      const updated = await upgradeModPackage(mod.id, file);
      setMod(updated);
      void refreshSlots();
      alert(`Upgraded "${updated.name}" to v${updated.version}. New or changed capabilities are pending approval.`);
    } catch (err: any) {
      alert(getErrorMessage(err, 'Upgrade failed'));
    } finally {
      setUpgrading(false);
    }
  };

  const handleDelete = async () => {
    if (!mod) return;
    if (!(await confirm({ title: 'Delete mod', message: `Delete mod "${mod.name}"? This cannot be undone.`, tone: 'danger', confirmLabel: 'Delete' }))) return;
    setDeleting(true);
    try {
      await deleteMod(mod.id);
      void refreshSlots();
      navigate('/mods');
    } catch (e: any) {
      alert(getErrorMessage(e, 'Delete failed'));
    } finally {
      setDeleting(false);
    }
  };

  if (loading) {
    return (
      <div className="space-y-4 animate-pulse">
        <div className="h-8 w-40 bg-white/5 rounded" />
        <div className="h-32 bg-white/5 rounded-xl" />
        <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
          {[1, 2, 3].map((i) => <div key={i} className="h-20 bg-white/5 rounded-xl" />)}
        </div>
      </div>
    );
  }
  if (error) {
    return (
      <div className="space-y-4">
        <div className="flex items-center gap-3">
          <button onClick={back} className="ks-btn-header ks-icon-btn" aria-label="Back">
            <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" className="w-5 h-5"><polyline points="15 18 9 12 15 6" /></svg>
          </button>
          <h2 className="text-xl font-semibold text-white">Mod Detail</h2>
        </div>
        <ErrorState
          variant="error"
          title="Failed to load mod"
          description={error}
          retryLabel="Retry"
          onRetry={() => window.location.reload()}
          backLabel="Back"
          onBack={back}
        />
      </div>
    );
  }
  if (!mod) {
    return (
      <div className="space-y-4">
        <div className="flex items-center gap-3">
          <button onClick={back} className="ks-btn-header ks-icon-btn" aria-label="Back">
            <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" className="w-5 h-5"><polyline points="15 18 9 12 15 6" /></svg>
          </button>
          <h2 className="text-xl font-semibold text-white">Mod Detail</h2>
        </div>
        <ErrorState variant="not-found" title="Mod not found" backLabel="Back" onBack={back} />
      </div>
    );
  }

  const caps = mod.permissions || [];
  const pending = mod.pending ?? caps.filter((c) => !c.granted).length;
  const src = modSourceMeta(mod.source);
  const recent = logs.slice(-20).reverse();
  const meta = (mod.manifest || {}) as Partial<ModManifestV2>;
  const slots = meta.slots || [];
  const hooks = meta.hooks || [];
  const schedules = meta.schedules || [];
  const lifecycleMeta = status ? modLifecycleMeta(status.state) : undefined;
  const declaredPermissions = Array.isArray(meta.permissionsDeclared) ? meta.permissionsDeclared : [];
  const external = (raw?: string): string | undefined => {
    if (!raw) return undefined;
    try {
      const u = new URL(raw);
      return u.protocol === 'http:' || u.protocol === 'https:' ? u.toString() : undefined;
    } catch {
      return undefined;
    }
  };
  const homepage = external(meta.homepage);
  const icon = external(meta.icon);
  const screenshots = (meta.screenshots || []).map(external).filter((u): u is string => !!u);
  const tags = meta.tags || [];
  const hasMeta = !!(meta.publisher || meta.license || homepage || icon || screenshots.length || tags.length || meta.changelog);

  const tabCount = (key: DetailTab): number | undefined => {
    switch (key) {
      case 'permissions': return caps.length;
      case 'slots': return slots.length;
      case 'hooks': return hooks.length;
      case 'schedules': return schedules.length;
      case 'history': return history.length;
      case 'logs': return logs.length;
      default: return undefined;
    }
  };

  return (
    <div className="space-y-4">
      <PageActionsPill>
        <CardMenu
          ariaLabel={`Actions for mod ${mod.name}`}
          items={[
            { key: 'studio', label: 'Edit in Studio', tone: 'default' },
            { key: 'upgrade', label: upgrading ? 'Upgrading…' : 'Upgrade package', tone: 'default', disabled: upgrading || mod.active },
            { key: 'toggle', label: toggling ? '…' : mod.active ? 'Deactivate' : 'Activate', tone: mod.active ? 'danger' : 'default' },
            { key: 'delete', label: deleting ? 'Deleting…' : 'Delete', tone: 'danger' },
          ]}
          onSelect={(k) => {
            if (k === 'studio') navigate('/mods/studio');
            if (k === 'upgrade') upgradeRef.current?.click();
            if (k === 'toggle') handleToggle();
            if (k === 'delete') handleDelete();
          }}
        />
      </PageActionsPill>

      <GlassCard className="p-4">
        <div className="flex-1 min-w-0">
          <h2 className="text-xl font-semibold text-white truncate flex items-center gap-2 flex-wrap">
            {mod.name}
            <span className="font-mono text-xs text-gray-400">v{mod.version}</span>
            {lifecycleMeta
              ? <span className={`text-[10px] uppercase tracking-wide px-1.5 py-0.5 rounded-md border inline-flex items-center gap-1 ${lifecycleMeta.badge}`}><span className={`w-1.5 h-1.5 rounded-full ${lifecycleMeta.dot}`} aria-hidden="true" />{lifecycleMeta.label}</span>
              : mod.active
                ? <span className="text-[10px] uppercase tracking-wide px-1.5 py-0.5 rounded-md border bg-emerald-900/30 border-emerald-700/30 text-emerald-200">Active</span>
                : <span className="text-[10px] uppercase tracking-wide px-1.5 py-0.5 rounded-md border bg-white/5 border-white/10 text-gray-300">Inactive</span>}
            {src ? <span className={`text-[10px] uppercase tracking-wide px-1.5 py-0.5 rounded-md border ${src.badge}`}>{src.label}</span> : mod.source ? <span className="text-[10px] uppercase tracking-wide px-1.5 py-0.5 rounded-md border bg-white/5 border-white/10 text-gray-300">{mod.source}</span> : null}
            {pending > 0 ? <span className="text-[10px] uppercase tracking-wide px-1.5 py-0.5 rounded-md border bg-amber-900/30 border-amber-700/30 text-amber-200">{pending} pending</span> : null}
          </h2>
          <p className="text-xs text-gray-500 truncate mt-1">ID {mod.id} · {mod.slug}{cardTimeMs(mod.created_at) ? <> · {relativeTime(mod.created_at)}</> : null}</p>
          {mod.description && <p className="text-sm text-gray-300 mt-1">{mod.description}</p>}
        </div>
      </GlassCard>

      {status?.reason && (
        <div className={`text-xs rounded-lg border px-3 py-2 ${status.state === 'error' || status.state === 'incompatible' ? 'border-red-900/40 bg-red-900/20 text-red-200' : status.state === 'blocked' || status.state === 'pending' ? 'border-amber-900/40 bg-amber-900/20 text-amber-200' : 'border-white/10 bg-white/5 text-gray-300'}`}>
          {status.reason}
        </div>
      )}

      <div className="flex flex-wrap gap-1 bg-black/30 border border-white/10 rounded-md p-1" role="tablist" aria-label="Mod detail sections">
        {DETAIL_TABS.map((t) => {
          const n = tabCount(t.key);
          return (
            <button
              key={t.key}
              role="tab"
              aria-selected={tab === t.key}
              onClick={() => setTab(t.key)}
              className={`ks-tab px-3 py-1.5 rounded text-xs flex items-center gap-1.5 ${tab === t.key ? 'ks-tab-active' : ''}`}
            >
              {t.label}
              {n != null && n > 0 && <span className="text-[10px] opacity-70">{n}</span>}
            </button>
          );
        })}
      </div>

      {tab === 'overview' && (
        <>
          <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
            <GlassCard className="p-3">
              <h4 className="text-xs uppercase tracking-wide text-gray-500">Details</h4>
              <div className="mt-2 space-y-1.5 text-sm">
                <div className="flex justify-between gap-2"><span className="text-gray-400">Slug</span><span className="text-white font-mono text-xs">{mod.slug}</span></div>
                <div className="flex justify-between gap-2"><span className="text-gray-400">Engine</span><span className="text-white text-xs">v{mod.engine_version ?? meta.engineVersion ?? 1}</span></div>
                <div className="flex justify-between gap-2"><span className="text-gray-400">Package</span><span className="text-white text-xs">{mod.package_size ? `${(mod.package_size / 1024).toFixed(1)} KiB` : '—'}</span></div>
                <div className="flex justify-between gap-2"><span className="text-gray-400">Lifecycle</span><span className="text-white text-xs">{lifecycleMeta?.label || '—'}</span></div>
              </div>
            </GlassCard>
            <GlassCard className="p-3">
              <h4 className="text-xs uppercase tracking-wide text-gray-500">Capabilities · {caps.length}</h4>
              <div className="mt-2 space-y-1.5 text-sm">
                {caps.length === 0 && <p className="text-gray-500 text-xs">No capabilities requested.</p>}
                {caps.map((c) => (
                  <div key={c.id} className="flex justify-between gap-2">
                    <span className="text-gray-300 text-xs truncate">{modCapabilityMeta(c.capability)?.label || c.capability} · {c.access_level}</span>
                    <span className={c.granted ? 'text-emerald-300 text-xs' : 'text-amber-300 text-xs'}>{c.granted ? 'granted' : 'pending'}</span>
                  </div>
                ))}
              </div>
            </GlassCard>
            <GlassCard className="p-3">
              <h4 className="text-xs uppercase tracking-wide text-gray-500">Timeline</h4>
              <div className="mt-2 space-y-1.5 text-sm">
                <div className="flex justify-between gap-2"><span className="text-gray-400">Created</span><span className="text-white text-xs" title={mod.created_at}>{relativeTime(mod.created_at) || '—'}</span></div>
                <div className="flex justify-between gap-2"><span className="text-gray-400">Updated</span><span className="text-white text-xs" title={mod.updated_at}>{relativeTime(mod.updated_at) || '—'}</span></div>
                <div className="pt-1 flex gap-2">
                  <button onClick={handleToggle} disabled={toggling} className="flex-1 px-3 py-1.5 text-xs rounded-md bg-white text-black hover:bg-gray-200 disabled:opacity-50">{mod.active ? 'Deactivate' : 'Activate'}</button>
                  <button onClick={() => navigate('/mods/studio')} className="px-3 py-1.5 text-xs rounded-md border border-white/10 bg-white/5 hover:bg-white/10 text-white">Studio</button>
                  <button onClick={() => upgradeRef.current?.click()} disabled={upgrading || mod.active} title={mod.active ? 'Deactivate before upgrading' : 'Upload a replacement .kspm'} className="px-3 py-1.5 text-xs rounded-md border border-white/10 bg-white/5 hover:bg-white/10 text-white disabled:opacity-40">{upgrading ? 'Upgrading…' : 'Upgrade'}</button>
                </div>
              </div>
            </GlassCard>
          </div>

          {hasMeta && (
            <GlassCard className="p-4">
              <h4 className="text-xs uppercase tracking-wide text-gray-500 mb-2">Marketplace snapshot</h4>
              <div className="flex flex-wrap items-center gap-2 text-xs text-gray-300">
                {icon && <img src={icon} alt="" referrerPolicy="no-referrer" className="w-8 h-8 rounded-lg object-cover border border-white/10 bg-black/30" />}
                {meta.publisher && <span>by {meta.publisher}</span>}
                {meta.license && <span className="px-1.5 py-0.5 rounded border border-white/10 bg-white/5">{meta.license}</span>}
                {tags.map((t) => <span key={t} className="text-[10px] px-1.5 py-0.5 rounded-md border border-white/10 bg-white/5 text-gray-300">{t}</span>)}
              </div>
            </GlassCard>
          )}
        </>
      )}

      {tab === 'permissions' && (
        <GlassCard className="p-4">
          <div className="flex items-center justify-between gap-2 mb-2">
            <h4 className="text-xs uppercase tracking-wide text-gray-500">Requested permissions · {caps.length}</h4>
            <span className={`text-[11px] ${pending === 0 ? 'text-emerald-300' : 'text-amber-300'}`}>{pending === 0 ? 'all approved' : `${pending} awaiting approval`}</span>
          </div>
          {caps.length === 0 ? (
            <p className="text-sm text-gray-500">This mod requested no host capabilities — safe to activate.</p>
          ) : (
            <div className="space-y-2">
              {caps.map((c) => {
                const capMeta = modCapabilityMeta(c.capability);
                const customKey = c.capability.includes(':') ? c.capability.slice(c.capability.indexOf(':') + 1) : c.capability;
                const declared = declaredPermissions.find((p: any) => p && (p.key === c.capability || p.key === customKey));
                return (
                  <div key={c.id} className="ks-card ks-form-card flex items-start gap-3 p-3 rounded-lg">
                    <span className={`mt-1 w-2 h-2 rounded-full shrink-0 ${capMeta?.dot || 'bg-gray-500'}`} aria-hidden="true" />
                    <div className="min-w-0 flex-1">
                      <p className="text-sm text-white font-medium">{capMeta?.label || c.capability}</p>
                      <p className="text-xs text-gray-400">{declared?.description || capMeta?.description || 'Manifest-declared capability.'}</p>
                      <p className="text-[11px] text-gray-500 mt-0.5 font-mono">{c.capability} · {c.access_level || '—'}</p>
                    </div>
                    <span className={`shrink-0 text-xs ${c.granted ? 'text-emerald-300' : 'text-amber-300'}`}>{c.granted ? 'granted' : 'pending'}</span>
                  </div>
                );
              })}
            </div>
          )}
          <p className="text-[11px] text-gray-500 mt-3">Approval is managed from the Mods list (“Permissions” on the card) so every activate flow passes the same grant gate.</p>
        </GlassCard>
      )}

      {tab === 'settings' && (
        <ModSettingsCard modId={mod.id} definitions={meta.settings} />
      )}

      {tab === 'slots' && (
        <GlassCard className="p-4">
          <h4 className="text-xs uppercase tracking-wide text-gray-500 mb-2">Frontend slots · {slots.length}</h4>
          {slots.length === 0 ? (
            <p className="text-sm text-gray-500">No UI slots declared.</p>
          ) : (
            <div className="space-y-2">
              {[...slots].sort((a, b) => (a.order ?? 0) - (b.order ?? 0) || a.name.localeCompare(b.name) || (a.component || '').localeCompare(b.component || '')).map((s, i) => (
                <div key={`${s.name}-${s.component}-${i}`} className="ks-card ks-form-card p-3 rounded-lg">
                  <div className="flex flex-wrap items-center gap-2 text-sm">
                    <span className="text-white font-mono text-xs">{s.name}</span>
                    <span className="text-gray-500">→</span>
                    <span className="text-gray-300 font-mono text-xs">{s.component}</span>
                    <span className="ml-auto text-[10px] px-1.5 py-0.5 rounded border border-white/10 bg-white/5 text-gray-400">order {s.order ?? 0}</span>
                  </div>
                  {s.props && Object.keys(s.props).length > 0 && (
                    <pre className="mt-2 text-[11px] font-mono bg-black/40 border border-white/10 rounded p-2 overflow-x-auto">{JSON.stringify(s.props, null, 2)}</pre>
                  )}
                </div>
              ))}
            </div>
          )}
        </GlassCard>
      )}

      {tab === 'hooks' && (
        <GlassCard className="p-4">
          <h4 className="text-xs uppercase tracking-wide text-gray-500 mb-2">Event hooks · {hooks.length}</h4>
          {hooks.length === 0 ? (
            <p className="text-sm text-gray-500">No event hooks declared.</p>
          ) : (
            <div className="space-y-2">
              {hooks.map((h, i) => (
                <div key={`${h.event}-${h.handler}-${i}`} className="ks-card ks-form-card flex flex-wrap items-center gap-2 p-3 rounded-lg text-sm">
                  <span className={`text-[10px] uppercase px-1.5 py-0.5 rounded border ${h.phase === 'pre' ? 'border-amber-700/40 bg-amber-900/20 text-amber-200' : 'border-sky-700/40 bg-sky-900/20 text-sky-200'}`}>{h.phase}</span>
                  <span className="text-white font-mono text-xs">{h.event}</span>
                  <span className="text-gray-500">→</span>
                  <span className="text-gray-300 font-mono text-xs">{h.handler}</span>
                </div>
              ))}
            </div>
          )}
        </GlassCard>
      )}

      {tab === 'schedules' && (
        <GlassCard className="p-4">
          <div className="flex items-center justify-between gap-2 mb-2">
            <h4 className="text-xs uppercase tracking-wide text-gray-500">Cron schedules · {schedules.length}</h4>
            <span className="text-[11px] text-gray-500">engine: {status?.engine_mode || 'unknown'}{status && !status.engine_enabled ? ' · disabled' : ''}</span>
          </div>
          {schedules.length === 0 ? (
            <p className="text-sm text-gray-500">No cron schedules declared. Mods otherwise run event-driven.</p>
          ) : (
            <div className="space-y-2">
              {schedules.map((s, i) => {
                const rt = runtimeSchedules.find((r) => r.name === s.name);
                return (
                  <div key={`${s.name}-${i}`} className="ks-card ks-form-card p-3 rounded-lg">
                    <div className="flex flex-wrap items-center gap-2 text-sm">
                      <span className="text-white">{s.name}</span>
                      <span className="font-mono text-xs px-1.5 py-0.5 rounded border border-white/10 bg-black/30 text-gray-300">{s.cron}</span>
                      <span className="text-gray-500">→</span>
                      <span className="text-gray-300 font-mono text-xs">{s.handler}</span>
                      {s.timezone && <span className="text-[10px] px-1.5 py-0.5 rounded border border-white/10 bg-white/5 text-gray-400">{s.timezone}</span>}
                    </div>
                    <p className="text-[11px] text-gray-500 mt-1">
                      {rt?.next_run ? <>Next run {fmtDateTime(rt.next_run)} ({relativeTime(rt.next_run)})</> : 'Registered while active; next run appears once the engine picks it up.'}
                    </p>
                  </div>
                );
              })}
            </div>
          )}
          {status?.engine_mode === 'noop' && schedules.length > 0 && (
            <p className="text-[11px] text-amber-300 mt-3">Runtime is the noop build — schedules are registered but parked until the panel is rebuilt with the Goja engine tag.</p>
          )}
        </GlassCard>
      )}

      {tab === 'history' && (
        <GlassCard className="p-4">
          <h4 className="text-xs uppercase tracking-wide text-gray-500 mb-2">Install / upgrade history · {history.length}</h4>
          {history.length === 0 ? (
            <p className="text-sm text-gray-500">No history rows recorded yet.</p>
          ) : (
            <div className="space-y-2">
              {history.map((h) => (
                <div key={h.id} className="ks-card ks-form-card p-3 rounded-lg">
                  <div className="flex flex-wrap items-center gap-2 text-sm">
                    <span className="text-white font-mono text-xs">{h.from_version || '—'} → {h.to_version || '—'}</span>
                    <span className="text-[10px] px-1.5 py-0.5 rounded border border-white/10 bg-white/5 text-gray-400">engine {h.from_engine_version} → {h.to_engine_version}</span>
                    <span className={`text-[10px] uppercase px-1.5 py-0.5 rounded border ${h.status === 'applied' || h.status === 'installed' || h.status === 'rolled_back' ? 'border-emerald-700/40 bg-emerald-900/20 text-emerald-200' : 'border-amber-700/40 bg-amber-900/20 text-amber-200'}`}>{h.status}</span>
                    <span className="ml-auto text-[11px] text-gray-500" title={h.created_at}>{relativeTime(h.created_at) || h.created_at}</span>
                  </div>
                  {h.message && <p className="text-xs text-gray-400 mt-1">{h.message}</p>}
                  {h.package_sha256 && <p className="text-[10px] text-gray-600 font-mono mt-1 truncate">sha256 {h.package_sha256}</p>}
                </div>
              ))}
            </div>
          )}
        </GlassCard>
      )}

      {tab === 'logs' && (
        <GlassCard className="p-4">
          <h4 className="text-xs uppercase tracking-wide text-gray-500 mb-2">Recent logs · {logs.length}</h4>
          {recent.length === 0 ? (
            <p className="text-sm text-gray-500">No log lines recorded for this mod.</p>
          ) : (
            <pre className="text-[11px] leading-relaxed font-mono bg-black/40 border border-white/10 rounded-lg p-3 overflow-x-auto max-h-96 overflow-y-auto">
              {recent.map((l, i) => (
                <div key={i}><span className="text-gray-500">{l.ts}</span> <span className={levelColor(l.level)}>[{l.level}]</span> <span className="text-gray-200">{l.message}</span></div>
              ))}
            </pre>
          )}
        </GlassCard>
      )}

      {tab === 'metadata' && (
        hasMeta ? (
          <GlassCard className="p-4">
            <h4 className="text-xs uppercase tracking-wide text-gray-500 mb-2">Marketplace metadata</h4>
            <div className="flex gap-4">
              {icon && <img src={icon} alt="" referrerPolicy="no-referrer" className="w-14 h-14 rounded-xl object-cover border border-white/10 bg-black/30" />}
              <div className="min-w-0 flex-1 space-y-2">
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-x-4 gap-y-1.5 text-sm">
                  {meta.publisher && <div className="flex justify-between gap-2"><span className="text-gray-400">Publisher</span><span className="text-white text-xs truncate">{meta.publisher}</span></div>}
                  {meta.license && <div className="flex justify-between gap-2"><span className="text-gray-400">License</span><span className="text-white text-xs truncate">{meta.license}</span></div>}
                  {homepage && <div className="flex justify-between gap-2"><span className="text-gray-400">Homepage</span><a href={homepage} target="_blank" rel="noopener noreferrer" className="text-sky-300 hover:text-sky-200 text-xs truncate">{homepage}</a></div>}
                </div>
                {tags.length > 0 && (
                  <div className="flex flex-wrap gap-1.5">
                    {tags.map((t) => <span key={t} className="text-[10px] px-1.5 py-0.5 rounded-md border border-white/10 bg-white/5 text-gray-300">{t}</span>)}
                  </div>
                )}
                {meta.changelog && <p className="text-xs text-gray-300 whitespace-pre-wrap break-words">{meta.changelog}</p>}
                {screenshots.length > 0 && (
                  <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
                    {screenshots.map((u) => <img key={u} src={u} alt="" referrerPolicy="no-referrer" className="w-full h-20 rounded-lg object-cover border border-white/10 bg-black/30" />)}
                  </div>
                )}
              </div>
            </div>
          </GlassCard>
        ) : (
          <GlassCard className="p-4">
            <p className="text-sm text-gray-500">This manifest declares no marketplace metadata (publisher, license, homepage, tags, screenshots, changelog).</p>
          </GlassCard>
        )
      )}

      {tab === 'diagnostics' && (
        <div className="space-y-3">
          <GlassCard className="p-4">
            <h4 className="text-xs uppercase tracking-wide text-gray-500 mb-2">Derived status</h4>
            {!status ? (
              <p className="text-sm text-gray-500">Status endpoint unavailable.</p>
            ) : (
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-x-4 gap-y-1.5 text-sm">
                <div className="flex justify-between gap-2"><span className="text-gray-400">State</span><span className="text-white text-xs">{status.state}</span></div>
                <div className="flex justify-between gap-2"><span className="text-gray-400">Reason</span><span className="text-white text-xs truncate" title={status.reason}>{status.reason || '—'}</span></div>
                <div className="flex justify-between gap-2"><span className="text-gray-400">Engine</span><span className="text-white text-xs">{status.engine_mode} · {status.engine_enabled ? 'enabled' : 'disabled'}</span></div>
                <div className="flex justify-between gap-2"><span className="text-gray-400">Grants pending</span><span className="text-white text-xs">{status.grants_pending}</span></div>
                <div className="flex justify-between gap-2"><span className="text-gray-400">Checked</span><span className="text-white text-xs" title={status.checked_at}>{relativeTime(status.checked_at) || status.checked_at}</span></div>
                <div className="flex justify-between gap-2"><span className="text-gray-400">Runtime</span><span className="text-white text-xs">{status.runtime ? `${status.runtime.state}${status.runtime.last_error ? ` — ${status.runtime.last_error}` : ''}` : 'not tracked'}</span></div>
                {(status.dependencies || []).map((d, i) => (
                  <div key={`dep-${i}`} className="flex justify-between gap-2 sm:col-span-2"><span className="text-amber-300 text-xs">dependency</span><span className="text-amber-200 text-xs">{d.mod} requires {d.requires}{d.reason ? ` · ${d.reason}` : ''}</span></div>
                ))}
                {(status.conflicts || []).map((c, i) => (
                  <div key={`conf-${i}`} className="flex justify-between gap-2 sm:col-span-2"><span className="text-amber-300 text-xs">conflict</span><span className="text-amber-200 text-xs">{c}</span></div>
                ))}
              </div>
            )}
          </GlassCard>
          <GlassCard className="p-4">
            <h4 className="text-xs uppercase tracking-wide text-gray-500 mb-2">Manifest</h4>
            <details>
              <summary className="text-xs text-gray-400 cursor-pointer select-none">Show raw manifest JSON</summary>
              <pre className="mt-2 text-[11px] leading-relaxed font-mono bg-black/40 border border-white/10 rounded-lg p-3 overflow-x-auto max-h-96 overflow-y-auto">{JSON.stringify(mod.manifest ?? null, null, 2)}</pre>
            </details>
          </GlassCard>
        </div>
      )}

      <input ref={upgradeRef} type="file" accept=".kspm,.zip,application/zip" className="hidden" onChange={handleUpgradeFile} />

      <div className="flex gap-2">
        <button onClick={() => navigate('/mods/studio')} className="px-4 py-2 text-sm rounded-lg bg-white text-black hover:bg-gray-200">Edit in Studio</button>
        <button onClick={handleDelete} disabled={deleting} className="px-4 py-2 text-sm rounded-lg border border-red-900/40 bg-red-900/20 hover:bg-red-900/30 text-red-200 disabled:opacity-50">{deleting ? 'Deleting…' : 'Delete'}</button>
        <button onClick={back} className="ml-auto px-4 py-2 text-sm rounded-lg border border-white/10 bg-white/5 hover:bg-white/10 text-gray-300">Back to mods</button>
      </div>

      {/* Mod Engine v2 injection point: active mods that declared
          "admin.mods.detail.after" render below the detail page content. */}
      <Slot name="admin.mods.detail.after" context={{ modSlug: mod.slug }} />
    </div>
  );
};
export default ModDetail;
