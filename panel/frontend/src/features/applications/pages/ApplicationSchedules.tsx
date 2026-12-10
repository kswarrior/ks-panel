import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  listApplications,
  listApplicationSchedules,
  createApplicationSchedule,
  updateApplicationSchedule,
  deleteApplicationSchedule,
  setApplicationScheduleEnabled,
  listApplicationInstallations,
  type Application,
  type ApplicationInstallation,
  type ApplicationSchedule,
  type ApplicationScheduleInput,
} from '@/features/applications/api/applications';
import { listNodes } from '@/shared/api/admin';
import type { Node } from '@/shared/types/node';
import GlassCard from '@/shared/components/ui/Card';
import ErrorState from '@/shared/components/ui/ErrorState';
import { StatCard } from '@/shared/components/ui/StatDashboard';
import { PageActionsPill, PILL_TAB_STYLE } from '@/shared/components/ui/PageActionsPill';
import { useConfirm } from '@/shared/stores/confirmStore';

interface ScheduleRow extends ApplicationSchedule {
  appName: string;
}

const MAX_APPS = 40;

const emptyDraft = (appId: number): ApplicationScheduleInput => ({
  name: '',
  kind: 'cron',
  cron_expr: '0 * * * *',
  timezone: 'UTC',
  target: 'panel',
  exec_mode: 'host',
  enabled: true,
  overlap_policy: 'skip',
  missed_policy: 'skip',
});

function errorText(e: any, fallback: string): string {
  const data = e?.response?.data;
  if (typeof data === 'string' && data.trim()) return data;
  return e?.message || fallback;
}

function fmt(iso?: string): string {
  if (!iso) return '—';
  const d = new Date(iso);
  return isNaN(d.getTime()) ? '—' : d.toLocaleString();
}

