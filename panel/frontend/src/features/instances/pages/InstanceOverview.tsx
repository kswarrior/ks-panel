// InstanceOverview.tsx — full instance page behind the floating menu's
// "More" link (route slug `overview`, a native built-in like Ports / SFTP —
// not a custom spec.pages entry).
//
// It gathers everything the floating menu holds plus full-page extras:
//   • sections: Details (one tile per fact plus a Controls card holding
//     uptime + Start / Stop / Restart / Kill — the same actions the floating
//     menu holds; the External ID tile is click-to-copy), Monitoring (live
//     CPU / RAM / disk graphs, System-page style), Manage (rename +
//     reinstall + destroy), Activity (audit trail).
//   • section selector (OverviewSectionSelect: a compact select-style
//     dropdown in the top-right, with a search field and per-section hue
//     + live markers — no card in the page body).
//
// The instance identity card (name / status / type / node · template)
// intentionally lives in the floating Instance controls menu, not here.

import React, { useEffect, useMemo, useState } from 'react';
import { Navigate, useLocation, useNavigate } from 'react-router-dom';
import { useInstance, parseConfig } from '@/shared/hooks/useInstance';
import { useVisibleInterval } from '@/shared/hooks/useVisibleInterval';
import { useLiveMetrics } from '../hooks/useLiveMetrics';
import {
  destroyInstance,
  killInstance,
  reinstallInstance,
  restartInstance,
  startInstance,
  stopInstance,
  updateInstanceIdentity,
} from '@/shared/api/admin';
import { listInstanceAudit } from '../api/instanceAdvanced';
import type { InstanceAuditRow } from '@/features/instances/types/instanceAdvanced';
import { AreaChart, DonutChart, type MetricSample } from '@/shared/components/ui/MetricsChart';
import { Sparkline, fmtBytes, fmtPct } from '@/features/system/components/SystemCharts';
import { useAuthStore } from '@/shared/stores/authStore';
import { PermissionKey, hasPermissionAny } from '@/shared/types/permissions';
import { useConfirm } from '@/shared/stores/confirmStore';
import ErrorBoundary from '@/shared/components/ui/ErrorBoundary';
import ErrorState from '@/shared/components/ui/ErrorState';
import type { OverviewSectionDef } from '../components/OverviewSectionSelect';
import { useOverviewSectionStore } from '../stores/overviewSectionStore';
import { resolveInstanceControls } from '../utils/instanceControls';
import { resolveRedirectTarget } from '@/shared/utils/instancePages';
import { sanitizeSvgIcon } from '@/shared/utils/sanitizeSvgIcon';
import { KindIcon } from '../components/InstanceFormComponents';
import { pickSince, useUptime } from '../components/InstanceInfoRow';

const STATUS_DOT: Record<string, string> = {
  running: 'bg-emerald-400',
  stopped: 'bg-gray-500',
  creating: 'bg-yellow-400',
  installing: 'bg-sky-400',
  errored: 'bg-red-400',
  install_failed: 'bg-red-400',
  destroyed: 'bg-gray-600',
};

const STATUS_LABEL: Record<string, string> = {
  running: 'Running',
  stopped: 'Stopped',
  creating: 'Creating',
  installing: 'Installing',
  errored: 'Errored',
  install_failed: 'Install failed',
  destroyed: 'Destroyed',
};

type TabId = 'details' | 'monitoring' | 'manage' | 'activity';

const TAB_META: Record<TabId, { label: string; icon: React.ReactNode }> = {
  details: {
    label: 'Details',
    icon: (
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" aria-hidden="true"><line x1="8" y1="6" x2="21" y2="6" /><line x1="8" y1="12" x2="21" y2="12" /><line x1="8" y1="18" x2="21" y2="18" /><line x1="3" y1="6" x2="3.01" y2="6" /><line x1="3" y1="12" x2="3.01" y2="12" /><line x1="3" y1="18" x2="3.01" y2="18" /></svg>
    ),
  },
  monitoring: {
    label: 'Monitoring',
    icon: (
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" aria-hidden="true"><path d="M12 20a8 8 0 1 1 8-8" /><path d="M12 12l4-4" /></svg>
    ),
  },
  manage: {
    label: 'Manage',
    icon: (
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" aria-hidden="true"><path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z" /></svg>
    ),
  },
  activity: {
    label: 'Activity',
    icon: (
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" aria-hidden="true"><circle cx="12" cy="12" r="9" /><path d="M12 7v5l3 2" /></svg>
    ),
  },
};

const TAB_ORDER: TabId[] = ['details', 'monitoring', 'manage', 'activity'];

function fmtDate(iso: string | undefined | null): string {
  if (!iso) return '—';
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? '—' : d.toLocaleString();
}

// InfoTile — one datum per card: icon tile + big value + uppercase label +
// faint hint, Home-tile aesthetic. Clickable tiles navigate (node /
// template) or copy (external ID) with a hover lift.
const InfoTile: React.FC<{
  icon: React.ReactNode;
  label: string;
  value: React.ReactNode;
  hint?: string;
  accent?: string;
  title?: string;
  onClick?: () => void;
}> = ({ icon, label, value, hint, accent = 'var(--ks-info)', title, onClick }) => {
  const body = (
    <>
      <div
        className="shrink-0 w-10 h-10 rounded-lg flex items-center justify-center border border-white/10 bg-white/5"
        style={{ color: accent }}
        aria-hidden="true"
      >
        {icon}
      </div>
      <div className="min-w-0 flex-1">
        <div style={{ color: 'var(--ks-text-heading)', fontSize: '17px', fontWeight: '600', lineHeight: '1.2' }} className="truncate">{value}</div>
        <div style={{ color: 'var(--ks-text-body)', opacity: 0.65, fontSize: '11px', textTransform: 'uppercase', letterSpacing: '0.05em', marginTop: '6px' }}>{label}</div>
        {hint && <div style={{ color: 'var(--ks-text-body)', opacity: 0.65, fontSize: '11px', marginTop: '6px' }} className="truncate" title={hint}>{hint}</div>}
      </div>
      {onClick && (
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4 shrink-0" style={{ color: 'var(--ks-muted)' }} aria-hidden="true"><path d="M9 18l6-6-6-6" /></svg>
      )}
    </>
  );
  const cls = `ks-card flex items-center gap-3 animate-slide-up ${onClick ? 'cursor-pointer hover:border-white/25 hover:-translate-y-0.5 transition-all duration-150' : ''}`;
  return onClick ? (
    <button type="button" onClick={onClick} title={title} className={`${cls} text-left w-full`}>
      {body}
    </button>
  ) : (
    <div className={cls} title={title}>
      {body}
    </div>
  );
};

