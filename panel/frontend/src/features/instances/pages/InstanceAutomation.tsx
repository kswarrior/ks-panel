import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  listAutomation,
  listAutomationRuns,
  deleteAutomation,
  runAutomationNow,
  downloadAutomation,
  importAutomationFile,
  importAutomationURL,
  pauseAutomation,
  resumeAutomation,
  getAutomationRun,
  cancelAutomationRun,
} from '@/features/instances/api/instanceAdvanced';
import RichMenu from '@/shared/components/ui/RichMenu';
import Modal from '@/shared/components/ui/Modal';
import type {
  Automation,
  AutomationRun,
  AutomationRunStatus,
} from '@/features/instances/types/instanceAdvanced';
import { resolveAutomationControls } from '@/features/instances/utils/automationControls';
import { useAuthStore } from '@/shared/stores/authStore';
import { PermissionKey, hasPermissionAny } from '@/shared/types/permissions';
import { useConfirm } from '@/shared/stores/confirmStore';

function toast(msg: string, type: 'success' | 'error' | 'info' = 'info') {
  window.dispatchEvent(new CustomEvent('ks-toast', { detail: { message: msg, type } }));
}

const btnPrimary = 'px-3 py-1.5 rounded-md text-sm bg-white text-black hover:bg-gray-200 disabled:opacity-50 transition-colors';
const btnGhost = 'px-3 py-1.5 rounded-md text-sm border border-white/10 bg-white/5 text-white hover:bg-white/10 disabled:opacity-50 transition-colors';
const btnSm = 'px-2.5 py-1 rounded-md text-xs border border-white/10 bg-white/5 text-white hover:bg-white/10 disabled:opacity-50 transition-colors';
const btnSmDanger = 'px-2.5 py-1 rounded-md text-xs bg-red-900/70 text-red-100 hover:bg-red-800 disabled:opacity-50 transition-colors';

function errText(e: any, fallback: string): string {
  const raw = e?.response?.data?.error ?? e?.response?.data ?? e?.message;
  if (typeof raw === 'string' && raw.trim() !== '') return raw;
  return fallback;
}

function fmtTime(iso?: string): string {
  if (!iso) return '—';
  const t = new Date(iso).getTime();
  return Number.isNaN(t) ? iso : new Date(iso).toLocaleString();
}

const ACTIVE_STATUSES: AutomationRunStatus[] = ['pending', 'running', 'retrying'];

function runStatus(run: AutomationRun): AutomationRunStatus {
  return run.status ?? (run.exit_code === 0 ? 'success' : 'failed');
}

const STATUS_STYLES: Record<AutomationRunStatus, string> = {
  pending: 'bg-sky-500/15 text-sky-300 border-sky-500/30',
  running: 'bg-sky-500/15 text-sky-300 border-sky-500/30',
  retrying: 'bg-amber-500/15 text-amber-300 border-amber-500/30',
  success: 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30',
  failed: 'bg-red-500/15 text-red-300 border-red-500/30',
  cancelled: 'bg-gray-500/15 text-gray-300 border-gray-500/30',
  skipped: 'bg-gray-500/15 text-gray-400 border-gray-500/30',
};

function StatusBadge({ status }: { status: AutomationRunStatus }) {
  return (
    <span className={`inline-flex items-center px-1.5 py-0.5 rounded border text-[10px] font-medium uppercase tracking-wide ${STATUS_STYLES[status] ?? STATUS_STYLES.failed}`}>
      {status}
    </span>
  );
}

function jobSummary(job: Automation): string {
  const steps = job.steps ?? [];
  if (steps.length > 0) return `${steps.length} step${steps.length === 1 ? '' : 's'} · ${job.kind}`;
  if (job.kind === 'power') return `power · ${job.payload || '—'}`;
  if (job.kind === 'action') return `action · ${job.payload || '—'}`;
  if (job.kind === 'backup') return `backup${job.payload ? ` · ${job.payload}` : ''}`;
  return job.command || job.kind;
}