const ApplicationSchedules: React.FC = () => {
  const confirm = useConfirm();
  const [rows, setRows] = useState<ScheduleRow[]>([]);
  const [apps, setApps] = useState<Application[]>([]);
  const [nodes, setNodes] = useState<Node[]>([]);
  const [installations, setInstallations] = useState<ApplicationInstallation[]>([]);
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState('');
  const [editor, setEditor] = useState<{ appId: number; id?: number; draft: ApplicationScheduleInput } | null>(null);
  const [saving, setSaving] = useState(false);
  const [formErr, setFormErr] = useState('');

  const reload = useCallback(async () => {
    setLoading(true);
    setErr('');
    try {
      const appList = await listApplications();
      setApps(appList);
      const [nodeList, instList] = await Promise.all([
        listNodes().catch(() => [] as Node[]),
        listApplicationInstallations().catch(() => [] as ApplicationInstallation[]),
      ]);
      setNodes(nodeList);
      setInstallations(instList);
      const slice = appList.slice(0, MAX_APPS);
      const settled = await Promise.allSettled(slice.map((a) => listApplicationSchedules(a.id)));
      const all: ScheduleRow[] = [];
      settled.forEach((r, idx) => {
        if (r.status !== 'fulfilled') return;
        for (const s of r.value) all.push({ ...s, appName: slice[idx].name });
      });
      all.sort((a, b) => a.id - b.id);
      setRows(all);
    } catch (e: any) {
      setErr(errorText(e, 'Failed to load schedules'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void reload(); }, [reload]);

  const stats = useMemo(() => ({
    total: rows.length,
    enabled: rows.filter((r) => r.enabled).length,
    failing: rows.filter((r) => r.last_status === 'failed' || r.last_status === 'error').length,
  }), [rows]);

  const openCreate = () => {
    if (apps.length === 0) return;
    setFormErr('');
    setEditor({ appId: apps[0].id, draft: emptyDraft(apps[0].id) });
  };

  const openEdit = (row: ScheduleRow) => {
    setFormErr('');
    setEditor({
      appId: row.application_id,
      id: row.id,
      draft: {
        installation_id: row.installation_id || undefined,
        name: row.name,
        kind: row.kind,
        cron_expr: row.cron_expr || '',
        run_at: row.run_at || '',
        timezone: row.timezone || 'UTC',
        target: row.target,
        node_id: row.node_id || undefined,
        exec_mode: row.exec_mode,
        workload: row.workload || '',
        enabled: row.enabled,
        overlap_policy: row.overlap_policy,
        missed_policy: row.missed_policy,
      },
    });
  };

  const save = async () => {
    if (!editor) return;
    if (!editor.draft.name.trim()) { setFormErr('Name is required'); return; }
    setSaving(true);
    setFormErr('');
    try {
      if (editor.id) await updateApplicationSchedule(editor.id, editor.draft);
      else await createApplicationSchedule(editor.appId, editor.draft);
      setEditor(null);
      await reload();
    } catch (e: any) {
      setFormErr(errorText(e, 'Save failed'));
    } finally {
      setSaving(false);
    }
  };

  const toggle = async (row: ScheduleRow) => {
    try {
      await setApplicationScheduleEnabled(row.id, !row.enabled);
      await reload();
    } catch (e: any) {
      alert(errorText(e, 'Toggle failed'));
    }
  };

  const remove = async (row: ScheduleRow) => {
    if (!(await confirm({ title: 'Delete schedule', message: `Delete schedule "${row.name}"?`, tone: 'danger', confirmLabel: 'Delete' }))) return;
    try {
      await deleteApplicationSchedule(row.id);
      await reload();
    } catch (e: any) {
      alert(errorText(e, 'Delete failed'));
    }
  };

  const editorInstallations = installations.filter((i) => i.application_id === editor?.appId);
  const upd = (patch: Partial<ApplicationScheduleInput>) => setEditor((prev) => prev ? { ...prev, draft: { ...prev.draft, ...patch } } : prev);

  if (!loading && err) {
    return (
      <ErrorState
        variant="error"
        title="Failed to load schedules"
        description={err}
        retryLabel="Retry"
        onRetry={() => void reload()}
      />
    );
  }

  return (
    <div className="space-y-4">
      <PageActionsPill>
        <Link to="/applications" className="ks-tab inline-flex items-center justify-center px-2" style={PILL_TAB_STYLE} title="Back to applications">
          ← Applications
        </Link>
        <button type="button" onClick={openCreate} className="ks-tab inline-flex items-center justify-center px-3" style={PILL_TAB_STYLE} title="New schedule">
          + Schedule
        </button>
      </PageActionsPill>

      <div className="grid gap-4 grid-cols-1 sm:grid-cols-3">
        <StatCard label="Schedules" value={loading ? '…' : stats.total} dotColor="bg-sky-400" />
        <StatCard label="Enabled" value={loading ? '…' : stats.enabled} dotColor="bg-emerald-400" />
        <StatCard label="Last run failed" value={loading ? '…' : stats.failing} dotColor="bg-red-400" />
      </div>

      <GlassCard className="p-4">
        <h3 className="text-sm font-semibold text-white mb-3">Application schedules</h3>
        {loading && <div className="rounded-xl animate-pulse h-16 bg-white/5" />}
        {!loading && rows.length === 0 && (
          <p className="text-sm text-gray-500">No schedules yet. Create one to run an application on a cron expression or a single future time.</p>
        )}
        {!loading && rows.length > 0 && (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="text-left text-[11px] uppercase tracking-wide text-gray-500">
                  <th className="py-1.5 pr-3">Application</th>
                  <th className="py-1.5 pr-3">Schedule</th>
                  <th className="py-1.5 pr-3">Next run</th>
                  <th className="py-1.5 pr-3">Last</th>
                  <th className="py-1.5 pr-3">Enabled</th>
                  <th className="py-1.5" />
                </tr>
              </thead>
              <tbody>
                {rows.map((r) => (
                  <tr key={r.id} className="border-t border-white/5">
                    <td className="py-2 pr-3">
                      <Link to={`/applications/${r.application_id}`} className="text-sky-300 hover:text-sky-200">{r.appName}</Link>
                      <div className="text-[11px] text-gray-500">{r.name}</div>
                    </td>
                    <td className="py-2 pr-3 text-xs text-gray-300 font-mono">
                      {r.kind === 'cron' ? r.cron_expr : `once @ ${fmt(r.run_at)}`}
                      <div className="text-[10px] text-gray-500">{r.timezone || 'UTC'} · {r.target}/{r.exec_mode}</div>
                    </td>
                    <td className="py-2 pr-3 text-xs text-gray-400">{r.enabled ? fmt(r.next_run_at) : 'paused'}</td>
                    <td className="py-2 pr-3 text-xs">
                      <span className={r.last_status === 'succeeded' ? 'text-emerald-300' : r.last_status ? 'text-amber-300' : 'text-gray-500'}>
                        {r.last_status || 'never'}
                      </span>
                    </td>
                    <td className="py-2 pr-3">
                      <button
                        type="button"
                        onClick={() => void toggle(r)}
                        className={`text-xs px-2 py-0.5 rounded border ${r.enabled ? 'border-emerald-700/50 text-emerald-200 bg-emerald-900/30' : 'border-white/10 text-gray-400 bg-white/5'}`}
                      >
                        {r.enabled ? 'On' : 'Off'}
                      </button>
                    </td>
                    <td className="py-2 text-right whitespace-nowrap">
                      <button type="button" onClick={() => openEdit(r)} className="text-xs text-gray-300 hover:text-white px-2">Edit</button>
                      <button type="button" onClick={() => void remove(r)} className="text-xs text-red-300 hover:text-red-200 px-2">Delete</button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </GlassCard>

      {editor && (
        <div className="fixed inset-0 z-50 bg-black/60 flex items-center justify-center p-4" onClick={() => !saving && setEditor(null)}>
          <GlassCard className="w-full max-w-2xl p-5 max-h-[90vh] overflow-y-auto" >
            <div onClick={(e) => e.stopPropagation()}>
              <h3 className="text-base font-semibold text-white mb-4">{editor.id ? 'Edit schedule' : 'New schedule'}</h3>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <label className="text-xs text-gray-400">Application
                  <select
                    className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white"
                    value={editor.appId}
                    disabled={!!editor.id}
                    onChange={(e) => {
                      const appId = Number(e.target.value);
                      setEditor((prev) => prev ? { ...prev, appId, draft: { ...prev.draft, installation_id: undefined } } : prev);
                    }}
                  >
                    {apps.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
                  </select>
                </label>
                <label className="text-xs text-gray-400">Name
                  <input className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white" value={editor.draft.name} onChange={(e) => upd({ name: e.target.value })} />
                </label>
                <label className="text-xs text-gray-400">Installation (optional)
                  <select
                    className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white"
                    value={editor.draft.installation_id ?? 0}
                    onChange={(e) => {
                      const id = Number(e.target.value) || undefined;
                      const inst = editorInstallations.find((i) => i.id === id);
                      upd({ installation_id: id, node_id: inst?.node_id || editor.draft.node_id });
                    }}
                  >
                    <option value={0}>— none (one-shot) —</option>
                    {editorInstallations.map((i) => <option key={i.id} value={i.id}>{i.name} (#{i.id})</option>)}
                  </select>
                </label>
                <label className="text-xs text-gray-400">Kind
                  <select className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white" value={editor.draft.kind} onChange={(e) => upd({ kind: e.target.value as 'cron' | 'once' })}>
                    <option value="cron">Cron (recurring)</option>
                    <option value="once">Once</option>
                  </select>
                </label>
                {editor.draft.kind === 'cron' ? (
                  <label className="text-xs text-gray-400">Cron expression (5-field)
                    <input className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm font-mono text-white" value={editor.draft.cron_expr || ''} onChange={(e) => upd({ cron_expr: e.target.value })} placeholder="0 * * * *" />
                  </label>
                ) : (
                  <label className="text-xs text-gray-400">Run at (ISO / RFC3339)
                    <input className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white" value={editor.draft.run_at || ''} onChange={(e) => upd({ run_at: e.target.value })} placeholder="2026-01-01T12:00:00Z" />
                  </label>
                )}
                <label className="text-xs text-gray-400">Timezone
                  <input className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white" value={editor.draft.timezone || ''} onChange={(e) => upd({ timezone: e.target.value })} placeholder="UTC" />
                </label>
                <label className="text-xs text-gray-400">Target
                  <select className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white" value={editor.draft.target} onChange={(e) => upd({ target: e.target.value as 'node' | 'panel' })}>
                    <option value="panel">Panel host</option>
                    <option value="node">Edge node</option>
                  </select>
                </label>
                {editor.draft.target === 'node' && (
                  <label className="text-xs text-gray-400">Node
                    <select className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white" value={editor.draft.node_id ?? 0} onChange={(e) => upd({ node_id: Number(e.target.value) || undefined })}>
                      <option value={0}>— select —</option>
                      {nodes.map((n) => <option key={n.id} value={n.id}>{n.name}</option>)}
                    </select>
                  </label>
                )}
                <label className="text-xs text-gray-400">Exec mode
                  <select className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white" value={editor.draft.exec_mode} onChange={(e) => upd({ exec_mode: e.target.value as ApplicationScheduleInput['exec_mode'] })}>
                    <option value="host">Host</option>
                    <option value="docker">Docker</option>
                    <option value="lxd">LXD</option>
                    <option value="kvm">KVM</option>
                    <option value="multipass">Multipass</option>
                  </select>
                </label>
                {editor.draft.exec_mode !== 'host' && (
                  <label className="text-xs text-gray-400">Workload
                    <input className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white" value={editor.draft.workload || ''} onChange={(e) => upd({ workload: e.target.value })} />
                  </label>
                )}
                <label className="text-xs text-gray-400">Overlap policy
                  <select className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white" value={editor.draft.overlap_policy} onChange={(e) => upd({ overlap_policy: e.target.value as ApplicationScheduleInput['overlap_policy'] })}>
                    <option value="skip">Skip if active</option>
                    <option value="queue">Queue</option>
                    <option value="allow">Allow</option>
                  </select>
                </label>
                <label className="text-xs text-gray-400">Missed policy
                  <select className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white" value={editor.draft.missed_policy} onChange={(e) => upd({ missed_policy: e.target.value as ApplicationScheduleInput['missed_policy'] })}>
                    <option value="skip">Skip while offline</option>
                    <option value="run_once">Run once on recovery</option>
                  </select>
                </label>
                <label className="text-xs text-gray-400 flex items-center gap-2 mt-5">
                  <input type="checkbox" checked={editor.draft.enabled ?? true} onChange={(e) => upd({ enabled: e.target.checked })} /> Enabled
                </label>
              </div>
              {formErr && <p className="mt-3 text-xs text-red-300">{formErr}</p>}
              <div className="mt-5 flex justify-end gap-2">
                <button type="button" className="px-3 py-2 text-sm rounded-lg border border-white/10 text-gray-300 hover:bg-white/5" onClick={() => setEditor(null)} disabled={saving}>Cancel</button>
                <button type="button" className="px-3 py-2 text-sm rounded-lg bg-white text-black hover:bg-gray-200 disabled:opacity-50" onClick={() => void save()} disabled={saving}>
                  {saving ? 'Saving…' : editor.id ? 'Save changes' : 'Create schedule'}
                </button>
              </div>
            </div>
          </GlassCard>
        </div>
      )}
    </div>
  );
};

export default ApplicationSchedules;