const tileIcon = (inner: React.ReactNode) => (
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" className="w-5 h-5" aria-hidden="true">
    {inner}
  </svg>
);

function actionIcon(action: string): React.ReactNode {
  const icons: Record<string, React.ReactNode> = {
    start: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" style={{ color: 'var(--ks-ok)' }}><polygon points="5 3 19 12 5 21 5 3" /></svg>,
    stop: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" style={{ color: 'var(--ks-bad)' }}><rect x="6" y="6" width="12" height="12" /></svg>,
    restart: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" style={{ color: 'var(--ks-warn)' }}><path d="M23 4v6h-6" /><path d="M1 20v-6h6" /><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15" /></svg>,
    destroy: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" style={{ color: 'var(--ks-bad)' }}><polyline points="3 6 5 6 21 6" /><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" /></svg>,
    reinstall: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" style={{ color: 'var(--ks-info)' }}><path d="M23 4v6h-6" /><path d="M1 20v-6h6" /><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15" /></svg>,
    create: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" style={{ color: 'var(--ks-purple)' }}><line x1="12" y1="5" x2="12" y2="19" /><line x1="5" y1="12" x2="19" y2="12" /></svg>,
    deploy: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" style={{ color: 'var(--ks-cyan)' }}><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" /><polyline points="17 8 12 3 7 8" /><line x1="12" y1="3" x2="12" y2="15" /></svg>,
    suspend: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" style={{ color: 'var(--ks-warn)' }}><circle cx="12" cy="12" r="10" /><line x1="4.93" y1="4.93" x2="19.07" y2="19.07" /></svg>,
    unsuspend: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" style={{ color: 'var(--ks-ok)' }}><circle cx="12" cy="12" r="10" /><path d="M9 12l2 2 4-4" /></svg>,
    snapshot: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" style={{ color: 'var(--ks-pink)' }}><rect x="3" y="3" width="18" height="18" rx="2" /><circle cx="8.5" cy="8.5" r="1.5" /><path d="M21 15l-5-5L5 21" /></svg>,
  };
  const key = action.replace('_', '');
  const Icon = icons[key];
  if (Icon) return Icon;
  return <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" style={{ color: 'var(--ks-muted)' }}><circle cx="12" cy="12" r="10" /></svg>;
}

