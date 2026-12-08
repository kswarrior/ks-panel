import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { listMods, getEngineStatus, extractApiErrorMessage } from '@/features/mods/api/mods';
import type { Mod } from '@/shared/types/mod';
import type { ModEngineDiagnostics } from '@/shared/types/mod';
import { StatCard } from '@/shared/components/ui/StatDashboard';
import GlassCard from '@/shared/components/ui/Card';
import ErrorState from '@/shared/components/ui/ErrorState';
import { PageActionsPill, PILL_TAB_STYLE } from '@/shared/components/ui/PageActionsPill';

// ModSchedules — manifest-declared cron schedules (M12) plus the engine
// kill-switch. Schedules are runtime state: they register while a mod is
// active and disappear on deactivate / engine disable, so this page reads the
// engine diagnostics snapshot rather than the DB.
const ModSchedules: React.FC = () => {
  const [mods, setMods] = useState<Mod[]>([]);
  const [engine, setEngine] = useState<ModEngineDiagnostics | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const reload = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [m, e] = await Promise.all([listMods(), getEngineStatus()]);
      setMods(m);
      setEngine(e);
    } catch (e: any) {
      setError(extractApiErrorMessage(e, 'Failed to load mod engine state'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    reload();
  }, [reload]);

  const counts = useMemo(() => ({
    total: mods.length,
    active: mods.filter((m) => m.active).length,
    pending: mods.reduce((n, m) => n + (m.pending || 0), 0),
  }), [mods]);

  const schedules = useMemo(() => engine?.schedules || [], [engine]);

  const nextRun = useMemo(() => {
    let best: string | undefined;
    for (const s of schedules) {
      if (!s.next_run) continue;
      if (!best || s.next_run < best) best = s.next_run;
    }
    return best;
  }, [schedules]);

  if (loading) {
    return <div className="glass-card rounded-xl animate-pulse h-24" />;
  }

  if (error) {
    return (
      <ErrorState
        variant="error"
        title="Failed to load mod engine state"
        description={error}
        retryLabel="Retry"
        onRetry={() => void reload()}
      />
    );
  }

  return (
    <div className="space-y-4">
      <PageActionsPill>
        <Link to="/mods" className="ks-tab inline-flex items-center justify-center px-2 text-xs" style={PILL_TAB_STYLE} title="Mods">
          Mods
        </Link>
        <Link to="/mods/stats" className="ks-tab inline-flex items-center justify-center px-2 text-xs" style={PILL_TAB_STYLE} title="Mod statistics">
          Stats
        </Link>
      </PageActionsPill>

      <GlassCard className="flex items-center gap-3">
        <span className={`w-2.5 h-2.5 rounded-full shrink-0 ${engine?.enabled ? 'bg-emerald-400' : 'bg-red-400'}`} />
        <div className="text-sm">
          <span className="text-gray-400">Engine kill-switch: </span>
          <span className={`font-semibold ${engine?.enabled ? 'text-emerald-300' : 'text-red-300'}`}>
            {engine ? (engine.enabled ? `Enabled (${engine.mode})` : `Disabled (${engine.mode})`) : 'Unknown'}
          </span>
        </div>
      </GlassCard>

      <div className="grid gap-4 grid-cols-1 sm:grid-cols-4">
        <StatCard label="Total Mods" value={counts.total} color="text-white" dotColor="bg-white" />
        <StatCard label="Active" value={counts.active} color="text-emerald-300" dotColor="bg-emerald-400" />
        <StatCard label="Pending Grants" value={counts.pending} color="text-amber-300" dotColor="bg-amber-400" />
        <StatCard label="Schedules" value={schedules.length} color="text-sky-300" dotColor="bg-sky-400" />
      </div>

      <GlassCard className="p-4">
        <div className="flex items-center justify-between gap-2 mb-2">
          <h4 className="text-xs uppercase tracking-wide text-gray-500">Active cron schedules · {schedules.length}</h4>
          <span className="text-[11px] text-gray-500">
            {nextRun ? `next run ${new Date(nextRun).toLocaleString()}` : 'no upcoming runs'}
          </span>
        </div>
        {schedules.length === 0 ? (
          <p className="text-sm text-gray-400">
            No schedules registered. Mods declare <code className="text-gray-300">schedules: [{'{'}name, cron, handler{'}'}]</code> in
            their manifest; entries appear here while the mod is active. Mods otherwise run event-driven.
          </p>
        ) : (
          <div className="space-y-2">
            {schedules.map((s, i) => (
              <div key={`${s.mod_id}-${s.name}-${i}`} className="ks-card ks-form-card flex flex-wrap items-center gap-2 p-3 rounded-lg text-sm">
                <Link to={`/mod/${s.mod_id}`} className="text-white font-medium hover:underline">{s.mod}</Link>
                <span className="font-mono text-xs px-1.5 py-0.5 rounded border border-white/10 bg-black/30 text-gray-300">{s.cron}</span>
                <span className="text-gray-500">→</span>
                <span className="text-gray-300 font-mono text-xs">{s.handler}</span>
                {s.timezone && <span className="text-[10px] px-1.5 py-0.5 rounded border border-white/10 bg-white/5 text-gray-400">{s.timezone}</span>}
                <span className="ml-auto text-[11px] text-gray-500">
                  {s.next_run ? `next ${new Date(s.next_run).toLocaleString()}` : 'never'}
                </span>
              </div>
            ))}
          </div>
        )}
        {engine?.mode === 'noop' && schedules.length > 0 && (
          <p className="text-[11px] text-amber-300 mt-3">
            Runtime is the noop build — schedules are registered but parked until the panel is rebuilt with the Goja engine tag.
          </p>
        )}
      </GlassCard>
    </div>
  );
};

export default ModSchedules;