const InstanceAutomation: React.FC<{ instanceId: number; config?: string }> = ({ instanceId, config }) => {
  const navigate = useNavigate();
  const permissions = useAuthStore((s) => s.permissions);
  const canEditPermission = hasPermissionAny(permissions, PermissionKey.INSTANCES_EDIT, PermissionKey.MANAGE_INSTANCES);
  const autoConfig = useMemo(() => resolveAutomationControls(config), [config]);
  const canEdit = canEditPermission && autoConfig.allowEdit;
  const confirm = useConfirm();

  const [jobs, setJobs] = useState<Automation[]>([]);
  const [runs, setRuns] = useState<AutomationRun[]>([]);
  const [tab, setTab] = useState<'tasks' | 'upcoming' | 'runs'>('tasks');
  const [loading, setLoading] = useState(true);
  const [runsLoading, setRunsLoading] = useState(false);
  const [error, setError] = useState('');
  const [runBusyId, setRunBusyId] = useState<number | null>(null);
  const [pauseBusyId, setPauseBusyId] = useState<number | null>(null);
  const [importBusy, setImportBusy] = useState(false);
  const [showImportUrl, setShowImportUrl] = useState(false);
  const [importUrl, setImportUrl] = useState('');
  const [filterJob, setFilterJob] = useState<number | ''>('');
  const [filterStatus, setFilterStatus] = useState<AutomationRunStatus | ''>('');
  const [filterTrigger, setFilterTrigger] = useState<'' | 'schedule' | 'manual'>('');
  const [filterQuery, setFilterQuery] = useState('');
  const [detail, setDetail] = useState<AutomationRun | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [cancelBusy, setCancelBusy] = useState(false);
  const fileRef = useRef<HTMLInputElement>(null);

  const loadJobs = useCallback(async () => {
    if (!instanceId) return;
    const jobRows = await listAutomation(instanceId);
    setJobs(Array.isArray(jobRows) ? jobRows : []);
  }, [instanceId]);

  const loadRuns = useCallback(async (silent = false) => {
    if (!instanceId) return;
    if (!silent) setRunsLoading(true);
    try {
      const runRows = await listAutomationRuns(instanceId, {
        limit: 100,
        job_id: filterJob === '' ? undefined : filterJob,
        status: filterStatus || undefined,
        trigger: filterTrigger || undefined,
        q: filterQuery.trim() || undefined,
      });
      setRuns(Array.isArray(runRows) ? runRows : []);
    } finally {
      if (!silent) setRunsLoading(false);
    }
  }, [instanceId, filterJob, filterStatus, filterTrigger, filterQuery]);

  const load = useCallback(async () => {
    if (!instanceId) return;
    setLoading(true);
    setError('');
    try {
      await Promise.all([loadJobs(), loadRuns(true)]);
    } catch (e: any) {
      setError(errText(e, 'Failed to load automation'));
    } finally {
      setLoading(false);
    }
  }, [instanceId, loadJobs, loadRuns]);

  useEffect(() => {
    void load();
    // loadRuns identity changes with filters; the explicit effect below
    // refetches runs when a filter changes without reloading jobs.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [instanceId]);

  useEffect(() => {
    if (loading) return;
    void loadRuns().catch((e: any) => setError(errText(e, 'Failed to load runs')));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [filterJob, filterStatus, filterTrigger, filterQuery]);

  const hasActiveRuns = runs.some((r) => ACTIVE_STATUSES.includes(runStatus(r)));
  useEffect(() => {
    if (!hasActiveRuns) return;
    const timer = window.setInterval(() => {
      void loadRuns(true).catch(() => undefined);
    }, 5000);
    return () => window.clearInterval(timer);
  }, [hasActiveRuns, loadRuns]);

  const upcoming = useMemo(
    () => jobs
      .filter((j) => j.enabled && !j.paused && (j.schedule ?? '').trim() !== '' && j.next_run_at)
      .sort((a, b) => new Date(a.next_run_at!).getTime() - new Date(b.next_run_at!).getTime()),
    [jobs],
  );

  const openEditor = (job?: Automation) => {
    navigate(`/instances/${instanceId}/automation/edit${job ? `?id=${job.id}` : ''}`);
  };

  const handleDelete = async (job: Automation) => {
    const ok = await confirm({
      title: 'Delete automation job?',
      message: `"${job.name}" and its run history will be removed.`,
      confirmLabel: 'Delete',
      tone: 'danger',
    });
    if (!ok) return;
    try {
      await deleteAutomation(instanceId, job.id);
      toast('Job deleted', 'success');
      await load();
    } catch (e: any) {
      toast(errText(e, 'Delete failed'), 'error');
    }
  };

  const handleRun = async (job: Automation) => {
    if (runBusyId !== null) return;
    setRunBusyId(job.id);
    try {
      const res = await runAutomationNow(instanceId, job.id);
      const status = res.status ?? (res.exit_code === 0 ? 'success' : 'failed');
      toast(`Run ${status} (exit ${res.exit_code})`, status === 'success' ? 'success' : status === 'cancelled' ? 'info' : 'error');
      setTab('runs');
      await Promise.all([loadJobs(), loadRuns(true)]);
    } catch (e: any) {
      toast(errText(e, 'Run failed'), 'error');
    } finally {
      setRunBusyId(null);
    }
  };

  const handlePauseToggle = async (job: Automation) => {
    if (pauseBusyId !== null) return;
    setPauseBusyId(job.id);
    try {
      if (job.paused) await resumeAutomation(instanceId, job.id);
      else await pauseAutomation(instanceId, job.id);
      toast(job.paused ? 'Job resumed' : 'Job paused', 'success');
      await loadJobs();
    } catch (e: any) {
      toast(errText(e, 'Update failed'), 'error');
    } finally {
      setPauseBusyId(null);
    }
  };

  const openDetail = async (run: AutomationRun) => {
    setDetail(run);
    setDetailLoading(true);
    try {
      const fresh = await getAutomationRun(instanceId, run.id);
      setDetail(fresh);
    } catch (e: any) {
      toast(errText(e, 'Failed to load run'), 'error');
    } finally {
      setDetailLoading(false);
    }
  };

  const handleCancel = async (run: AutomationRun) => {
    setCancelBusy(true);
    try {
      await cancelAutomationRun(instanceId, run.id);
      toast('Cancel requested', 'info');
      const fresh = await getAutomationRun(instanceId, run.id).catch(() => null);
      if (fresh) setDetail(fresh);
      await loadRuns(true);
    } catch (e: any) {
      toast(errText(e, 'Cancel failed'), 'error');
    } finally {
      setCancelBusy(false);
    }
  };

  const handleDownload = async (job: Automation) => {
    try {
      const blob = await downloadAutomation(instanceId, job.id);
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `${String(job.name).replace(/[^a-zA-Z0-9-_ .]/g, '_').slice(0, 64) || 'automation'}.yaml`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 4000);
    } catch (e: any) {
      toast(errText(e, 'Download failed'), 'error');
    }
  };

  const handleFile = async (file?: File) => {
    if (!file || importBusy) return;
    setImportBusy(true);
    try {
      const res = await importAutomationFile(instanceId, file);
      toast(`Imported job #${res.id}`, 'success');
      await load();
    } catch (e: any) {
      toast(errText(e, 'Import failed'), 'error');
    } finally {
      setImportBusy(false);
      if (fileRef.current) fileRef.current.value = '';
    }
  };

  const handleImportUrl = async () => {
    const url = importUrl.trim();
    if (!url || importBusy) return;
    setImportBusy(true);
    try {
      const res = await importAutomationURL(instanceId, url);
      toast(`Imported job #${res.id}`, 'success');
      setImportUrl('');
      setShowImportUrl(false);
      await load();
    } catch (e: any) {
      toast(errText(e, 'Import failed'), 'error');
    } finally {
      setImportBusy(false);
    }
  };

  const jobName = (id: number) => jobs.find((j) => j.id === id)?.name ?? `#${id}`;

  return (
    <div className="space-y-4">
      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div className="min-w-0">
          <h2 className="text-xl font-semibold" style={{ color: 'var(--ks-heading)' }}>Automation</h2>
        </div>
        <div className="flex items-center gap-2 flex-wrap">
          <button type="button" onClick={() => void load()} disabled={loading || importBusy} className={btnGhost} aria-label={loading ? 'Refreshing…' : 'Refresh'}>
            {loading ? 'Refreshing…' : <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" aria-hidden="true"><path d="M21 12a9 9 0 0 0-9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M21 12a9 9 0 0 1 9 9 9.75 9.75 0 0 1 6.74-2.74L21 16"/><path d="M16 3h5v5"/></svg>}
          </button>
          {canEdit && (
            <RichMenu
              placement="bottom-right"
              ariaLabel="Automation actions"
              onSelect={(key) => {
                if (key === 'create') openEditor();
                else if (key === 'upload') fileRef.current?.click();
                else if (key === 'import-url') setShowImportUrl((v) => !v);
              }}
              items={[
                { key: 'create', label: 'Create' },
                { key: 'upload', label: 'Upload YAML', disabled: importBusy },
                { key: 'import-url', label: 'Import from URL' },
              ]}
              trigger={({ open, toggle }) => (
                <button type="button" onClick={toggle} aria-expanded={open} aria-label="Add job" className={btnPrimary}>
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4" aria-hidden="true"><path d="M12 5v14M5 12h14" /></svg>
                </button>
              )}
            />
          )}
        </div>
      </div>

      <input ref={fileRef} type="file" accept=".yaml,.yml,.json" className="hidden" onChange={(e) => void handleFile(e.target.files?.[0])} />

      <div className="glass-card rounded-xl p-6 space-y-4">
        {showImportUrl && canEdit && (
          <div className="flex items-center gap-2 flex-wrap">
            <input
              value={importUrl}
              onChange={(e) => setImportUrl(e.target.value)}
              onKeyDown={(e) => { if (e.key === 'Enter') void handleImportUrl(); }}
              placeholder="https://example.com/backup.yaml"
              aria-label="Automation YAML URL"
              className="glass-field flex-1 min-w-[16rem] font-mono"
            />
            <button type="button" onClick={() => void handleImportUrl()} disabled={importBusy || !importUrl.trim()} className={btnPrimary}>
              {importBusy ? 'Importing…' : 'Import'}
            </button>
          </div>
        )}

        {error && (
          <div className="ks-card" role="alert" style={{ borderColor: 'var(--ks-bad-line)', color: 'var(--ks-bad)', fontSize: 12 }}>
            {error}
          </div>
        )}
        {!canEdit && (
          <p className="text-xs text-gray-500">
            {autoConfig.allowEdit
              ? 'You need INSTANCES_EDIT permission to change automation jobs.'
              : 'Automation editing is disabled by this template.'}
          </p>
        )}

        <div className="flex items-center gap-2 border-b border-white/10 flex-wrap">
          {(['tasks', 'upcoming', 'runs'] as const).map((key) => (
            <button
              key={key}
              type="button"
              onClick={() => setTab(key)}
              role="tab"
              aria-selected={tab === key}
              className={`px-3 py-2 text-sm border-b-2 -mb-px transition-colors ${
                tab === key ? 'border-white text-white' : 'border-transparent text-gray-400 hover:text-white'
              }`}
            >
              {key === 'tasks' ? `Tasks (${jobs.length})`
                : key === 'upcoming' ? `Upcoming (${upcoming.length})`
                  : `Run history (${runs.length})`}
            </button>
          ))}
        </div>

        {loading && jobs.length === 0 && runs.length === 0 ? (
          <div className="space-y-2 animate-pulse" aria-busy="true">
            <div className="h-4 w-40 rounded bg-neutral-800" />
            <div className="h-4 w-64 rounded bg-neutral-800" />
            <div className="h-4 w-52 rounded bg-neutral-800" />
          </div>
        ) : tab === 'tasks' ? (
          jobs.length === 0 ? (
            <div className="text-center py-10">
              <p className="text-sm text-gray-300">No automation jobs yet.</p>
            </div>
          ) : (
            <div className="grid gap-3 grid-cols-1 xl:grid-cols-2">
              {jobs.map((job) => {
                const steps = job.steps ?? [];
                return (
                  <div key={job.id} className="ks-card rounded-lg border border-white/10 p-4 space-y-3 min-w-0">
                    <div className="flex items-start justify-between gap-3">
                      <div className="min-w-0 flex items-center gap-2">
                        <span
                          className={`w-2 h-2 rounded-full shrink-0 ${job.paused ? 'bg-amber-400' : job.enabled ? 'bg-emerald-400' : 'bg-gray-600'}`}
                          title={job.paused ? 'Paused' : job.enabled ? 'Enabled' : 'Disabled'}
                        />
                        <h3 className="text-sm font-semibold truncate" style={{ color: 'var(--ks-heading)' }} title={job.name}>{job.name}</h3>
                        {job.paused && <span className="text-[10px] uppercase tracking-wide text-amber-300">paused</span>}
                      </div>
                      <div className="flex items-center gap-1.5 shrink-0 flex-wrap justify-end">
                        {canEdit && (
                          <>
                            <button type="button" onClick={() => void handleRun(job)} disabled={runBusyId !== null} className={btnSm}>
                              {runBusyId === job.id ? 'Running…' : 'Run'}
                            </button>
                            <button type="button" onClick={() => void handlePauseToggle(job)} disabled={pauseBusyId !== null} className={btnSm}>
                              {job.paused ? 'Resume' : 'Pause'}
                            </button>
                            <button type="button" onClick={() => openEditor(job)} className={btnSm}>Edit</button>
                          </>
                        )}
                        <button type="button" onClick={() => void handleDownload(job)} className={btnSm}>YAML</button>
                        {canEdit && (
                          <button type="button" onClick={() => void handleDelete(job)} className={btnSmDanger}>Delete</button>
                        )}
                      </div>
                    </div>
                    <p className="font-mono text-xs text-gray-300 break-all" title={job.command || ''}>{jobSummary(job)}</p>
                    {steps.length > 0 && (
                      <ul className="text-[11px] text-gray-500 space-y-1">
                        {steps.slice(0, 4).map((step, i) => (
                          <li key={`${job.id}-${i}`} className="font-mono truncate" title={`${step.name} [${step.kind || 'shell'}, if: ${step.if || 'success'}]`}>
                            {i + 1}. {step.name} <span className="opacity-70">[{step.kind || 'shell'} · if:{step.if || 'success'}]</span>
                          </li>
                        ))}
                        {steps.length > 4 && <li className="opacity-70">+{steps.length - 4} more…</li>}
                      </ul>
                    )}
                    <dl className="text-[11px] text-gray-500 space-y-1">
                      <div className="flex gap-1 flex-wrap">
                        <dt>Schedule</dt>
                        <dd className="font-mono text-gray-300">{(job.schedule ?? '').trim() !== '' ? job.schedule : 'manual only'}</dd>
                        {job.timezone && <dd className="text-gray-400">({job.timezone})</dd>}
                      </div>
                      <div className="flex gap-1"><dt>Next</dt><dd className="text-gray-300">{fmtTime(job.next_run_at)}</dd><dt>· Last</dt><dd className="text-gray-300">{fmtTime(job.last_run_at)}</dd></div>
                      {(job.secret_refs ?? []).length > 0 && (
                        <div className="flex gap-1"><dt>Secrets</dt><dd className="font-mono text-gray-300 break-all">{(job.secret_refs ?? []).join(', ')}</dd></div>
                      )}
                      <div className="flex gap-1 flex-wrap">
                        <dt>Timeout</dt><dd className="text-gray-300">{(job.timeout_sec ?? 0) > 0 ? `${job.timeout_sec}s` : 'default'}</dd>
                        <dt>· Retries</dt><dd className="text-gray-300">{job.max_retries ?? 0}</dd>
                        <dt>· Overlap</dt><dd className="text-gray-300">{job.overlap_policy ?? 'skip'}</dd>
                      </div>
                    </dl>
                  </div>
                );
              })}
            </div>
          )
        ) : tab === 'upcoming' ? (
          upcoming.length === 0 ? (
            <div className="text-center py-10">
              <p className="text-sm text-gray-300">Nothing scheduled.</p>
              <p className="text-xs text-gray-500 mt-1">Enabled, unpaused jobs with a cron schedule appear here.</p>
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-sm">
                <thead>
                  <tr className="text-left border-b border-white/10 text-gray-400">
                    <th className="px-3 py-2 font-medium">Job</th>
                    <th className="px-3 py-2 font-medium">Next run</th>
                    <th className="px-3 py-2 font-medium">Schedule</th>
                    <th className="px-3 py-2 font-medium">Timezone</th>
                  </tr>
                </thead>
                <tbody>
                  {upcoming.map((job) => (
                    <tr key={job.id} className="border-t border-white/5">
                      <td className="px-3 py-2 text-gray-200 max-w-[14rem] truncate" title={job.name}>{job.name}</td>
                      <td className="px-3 py-2 text-gray-300 whitespace-nowrap">{fmtTime(job.next_run_at)}</td>
                      <td className="px-3 py-2 font-mono text-gray-400 whitespace-nowrap">{job.schedule}</td>
                      <td className="px-3 py-2 text-gray-400">{job.timezone || 'panel local'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )
        ) : (
          <div className="space-y-3">
            <div className="flex items-end gap-2 flex-wrap">
              <label className="text-xs text-gray-400">Job
                <select value={filterJob} onChange={(e) => setFilterJob(e.target.value === '' ? '' : Number(e.target.value))} className="glass-field w-full mt-1">
                  <option value="">All jobs</option>
                  {jobs.map((j) => <option key={j.id} value={j.id}>{j.name}</option>)}
                </select>
              </label>
              <label className="text-xs text-gray-400">Status
                <select value={filterStatus} onChange={(e) => setFilterStatus(e.target.value as AutomationRunStatus | '')} className="glass-field w-full mt-1">
                  <option value="">Any</option>
                  {(['success', 'failed', 'cancelled', 'skipped', 'running', 'retrying', 'pending'] as AutomationRunStatus[]).map((s) => <option key={s} value={s}>{s}</option>)}
                </select>
              </label>
              <label className="text-xs text-gray-400">Trigger
                <select value={filterTrigger} onChange={(e) => setFilterTrigger(e.target.value as '' | 'schedule' | 'manual')} className="glass-field w-full mt-1">
                  <option value="">Any</option>
                  <option value="schedule">schedule</option>
                  <option value="manual">manual</option>
                </select>
              </label>
              <label className="text-xs text-gray-400 flex-1 min-w-[12rem]">Search
                <input value={filterQuery} onChange={(e) => setFilterQuery(e.target.value)} placeholder="command, error, execution id…" className="glass-field w-full mt-1" />
              </label>
            </div>

            {runsLoading && runs.length === 0 ? (
              <div className="text-center py-8 text-sm text-gray-400">Loading runs…</div>
            ) : runs.length === 0 ? (
              <div className="text-center py-10">
                <p className="text-sm text-gray-300">No runs match these filters.</p>
                <p className="text-xs text-gray-500 mt-1">Manual and scheduled executions appear here.</p>
              </div>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-sm">
                  <thead>
                    <tr className="text-left border-b border-white/10 text-gray-400">
                      <th className="px-3 py-2 font-medium">Job</th>
                      <th className="px-3 py-2 font-medium">Status</th>
                      <th className="px-3 py-2 font-medium">Trigger</th>
                      <th className="px-3 py-2 font-medium">Attempt</th>
                      <th className="px-3 py-2 font-medium">Duration</th>
                      <th className="px-3 py-2 font-medium">Started</th>
                      <th className="px-3 py-2 font-medium" />
                    </tr>
                  </thead>
                  <tbody>
                    {runs.map((run) => {
                      const status = runStatus(run);
                      return (
                        <tr key={run.id} className="border-t border-white/5 align-top hover:bg-white/[0.02]">
                          <td className="px-3 py-2 text-gray-200 max-w-[12rem] truncate" title={jobName(run.job_id)}>{jobName(run.job_id)}</td>
                          <td className="px-3 py-2"><StatusBadge status={status} /></td>
                          <td className="px-3 py-2 text-gray-300">{run.trigger}</td>
                          <td className="px-3 py-2 font-mono text-gray-400">{run.attempt ?? 1}/{run.max_attempts ?? 1}</td>
                          <td className="px-3 py-2 font-mono text-gray-300">{run.duration_ms}ms</td>
                          <td className="px-3 py-2 text-gray-400 whitespace-nowrap">{fmtTime(run.started_at)}</td>
                          <td className="px-3 py-2 text-right">
                            <button type="button" onClick={() => void openDetail(run)} className={btnSm}>View</button>
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        )}
      </div>

      <Modal
        open={detail !== null}
        onClose={() => setDetail(null)}
        title={detail ? `Run #${detail.id} · ${jobName(detail.job_id)}` : 'Run'}
        maxWidth="max-w-3xl"
        footer={detail && ACTIVE_STATUSES.includes(runStatus(detail)) && canEdit ? (
          <button type="button" onClick={() => void handleCancel(detail)} disabled={cancelBusy || detail.cancel_requested} className={btnSmDanger}>
            {detail.cancel_requested ? 'Cancel requested' : cancelBusy ? 'Cancelling…' : 'Cancel run'}
          </button>
        ) : undefined}
      >
        {detail && (
          <div className="space-y-4">
            <div className="flex items-center gap-2 flex-wrap text-xs text-gray-400">
              <StatusBadge status={runStatus(detail)} />
              <span>{detail.trigger}</span>
              <span>· attempt {detail.attempt ?? 1}/{detail.max_attempts ?? 1}</span>
              <span>· exit {detail.exit_code}</span>
              <span>· {detail.duration_ms}ms</span>
              <span>· started {fmtTime(detail.started_at)}</span>
            </div>
            {detail.execution_id && <div className="text-[11px] text-gray-500 font-mono">execution: {detail.execution_id}</div>}
            {detail.error && (
              <div className="ks-card" role="alert" style={{ borderColor: 'var(--ks-bad-line)', color: 'var(--ks-bad)', fontSize: 12 }}>
                {detail.error}
              </div>
            )}
            {(detail.steps ?? []).length > 0 && (
              <div className="space-y-2">
                <h4 className="text-sm font-medium text-gray-200">Tasks</h4>
                <div className="space-y-1.5">
                  {(detail.steps ?? []).map((task) => (
                    <details key={`${task.index}-${task.name}`} className="rounded border border-white/10 bg-black/20 px-3 py-2">
                      <summary className="cursor-pointer flex items-center gap-2 text-xs text-gray-300">
                        <StatusBadge status={task.status === 'success' ? 'success' : task.status === 'failed' ? 'failed' : task.status === 'cancelled' ? 'cancelled' : 'skipped'} />
                        <span className="font-mono text-gray-500">{task.index}.</span>
                        <span className="truncate">{task.name}</span>
                        <span className="text-gray-500">· {task.kind} · exit {task.exit_code} · {task.attempts} attempt{task.attempts === 1 ? '' : 's'} · {task.duration_ms}ms</span>
                      </summary>
                      <div className="mt-2 space-y-1">
                        {task.skipped_reason && <p className="text-[11px] text-gray-500">{task.skipped_reason}</p>}
                        {task.error && <p className="text-[11px]" style={{ color: 'var(--ks-bad)' }}>{task.error}</p>}
                        {task.stdout && <pre className="font-mono text-[11px] text-gray-300 whitespace-pre-wrap break-all max-h-48 overflow-auto m-0">{task.stdout}</pre>}
                        {task.stderr && <pre className="font-mono text-[11px] text-amber-300 whitespace-pre-wrap break-all max-h-48 overflow-auto m-0">{task.stderr}</pre>}
                      </div>
                    </details>
                  ))}
                </div>
              </div>
            )}
            {detailLoading && <p className="text-xs text-gray-500">Refreshing…</p>}
            {detail.stdout && (
              <div>
                <h4 className="text-sm font-medium text-gray-200 mb-1">Output</h4>
                <pre className="font-mono text-[11px] text-gray-300 whitespace-pre-wrap break-all max-h-72 overflow-auto m-0 rounded bg-black/30 p-3">{detail.stdout}</pre>
              </div>
            )}
            {detail.stderr && (
              <div>
                <h4 className="text-sm font-medium text-gray-200 mb-1">Errors</h4>
                <pre className="font-mono text-[11px] text-amber-300 whitespace-pre-wrap break-all max-h-72 overflow-auto m-0 rounded bg-black/30 p-3">{detail.stderr}</pre>
              </div>
            )}
          </div>
        )}
      </Modal>
    </div>
  );
};

export default InstanceAutomation;