const InstanceOverview: React.FC<{ instanceId: number; section?: TabId }> = ({ instanceId, section }) => {
  const navigate = useNavigate();
  const location = useLocation();
  const confirm = useConfirm();
  const { instance, loading, error, reload } = useInstance(instanceId);
  const permissions = useAuthStore((s) => s.permissions);
  const storeActive = useOverviewSectionStore((s) => s.active) as TabId;
  const setStoreActive = useOverviewSectionStore((s) => s.setActive);
  const activeTab: TabId = section ?? storeActive;
  const setActiveTab = (id: TabId) => {
    if (!section) setStoreActive(id);
  };
  const [rename, setRename] = useState('');
  const [renameBusy, setRenameBusy] = useState(false);
  const [renameMsg, setRenameMsg] = useState('');
  const [reinstallBusy, setReinstallBusy] = useState(false);
  const [pageMsg, setPageMsg] = useState('');
  const [deleteBusy, setDeleteBusy] = useState(false);
  const [powerBusy, setPowerBusy] = useState<'start' | 'stop' | 'restart' | 'kill' | null>(null);
  const [powerErr, setPowerErr] = useState('');

  const canControl = hasPermissionAny(
    permissions,
    PermissionKey.MANAGE_INSTANCES,
    PermissionKey.INSTANCES_CONTROL,
    PermissionKey.INSTANCES_START,
    PermissionKey.INSTANCES_STOP,
    PermissionKey.INSTANCES_RESTART,
    PermissionKey.INSTANCES_KILL,
    PermissionKey.INSTANCES_REINSTALL,
    PermissionKey.INSTANCES_SUSPEND,
  );
  // Reinstall rides on its own sub-key (CONTROL implies it for legacy roles).
  const canReinstall = hasPermissionAny(
    permissions,
    PermissionKey.MANAGE_INSTANCES,
    PermissionKey.INSTANCES_CONTROL,
    PermissionKey.INSTANCES_REINSTALL,
  );
  // EDIT covers config-only mutations (rename, advanced config editor).
  // DELETE covers destroy. CONTROL covers power/lifecycle (reinstall).
  const canEdit = hasPermissionAny(
    permissions,
    PermissionKey.MANAGE_INSTANCES,
    PermissionKey.INSTANCES_EDIT,
  );
  const canDelete = hasPermissionAny(
    permissions,
    PermissionKey.MANAGE_INSTANCES,
    PermissionKey.INSTANCES_DELETE,
  );
  // Per-verb power gates — same narrowing as the floating Instance controls
  // menu (InstancePowerMenu): a role with only e.g. START sees just Start.
  const canStart = hasPermissionAny(permissions, PermissionKey.MANAGE_INSTANCES, PermissionKey.INSTANCES_CONTROL, PermissionKey.INSTANCES_START);
  const canStop = hasPermissionAny(permissions, PermissionKey.MANAGE_INSTANCES, PermissionKey.INSTANCES_CONTROL, PermissionKey.INSTANCES_STOP);
  const canRestart = hasPermissionAny(permissions, PermissionKey.MANAGE_INSTANCES, PermissionKey.INSTANCES_CONTROL, PermissionKey.INSTANCES_RESTART);
  const canKill = hasPermissionAny(permissions, PermissionKey.MANAGE_INSTANCES, PermissionKey.INSTANCES_CONTROL, PermissionKey.INSTANCES_KILL);
  // Page-action visibility reuses existing keys only — no new permission
  // keys. Template / node links need their area keys; everything mutating
  // rides on the instance control umbrella above.
  const canOpenTemplate = permissions.includes(PermissionKey.MANAGE_TEMPLATES);
  const canOpenNode = permissions.includes(PermissionKey.MANAGE_NODES);
  const [copied, setCopied] = useState(false);

  // Template allow-list for the built-in controls + overview (instance.Config
  // snapshot, allow-all default for old templates).
  const controls = useMemo(() => resolveInstanceControls(instance?.config), [instance?.config]);
  const spec = useMemo(() => parseConfig(instance?.config), [instance?.config]);
  const visibleTabs = useMemo<TabId[]>(() => {
    const all: TabId[] = TAB_ORDER.filter((id) => {
      if (id === 'details') return controls.show_details_tab;
      if (id === 'monitoring') return controls.show_monitoring_tab;
      if (id === 'manage') return controls.show_manage_tab;
      return controls.show_activity_tab;
    });
    // Fail-safe: the author hid every tab — fall back to details so the
    // page never renders an empty deck.
    return all.length > 0 ? all : (['details'] as TabId[]);
  }, [controls]);
  // Keep the active tab inside the visible set, preferring the template's
  // default tab on first load.
  useEffect(() => {
    if (!instance) return;
    if (!visibleTabs.includes(activeTab)) {
      const preferred = (controls.default_tab as TabId) || "details";
      setActiveTab(visibleTabs.includes(preferred) ? preferred : visibleTabs[0]);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [instance?.id, visibleTabs]);

  const status = instance?.status ?? '';
  const isRunning = status === 'running';

  // Keep the header live: the Controls card reloads its own row copy, so
  // silently refresh ours every 5s while mounted (paused when the tab is
  // hidden — see useVisibleInterval).
  useVisibleInterval(() => {
    void reload(true);
  }, 5000);

  // Seed the rename box from the row once it loads.
  useEffect(() => {
    if (instance) setRename(instance.display_name || '');
  }, [instance?.display_name]); // eslint-disable-line react-hooks/exhaustive-deps

  // Audit trail for this instance — lazy: fetched when the Activity tab
  // opens via the per-instance endpoint (VIEW-gated + Own-scope aware, so
  // non-admin owners see their own trail). The global /api/activity feed is
  // admin-only and truncated to the newest 100 fleet rows, which hid this
  // instance's events behind other instances' activity.
  const [audit, setAudit] = useState<InstanceAuditRow[] | null>(null);
  const [auditErr, setAuditErr] = useState('');
  const [auditLoading, setAuditLoading] = useState(false);
  useEffect(() => {
    if (activeTab !== 'activity' || !Number.isFinite(instanceId)) return;
    let dead = false;
    setAuditLoading(true);
    setAuditErr('');
    listInstanceAudit(instanceId, 100)
      .then((rows) => {
        if (dead) return;
        setAudit(Array.isArray(rows) ? rows : []);
      })
      .catch((e: any) => {
        if (dead) return;
        // The endpoint answers plain-text and JSON errors ({error}); never
        // store the raw payload — an object child crashes the render.
        const d: unknown = e?.response?.data;
        const serverMsg =
          typeof d === 'string'
            ? d
            : d && typeof (d as any).error === 'string'
              ? (d as any).error
              : '';
        setAuditErr(serverMsg || e?.message || 'Failed to load activity');
      })
      .finally(() => {
        if (!dead) setAuditLoading(false);
      });
    return () => {
      dead = true;
    };
  }, [activeTab, instanceId]);

  // Live metrics stream (shared hook — same feed the Home tiles and the
  // floating menu's status row read): history ring for graphs plus the
  // latest point for tiles. Self-sufficient — the backend serves it for
  // the built-in Overview without any custom instance page.
  const { latest: last, history: hist } = useLiveMetrics(instanceId, isRunning);

  // Uptime — same rule as the floating Instance controls menu's status row
  // (InstanceInfoRow): live container uptime when the metrics snapshot is
  // fresh, otherwise the DB started_at while running, '—' when not running.
  const uptime = useUptime(
    pickSince(instance?.started_at, instance?.updated_at, instance?.created_at),
    status,
    last?.uptime ?? null,
    last?.t ?? null,
  );

  const cpuSamples = useMemo<MetricSample[]>(
    () => hist.filter((h) => h.cpu !== null).map((h) => ({ t: h.t, v: h.cpu as number })),
    [hist],
  );
  const ramSamples = useMemo<MetricSample[]>(
    () => hist.filter((h) => h.ramPct !== null).map((h) => ({ t: h.t, v: h.ramPct as number })),
    [hist],
  );
  const recentCPU = useMemo(
    () => hist.filter((h) => h.cpu !== null).map((h) => h.cpu as number),
    [hist],
  );
  const recentRAM = useMemo(
    () => hist.filter((h) => h.ramPct !== null).map((h) => h.ramPct as number),
    [hist],
  );

  // Latest absolute byte counts ride along on the newest history point.
  const liveBytes = {
    memUsed: last?.memUsed ?? null,
    memTotal: last?.memTotal ?? null,
    diskUsed: last?.diskUsed ?? null,
    diskTotal: last?.diskTotal ?? null,
  };

  const dot = STATUS_DOT[status] || 'bg-gray-500';
  const statusLabel = STATUS_LABEL[status] || status || '—';

  const sections = useMemo<OverviewSectionDef[]>(
    () =>
      visibleTabs.map((id) => {
        const meta = TAB_META[id];
        if (id === 'details') {
          return {
            id,
            label: meta.label,
            hint: 'Facts & timestamps',
            icon: meta.icon,
            accent: '#38bdf8',
            marker: { kind: 'dot', className: dot, title: `Status: ${statusLabel}` } as const,
          };
        }
        if (id === 'monitoring') {
          return {
            id,
            label: meta.label,
            hint: isRunning ? 'Streaming live' : 'CPU · RAM · disk',
            icon: meta.icon,
            accent: '#34d399',
            marker: isRunning
              ? ({
                  kind: 'pulse',
                  title:
                    last?.cpu !== null && last?.cpu !== undefined
                      ? `CPU ${fmtPct(last.cpu)} (live)`
                      : 'Live',
                } as const)
              : undefined,
          };
        }
        if (id === 'activity') {
          return {
            id,
            label: meta.label,
            hint: 'Audit trail',
            icon: meta.icon,
            accent: '#a78bfa',
            marker:
              audit !== null
                ? ({
                    kind: 'badge',
                    text: audit.length,
                    title: `${audit.length} recorded event${audit.length === 1 ? '' : 's'}`,
                  } as const)
                : undefined,
          };
        }
        return {
          id,
          label: meta.label,
          hint: 'Rename · reinstall · destroy',
          icon: meta.icon,
          accent: '#fbbf24',
          marker: undefined,
        };
      }),
    [visibleTabs, dot, statusLabel, isRunning, last, audit],
  );

  useEffect(() => {
    useOverviewSectionStore.getState().setSections(sections);
    return () => {
      useOverviewSectionStore.getState().reset();
    };
  }, [sections]);

  if (loading) {
    return (
      <div className="glass-card rounded-xl flex items-center gap-4 animate-pulse">
        <div className="w-9 h-9 rounded-lg bg-neutral-800 shrink-0" />
        <div className="h-5 w-1/3 bg-neutral-800 rounded" />
      </div>
    );
  }
  if (!instance || error) {
    return (
      <ErrorState
        variant="not-found"
        title="Instance not found"
        description={error && error !== 'Instance not found' && error !== 'Instance not found.' ? error : undefined}
        backLabel="Back to instances"
        onBack={() => navigate('/instances')}
      />
    );
  }

  // Floating menu "More" link target: when the overview was opened via More,
  // forward to the template's configured page (default overview). Direct URL
  // visits land here normally — unknown slugs fall back to overview.
  if ((location.state as any)?.fromMore) {
    const target = resolveRedirectTarget(controls.more_page, spec);
    if (target && target !== 'overview') {
      return <Navigate to={`/instances/${instanceId}/${target}`} replace />;
    }
  }

  const displayName = instance.display_name || instance.name;
  const diskPct = last?.diskPct ?? 0;

  // Power buttons — same state-aware gating as the floating Instance controls
  // menu: stopped/errored → Start only; running → Stop + Restart + Kill;
  // transitional (creating/installing) → none.
  const isTransitional = status === 'creating' || status === 'installing';
  const showStart = !isRunning && !isTransitional && controls.allow_start && canStart;
  const showStop = isRunning && controls.allow_stop && canStop;
  const showRestart = isRunning && controls.allow_restart && canRestart;
  const showKill = isRunning && controls.allow_kill && canKill;
  const showPowerRow = showStart || showStop || showRestart || showKill;

  const runPower = async (action: 'start' | 'stop' | 'restart' | 'kill') => {
    if (!instance || powerBusy) return;
    // Template allow-list + per-verb permission gate (defense in depth — the
    // buttons are hidden too).
    if (action === 'start' && (!controls.allow_start || !canStart)) return;
    if (action === 'stop' && (!controls.allow_stop || !canStop)) return;
    if (action === 'restart' && (!controls.allow_restart || !canRestart)) return;
    if (action === 'kill' && (!controls.allow_kill || !canKill)) return;
    // Kill is forceful (SIGKILL, no graceful shutdown) — confirm first.
    if (action === 'kill') {
      const ok = await confirm({
        title: 'Kill instance',
        message: `Force-stop "${displayName}" now? Kill skips graceful shutdown — unsaved data inside the instance will be lost.`,
        tone: 'danger',
        confirmLabel: 'Kill',
      });
      if (!ok) return;
    }
    setPowerBusy(action);
    setPowerErr('');
    try {
      if (action === 'start') await startInstance(instanceId);
      else if (action === 'stop') await stopInstance(instanceId);
      else if (action === 'kill') await killInstance(instanceId);
      else await restartInstance(instanceId);
      await reload(true);
    } catch (e: any) {
      setPowerErr(e?.response?.data || e?.message || `Failed to ${action}`);
    } finally {
      setPowerBusy(null);
    }
  };



  const onRename = async () => {
    if (!canEdit || !controls.allow_rename || renameBusy) return;
    setRenameBusy(true);
    setRenameMsg('');
    try {
      await updateInstanceIdentity(instanceId, {
        display_name: rename.trim(),
        icon: instance.icon || '',
        color: instance.color || '',
      });
      await reload(true);
      setRenameMsg('Display name saved.');
    } catch (e: any) {
      setRenameMsg(e?.response?.data || e?.message || 'Failed to rename');
    } finally {
      setRenameBusy(false);
    }
  };

  const onReinstall = async () => {
    if (!canReinstall || !controls.allow_reinstall || reinstallBusy) return;
    const ok = await confirm({
      title: 'Reinstall instance',
      message: `Wipe "${displayName}" and redeploy it from the stored spec? ALL data inside the workload will be lost.`,
      tone: 'danger',
      confirmLabel: 'Reinstall',
    });
    if (!ok) return;
    setReinstallBusy(true);
    setPageMsg('');
    try {
      await reinstallInstance(instanceId);
      await reload(true);
      setPageMsg('Reinstall started — the instance is redeploying.');
    } catch (e: any) {
      setPageMsg(e?.response?.data || e?.message || 'Failed to reinstall');
    } finally {
      setReinstallBusy(false);
    }
  };

  const onDelete = async () => {
    if (!canDelete || !controls.allow_destroy || deleteBusy) return;
    const ok = await confirm({
      title: 'Destroy instance',
      message: `Destroy "${displayName}"? This runs driver destroy on the edge and removes the row.`,
      tone: 'danger',
      confirmLabel: 'Destroy',
    });
    if (!ok) return;
    setDeleteBusy(true);
    try {
      await destroyInstance(instanceId);
      navigate('/instances');
    } catch (e: any) {
      setDeleteBusy(false);
      setPageMsg(e?.response?.data || e?.message || 'Failed to destroy instance');
    }
  };

  const onCopyId = async () => {
    const text = instance.external_id || '';
    if (!text || !controls.allow_external_id_copy) return;
    try {
      if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(text);
      } else {
        const ta = document.createElement('textarea');
        ta.value = text;
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.select();
        document.execCommand('copy');
        document.body.removeChild(ta);
      }
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    } catch {
      /* clipboard denied — label stays */
    }
  };

  // Page actions used to live in the top-right pill (NodeDetail pattern).
  // The pill is intentionally gone on this page — power actions live in the
  // Details tab's Controls card and the floating menu, Edit / Template /
  // Node / Copy have in-page homes (Manage tab + Details tiles), and
  // Reinstall / Destroy live in the Manage tab's danger zone below.

  return (
    <div className="space-y-4 animate-fade-in">
      {pageMsg && (
        <div className="glass-card rounded-xl text-[13px] text-gray-300">
          <span className="break-words">{pageMsg}</span>
        </div>
      )}
      {activeTab === 'monitoring' && controls.show_monitoring_tab && (
        <ErrorBoundary label="instance-overview-monitoring">
          <>
            {/* Stat tiles */}
            <div className={`grid grid-cols-1 sm:grid-cols-3 gap-4 ${!isRunning ? 'opacity-50 pointer-events-none' : ''}`}>
              <div className="ks-stat-card rounded-xl flex flex-col gap-1 animate-slide-up">
                <div className="text-[10px] text-gray-400 uppercase tracking-wide">CPU</div>
                <div className="text-2xl font-semibold leading-none tabular-nums text-sky-300">
                  {last?.cpu !== null && last?.cpu !== undefined ? fmtPct(last.cpu) : '0%'}
                </div>
                {recentCPU.length > 1 && (
                  <div className="-mb-1 -mx-1">
                    <Sparkline values={recentCPU} color="#7dd3fc" />
                  </div>
                )}
              </div>
              <div className="ks-stat-card rounded-xl flex flex-col gap-1 animate-slide-up">
                <div className="text-[10px] text-gray-400 uppercase tracking-wide">Memory</div>
                <div className="text-2xl font-semibold leading-none tabular-nums text-emerald-300">
                  {liveBytes.memUsed !== null ? fmtBytes(liveBytes.memUsed) : '0 B'}
                </div>
                <div className="text-[10px] text-gray-500 font-mono">
                  {liveBytes.memUsed !== null && liveBytes.memTotal !== null
                    ? `${fmtBytes(liveBytes.memUsed)} / ${fmtBytes(liveBytes.memTotal)}`
                    : '0 B / 0 B'}
                </div>
                {recentRAM.length > 1 && (
                  <div className="-mb-1 -mx-1">
                    <Sparkline values={recentRAM} color="#6ee7b7" />
                  </div>
                )}
              </div>
              <div className="ks-stat-card rounded-xl flex flex-col gap-1 animate-slide-up">
                <div className="text-[10px] text-gray-400 uppercase tracking-wide">Disk</div>
                <div className="text-2xl font-semibold leading-none tabular-nums text-amber-300">
                  {liveBytes.diskUsed !== null ? fmtBytes(liveBytes.diskUsed) : '0 B'}
                </div>
                <div className="text-[10px] text-gray-500 font-mono">
                  {liveBytes.diskUsed !== null && liveBytes.diskTotal !== null
                    ? `${fmtBytes(liveBytes.diskUsed)} / ${fmtBytes(liveBytes.diskTotal)}`
                    : '0 B / 0 B'}
                </div>
              </div>
            </div>

            {/* Charts */}
            <div className="grid grid-cols-1 xl:grid-cols-3 gap-4">
              <div className="glass-card rounded-xl">
                <div className="flex items-center justify-between mb-2">
                  <div>
                    <h3 className="text-sm font-semibold text-white">CPU</h3>
                    <p className="text-[11px] text-gray-500">Live usage · warning at 80%</p>
                  </div>
                  <span className="text-[10px] text-gray-500 font-mono">
                    {last?.cpu !== null && last?.cpu !== undefined ? fmtPct(last.cpu) : '0%'}
                  </span>
                </div>
                <AreaChart samples={cpuSamples} max={100} color="#7dd3fc" unit="%" label="CPU %" threshold={80} heightClass="h-48" />
              </div>
              <div className="glass-card rounded-xl">
                <div className="flex items-center justify-between mb-2">
                  <div>
                    <h3 className="text-sm font-semibold text-white">Memory</h3>
                    <p className="text-[11px] text-gray-500">Live usage · warning at 85%</p>
                  </div>
                  <span className="text-[10px] text-gray-500 font-mono">
                    {liveBytes.memUsed !== null ? fmtBytes(liveBytes.memUsed) : '0 B'}
                  </span>
                </div>
                <AreaChart samples={ramSamples} max={100} color="#6ee7b7" unit="%" label="MEM %" threshold={85} heightClass="h-48" />
              </div>
              <div className="glass-card rounded-xl flex flex-col items-center justify-center p-4">
                <h3 className="text-sm font-semibold text-white self-start mb-2">Disk</h3>
                <DonutChart
                  pct={Math.min(100, Math.max(0, diskPct))}
                  color="#fcd34d"
                  label={`${diskPct.toFixed(1)}%`}
                  sub={
                    liveBytes.diskUsed !== null && liveBytes.diskTotal !== null
                      ? `${fmtBytes(liveBytes.diskUsed)} / ${fmtBytes(liveBytes.diskTotal)}`
                      : '0 B / 0 B'
                  }
                  warnAt={80}
                  dangerAt={92}
                  size={150}
                />
              </div>
            </div>
          </>
        </ErrorBoundary>
      )}

      {activeTab === 'details' && controls.show_details_tab && (
        <div className="space-y-4 animate-fade-in">
          {/* Instance Identity Header */}
          <div className="ks-card ks-stat-card p-4">
            <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
              <div className="flex items-center gap-4">
                <div className="shrink-0 w-10 h-10 rounded-lg flex items-center justify-center border border-white/10 bg-white/5"
                     style={instance.color ? { color: instance.color } : undefined}>
                  {instance.icon ? (
                    <span
                      className="w-5 h-5 block [&>svg]:w-5 [&>svg]:h-5 [&>svg]:block"
                      dangerouslySetInnerHTML={{ __html: sanitizeSvgIcon(instance.icon).replace(/<svg /, '<svg width="20" height="20" ') }}
                    />
                  ) : (
                    <span style={{ color: 'var(--ks-info)' }}>
                      <KindIcon kind={instance.kind} className="w-5 h-5" />
                    </span>
                  )}
                </div>
                <div className="min-w-0">
                  <h2 className="text-lg font-semibold truncate leading-tight" style={{ color: 'var(--ks-text-heading)' }}>
                    {instance.display_name || instance.name}
                  </h2>
                  <div className="flex flex-wrap items-center gap-2 mt-1.5">
                    {(() => {
                      const s = status;
                      const isRunning = s === 'running';
                      const isCreating = s === 'creating' || s === 'installing';
                      const isError = ['errored', 'install_failed', 'destroyed'].includes(s);
                      const bg = isRunning ? 'var(--ks-ok-wash)' : isCreating ? 'var(--ks-warn-wash)' : isError ? 'var(--ks-bad-wash)' : 'color-mix(in srgb, var(--ks-text-heading) 5%, transparent)';
                      const border = isRunning ? 'var(--ks-ok-line)' : isCreating ? 'var(--ks-warn-line)' : isError ? 'var(--ks-bad-line)' : 'var(--ks-card-border)';
                      const text = isRunning ? 'var(--ks-ok)' : isCreating ? 'var(--ks-warn)' : isError ? 'var(--ks-bad)' : 'var(--ks-text-heading)';
                      const ring = isRunning ? 'var(--ks-ok)' : isCreating ? 'var(--ks-warn)' : isError ? 'var(--ks-bad)' : 'var(--ks-muted)';
                      return (
                        <span
                          className="inline-flex items-center gap-1.5 px-2 py-1 rounded-full text-xs font-medium"
                          style={{ background: bg, border: '1px solid ' + border, color: text }}
                          title={`Status: ${STATUS_LABEL[s] || s || '—'}`}
                        >
                          <span className="relative flex w-2 h-2">
                            <span className="absolute inline-flex w-full h-full rounded-full opacity-60 animate-ping" style={{ backgroundColor: ring }} />
                            <span className="relative inline-flex rounded-full w-2 h-2" style={{ backgroundColor: ring }} />
                          </span>
                          {STATUS_LABEL[s] || s || '—'}
                        </span>
                      );
                    })()}
                    <span
                      className="inline-flex items-center gap-1 px-2 py-0.5 rounded border text-xs"
                      style={{
                        borderColor: 'var(--ks-card-border)',
                        background: 'color-mix(in srgb, var(--ks-text-heading) 5%, transparent)',
                        color: 'var(--ks-text-heading)',
                        opacity: 0.85,
                      }}
                    >
                      {instance.kind}
                    </span>
                  </div>
                </div>
              </div>
              {instance.template_name && (
                <div className="text-right sm:text-left min-w-0">
                  <p className="text-[10px] uppercase tracking-wide" style={{ color: 'var(--ks-text-body)', opacity: 0.65 }}>Template</p>
                  <p className="font-medium truncate max-w-[200px]" style={{ color: 'var(--ks-text-heading)' }}>{instance.template_name}</p>
                </div>
              )}
            </div>
          </div>

          {/* Info Grid */}
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-3">
            {/* Container */}
            <InfoTile
              label="Container"
              value={<span className="ks-mono text-base" style={{ color: 'var(--ks-text-heading)' }}>{instance.name}</span>}
              hint="Edge workload name"
              accent="var(--ks-purple)"
              title={instance.name}
              icon={
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" className="w-5 h-5" aria-hidden="true">
                  <path d="M20 12l-8 8-9-9V4h7z" />
                  <circle cx="7.5" cy="7.5" r="1" />
                </svg>
              }
            />

            {/* Node */}
            <InfoTile
              label="Node"
              value={instance.node_name ? (
                <>
                  <span style={{ color: 'var(--ks-text-heading)', fontWeight: 500 }}>{instance.node_name}</span>
                  <span style={{ color: 'var(--ks-text-body)', opacity: 0.65, fontSize: '12px', marginLeft: '4px' }}>#{instance.node_id}</span>
                </>
              ) : (
                <span className="ks-mono" style={{ color: 'var(--ks-text-body)', opacity: 0.65 }}>#{instance.node_id ?? '?'}</span>
              )}
              hint="Hosting edge node"
              accent="var(--ks-ok)"
              title={canOpenNode && controls.allow_node_link ? `Open node ${instance.node_name || instance.node_id}` : `Node: ${instance.node_name || instance.node_id}`}
              onClick={canOpenNode && controls.allow_node_link && Number.isFinite(instance.node_id) ? () => navigate(`/node/${instance.node_id}`) : undefined}
              icon={
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" className="w-5 h-5" aria-hidden="true">
                  <rect x="2" y="3" width="20" height="6" rx="2" />
                  <rect x="2" y="13" width="20" height="8" rx="2" />
                  <line x1="6" y1="6" x2="6.01" y2="6" />
                  <line x1="6" y1="17" x2="6.01" y2="17" />
                </svg>
              }
            />

            {/* Template */}
            <InfoTile
              label="Template"
              value={<span style={{ color: 'var(--ks-text-heading)' }}>{instance.template_name || 'deleted'}</span>}
              hint="Deployed from"
              accent="var(--ks-pink)"
              title={canOpenTemplate && controls.allow_template_link && instance.template_id ? `Open template ${instance.template_name}` : `Template: ${instance.template_name || 'deleted'}`}
              onClick={canOpenTemplate && controls.allow_template_link && instance.template_id ? () => navigate(`/template/${instance.template_id}`) : undefined}
              icon={
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" className="w-5 h-5" aria-hidden="true">
                  <rect x="3" y="3" width="18" height="18" rx="2" />
                  <line x1="3" y1="9" x2="21" y2="9" />
                  <line x1="9" y1="21" x2="9" y2="9" />
                </svg>
              }
            />

            {/* Owner */}
            <InfoTile
              label="Owner"
              value={instance.owner_name ? (
                <span style={{ color: 'var(--ks-text-heading)', fontWeight: 500 }}>{instance.owner_name}</span>
              ) : (
                <span style={{ color: 'var(--ks-text-body)', opacity: 0.65 }}>—</span>
              )}
              hint="Instance owner"
              accent="var(--ks-warn)"
              title={instance.owner_name ? `Owner: ${instance.owner_name}` : 'No owner assigned'}
              icon={
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" className="w-5 h-5" aria-hidden="true">
                  <path d="M20 21v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2" />
                  <circle cx="12" cy="7" r="4" />
                </svg>
              }
            />

            {/* External ID */}
            <InfoTile
              label="External ID"
              value={
                <span className="ks-mono text-xs break-all" style={{ color: 'var(--ks-text-heading)' }}>
                  {copied ? 'Copied!' : (instance.external_id || '—')}
                </span>
              }
              hint={instance.external_id ? (copied ? 'copied to clipboard' : controls.allow_external_id_copy ? 'driver-side ID — click to copy' : 'driver-side ID') : 'driver-side ID'}
              accent="var(--ks-faint)"
              title={instance.external_id ? (copied ? 'Copied!' : controls.allow_external_id_copy ? `Click to copy: ${instance.external_id}` : instance.external_id) : 'No external ID yet'}
              onClick={instance.external_id && controls.allow_external_id_copy ? () => void onCopyId() : undefined}
              icon={
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" className="w-5 h-5" aria-hidden="true">
                  <line x1="4" y1="9" x2="20" y2="9" />
                  <line x1="4" y1="15" x2="20" y2="15" />
                  <line x1="10" y1="3" x2="8" y2="21" />
                  <line x1="16" y1="3" x2="14" y2="21" />
                </svg>
              }
            />
          </div>

          {/* Lifecycle Timeline */}
          <div className="ks-card">
            <div className="p-5">
              <h3 className="text-xs uppercase tracking-wider mb-4 flex items-center gap-2" style={{ color: 'var(--ks-text-body)', opacity: 0.65 }}>
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" style={{ color: 'var(--ks-info)' }} aria-hidden="true">
                  <rect x="3" y="4" width="18" height="18" rx="2" />
                  <line x1="16" y1="2" x2="16" y2="6" />
                  <line x1="8" y1="2" x2="8" y2="6" />
                  <line x1="3" y1="10" x2="21" y2="10" />
                </svg>
                Lifecycle
              </h3>
              <div className="flex flex-col sm:flex-row gap-4">
                <div className="flex-1 relative pl-6 sm:pl-8 border-l" style={{ borderColor: 'var(--ks-card-border)' }}>
                  <div className="absolute left-[-5px] top-1 w-2.5 h-2.5 rounded-full" style={{ backgroundColor: 'var(--ks-purple)' }} />
                  <div className="ks-mono text-lg font-semibold leading-tight" style={{ color: 'var(--ks-text-heading)' }} title={fmtDate(instance.created_at)}>
                    {fmtDate(instance.created_at)}
                  </div>
                  <div className="text-[11px] uppercase tracking-wide mt-1" style={{ color: 'var(--ks-text-body)', opacity: 0.65 }}>Created</div>
                </div>
                <div className="flex-1 relative pl-6 sm:pl-8 border-l" style={{ borderColor: 'var(--ks-card-border)' }}>
                  <div className="absolute left-[-5px] top-1 w-2.5 h-2.5 rounded-full" style={{ backgroundColor: 'var(--ks-ok)' }} />
                  <div className="ks-mono text-lg font-semibold leading-tight" style={{ color: 'var(--ks-text-heading)' }} title={fmtDate(instance.updated_at)}>
                    {fmtDate(instance.updated_at)}
                  </div>
                  <div className="text-[11px] uppercase tracking-wide mt-1" style={{ color: 'var(--ks-text-body)', opacity: 0.65 }}>Updated</div>
                </div>
              </div>
            </div>
          </div>

          {/* Controls — the same uptime + Start / Stop / Restart / Kill actions
              the floating Instance controls menu holds. */}
          <div className="ks-card p-4">
            <h3 className="text-xs uppercase tracking-wider mb-3 flex items-center gap-2" style={{ color: 'var(--ks-text-body)', opacity: 0.65 }}>
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" style={{ color: 'var(--ks-info)' }} aria-hidden="true">
                <path d="M13 2 3 14h9l-1 8 10-12h-9l1-8z" />
              </svg>
              Controls
            </h3>
            <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
              {/* Uptime — mirrors the menu's status row: live value while
                  running, '—' otherwise. */}
              <div
                className="flex items-center gap-2"
                title={isRunning ? `Uptime: ${uptime}` : `Status: ${statusLabel} — uptime shows while running`}
              >
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" style={{ color: isRunning ? 'var(--ks-ok)' : 'var(--ks-muted)' }} aria-hidden="true">
                  <circle cx="12" cy="12" r="9" />
                  <path d="M12 7v5l3 2" />
                </svg>
                <span className="text-sm font-medium tabular-nums" style={{ color: 'var(--ks-text-heading)' }}>
                  {isRunning ? uptime : '—'}
                </span>
                <span className="text-[10px] uppercase tracking-wide" style={{ color: 'var(--ks-text-body)', opacity: 0.65 }}>
                  Uptime
                </span>
              </div>
              {showPowerRow && (
                <div className="flex flex-wrap gap-2" role="group" aria-label="Power controls">
                  {showStart && (
                    <button
                      type="button"
                      onClick={() => void runPower('start')}
                      disabled={powerBusy !== null}
                      title="Start instance"
                      aria-label="Start instance"
                      className="ks-btn-ghost px-3 py-2 text-sm font-medium inline-flex items-center gap-1.5 text-emerald-300 disabled:opacity-40 disabled:cursor-not-allowed"
                    >
                      {powerBusy === 'start' ? (
                        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4 animate-spin" aria-hidden="true"><path d="M21 12a9 9 0 1 1-6.219-8.56" /></svg>
                      ) : (
                        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" aria-hidden="true"><polygon points="5 3 19 12 5 21 5 3" /></svg>
                      )}
                      Start
                    </button>
                  )}
                  {showStop && (
                    <button
                      type="button"
                      onClick={() => void runPower('stop')}
                      disabled={powerBusy !== null}
                      title="Stop instance"
                      aria-label="Stop instance"
                      className="ks-btn-ghost px-3 py-2 text-sm font-medium inline-flex items-center gap-1.5 text-yellow-300 disabled:opacity-40 disabled:cursor-not-allowed"
                    >
                      {powerBusy === 'stop' ? (
                        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4 animate-spin" aria-hidden="true"><path d="M21 12a9 9 0 1 1-6.219-8.56" /></svg>
                      ) : (
                        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" aria-hidden="true"><rect x="6" y="6" width="12" height="12" rx="2" /></svg>
                      )}
                      Stop
                    </button>
                  )}
                  {showRestart && (
                    <button
                      type="button"
                      onClick={() => void runPower('restart')}
                      disabled={powerBusy !== null}
                      title="Restart instance"
                      aria-label="Restart instance"
                      className="ks-btn-ghost px-3 py-2 text-sm font-medium inline-flex items-center gap-1.5 text-sky-300 disabled:opacity-40 disabled:cursor-not-allowed"
                    >
                      {powerBusy === 'restart' ? (
                        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4 animate-spin" aria-hidden="true"><path d="M21 12a9 9 0 1 1-6.219-8.56" /></svg>
                      ) : (
                        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" aria-hidden="true"><path d="M23 4v6h-6" /><path d="M1 20v-6h6" /><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15" /></svg>
                      )}
                      Restart
                    </button>
                  )}
                  {showKill && (
                    <button
                      type="button"
                      onClick={() => void runPower('kill')}
                      disabled={powerBusy !== null}
                      title="Kill instance now (force-stop, skips graceful shutdown)"
                      aria-label="Kill instance"
                      className="ks-btn-ghost px-3 py-2 text-sm font-medium inline-flex items-center gap-1.5 text-red-400 disabled:opacity-40 disabled:cursor-not-allowed"
                    >
                      {powerBusy === 'kill' ? (
                        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4 animate-spin" aria-hidden="true"><path d="M21 12a9 9 0 1 1-6.219-8.56" /></svg>
                      ) : (
                        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" aria-hidden="true"><polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2" /></svg>
                      )}
                      Kill
                    </button>
                  )}
                </div>
              )}
            </div>
            {powerErr && (
              <div className="mt-3 flex items-start gap-2 rounded-md border border-red-900/40 bg-red-950/90 px-2.5 py-2 text-[11px] leading-snug text-red-200">
                <span className="min-w-0 flex-1 break-words">{powerErr}</span>
                <button
                  type="button"
                  onClick={() => setPowerErr('')}
                  aria-label="Dismiss error"
                  className="shrink-0 rounded p-0.5 text-red-300/70 hover:bg-white/10 hover:text-white transition-colors"
                >
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" className="w-3 h-3" aria-hidden="true"><line x1="18" y1="6" x2="6" y2="18" /><line x1="6" y1="6" x2="18" y2="18" /></svg>
                </button>
              </div>
            )}
          </div>
        </div>
      )}

      {activeTab === 'manage' && controls.show_manage_tab && (
        <div className="space-y-4">
          {/* Rename */}
          {controls.allow_rename && (
          <div className="ks-card">
            <h3 className="text-sm font-semibold text-white">Rename</h3>
            <p className="text-xs text-gray-500 mt-1 mb-3">
              Changes the display name shown on cards and titles. The container name (
              <span className="ks-mono">{instance.name}</span>) on the edge never changes.
            </p>
            {canEdit ? (
              <div className="flex flex-col sm:flex-row gap-2">
                <input
                  value={rename}
                  onChange={(e) => setRename(e.target.value)}
                  maxLength={128}
                  placeholder={instance.name}
                  aria-label="Display name"
                  className="ks-input flex-1"
                />
                <button
                  type="button"
                  onClick={onRename}
                  disabled={renameBusy}
                  className="ks-btn-form disabled:opacity-40 disabled:cursor-not-allowed"
                >
                  {renameBusy ? 'Saving…' : 'Save name'}
                </button>
              </div>
            ) : (
              <p className="text-xs text-gray-500">You need instance edit permission to rename.</p>
            )}
            {renameMsg && <p className="text-xs text-gray-400 mt-2">{renameMsg}</p>}
          </div>
          )}

          {/* Advanced config — replaces the old pill's "Edit advanced config" entry. */}
          {canEdit && controls.allow_edit_advanced && (
            <div className="ks-card">
              <h3 className="text-sm font-semibold text-white">Advanced config</h3>
              <p className="text-xs text-gray-500 mt-1 mb-3">
                Edit ports, env, volumes and other driver options for this instance.
              </p>
              <button
                type="button"
                onClick={() => navigate(`/instance/${instanceId}/edit`)}
                className="ks-btn-form"
              >
                Edit advanced config
              </button>
            </div>
          )}

          {/* Danger zone — replaces the old pill's Reinstall / Destroy entries. */}
          {(controls.allow_reinstall || controls.allow_destroy) && (
          <div className="ks-card border-red-500/20">
            <h3 className="text-sm font-semibold text-red-300">Danger zone</h3>
            <p className="text-xs text-gray-500 mt-1 mb-3">
              Destructive actions. Reinstall wipes the workload and redeploys it from the
              stored spec; destroy removes it from the edge and the panel.
            </p>
            {canReinstall || canDelete ? (
              <div className="flex flex-col sm:flex-row gap-2">
                {controls.allow_reinstall && canReinstall && (
                <button
                  type="button"
                  onClick={() => void onReinstall()}
                  disabled={reinstallBusy || deleteBusy}
                  className="ks-btn-form border-red-500/30 text-red-300 hover:bg-red-500/10 disabled:opacity-40 disabled:cursor-not-allowed"
                >
                  {reinstallBusy ? 'Reinstalling…' : 'Reinstall'}
                </button>
                )}
                {controls.allow_destroy && canDelete && (
                <button
                  type="button"
                  onClick={() => void onDelete()}
                  disabled={reinstallBusy || deleteBusy}
                  className="ks-btn-form border-red-500/30 text-red-300 hover:bg-red-500/10 disabled:opacity-40 disabled:cursor-not-allowed"
                >
                  {deleteBusy ? 'Destroying…' : 'Destroy'}
                </button>
                )}
              </div>
            ) : (
              <p className="text-xs text-gray-500">You need instance control permission to reinstall, or delete permission to destroy.</p>
            )}
          </div>
          )}
          {(!controls.allow_rename && !controls.allow_edit_advanced && !controls.allow_reinstall && !controls.allow_destroy) && (
            <div className="ks-card">
              <p className="text-xs text-gray-500">All manage actions are disabled for this template.</p>
            </div>
          )}
        </div>
      )}

      {activeTab === 'activity' && controls.show_activity_tab && (
        <>
          <h2 className="text-xl font-semibold" style={{ color: 'var(--ks-text-heading)' }}>Activity</h2>
          <div className="glass-card rounded-xl p-6 space-y-4">
            {auditLoading && !audit ? (
              <div className="space-y-2 animate-pulse" aria-hidden="true">
                {[0, 1, 2].map((i) => (
                  <div key={i} className="h-10 rounded bg-neutral-800" />
                ))}
              </div>
            ) : auditErr ? (
              <p className="text-[13px] text-gray-400">{auditErr}</p>
            ) : audit && audit.length > 0 ? (
              <ul className="max-h-96 overflow-y-auto divide-y divide-white/5">
                {audit.map((e) => {
                  const action = e.action.toLowerCase();
                  const icon = actionIcon(action);
                  return (
                    <li key={e.id} className="py-3 flex flex-col gap-1.5">
                      <div className="flex items-start justify-between gap-3">
                        <div className="flex items-center gap-2">
                          {icon}
                          <span className="font-medium text-sm" style={{ color: 'var(--ks-text-heading)' }}>
                            {action.charAt(0).toUpperCase() + action.slice(1)}
                          </span>
                        </div>
                        {e.actor && e.actor !== 'system' && (
                          <span
                            className="shrink-0 px-2 py-0.5 rounded text-[10px] font-medium"
                            style={{
                              background: 'color-mix(in srgb, var(--ks-info) 15%, transparent)',
                              color: 'var(--ks-info)',
                              border: '1px solid var(--ks-info)',
                            }}
                          >
                            {e.actor}
                          </span>
                        )}
                      </div>
                      <div className="flex items-end justify-between gap-3">
                        <p className="text-xs break-words flex-1" style={{ color: 'var(--ks-text-body)', opacity: 0.7 }}>
                          {e.detail}
                        </p>
                        <span className="shrink-0 text-[10px] tabular-nums" style={{ color: 'var(--ks-muted)' }}>
                          {fmtDate(e.created_at)}
                        </span>
                      </div>
                    </li>
                  );
                })}
              </ul>
            ) : (
              <p className="text-[13px] text-gray-500">No recorded events for this instance yet.</p>
            )}
          </div>
        </>
      )}

    </div>
  );
};

export default InstanceOverview;
