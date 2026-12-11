import React, { useEffect, useState } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import {
  deleteApplication,
  getApplication,
  listApplicationRuns,
  listApplicationInstallations,
  createApplicationInstallation,
  startApplicationInstallation,
  stopApplicationInstallation,
  deleteApplicationInstallation,
  getApplicationInstallationStatus,
  getApplicationInstallationLogs,
  listApplicationSecrets,
  setApplicationSecrets,
  restoreApplication,
  purgeApplication,
  type ApplicationInstallation,
  type ApplicationSecret,
} from '@/features/applications/api/applications';
import { appCapabilityMeta, type Application, type ApplicationRun } from '@/features/applications/types/application';
import { listNodes } from '@/shared/api/admin';
import type { Node } from '@/shared/types/node';
import GlassCard from '@/shared/components/ui/Card';
import ErrorState from '@/shared/components/ui/ErrorState';
import CardMenu from '@/shared/components/ui/CardMenu/CardMenu';
import { PageActionsPill } from '@/shared/components/ui/PageActionsPill';
import { useConfirm } from '@/shared/stores/confirmStore';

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

function formatDate(iso: string | null | undefined): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (isNaN(d.getTime())) return '—';
  return d.toLocaleString();
}

function relativeTime(iso: string | null | undefined): string {
  if (!iso) return '';
  const d = new Date(iso as string);
  if (isNaN(d.getTime())) return '';
  const diff = Date.now() - d.getTime();
  const s = Math.floor(diff / 1000);
  if (s < 60) return `${s}s ago`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m}m ago`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h}h ago`;
  const days = Math.floor(h / 24);
  if (days < 30) return `${days}d ago`;
  const months = Math.floor(days / 30);
  if (months < 12) return `${months}mo ago`;
  return `${Math.floor(days / 365)}y ago`;
}

function runTone(s: ApplicationRun['status']): string {
  return s === 'succeeded' ? 'bg-emerald-900/30 border-emerald-700/30 text-emerald-200' : s === 'running' ? 'bg-amber-900/30 border-amber-700/30 text-amber-200' : 'bg-red-900/30 border-red-700/30 text-red-200';
}

const ApplicationDetail: React.FC = () => {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const confirm = useConfirm();
  const [app, setApp] = useState<Application | null>(null);
  const [runs, setRuns] = useState<ApplicationRun[]>([]);
  const [installations, setInstallations] = useState<ApplicationInstallation[]>([]);
  const [secrets, setSecrets] = useState<ApplicationSecret[]>([]);
  const [nodes, setNodes] = useState<Node[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [deleting, setDeleting] = useState(false);

  const numericId = id ? Number(id) : NaN;
  const validId = Number.isFinite(numericId) && numericId > 0;

  useEffect(() => {
    let cancelled = false;
    const load = async () => {
      if (!id) return;
      if (!validId) {
        setError('Invalid application ID');
        setLoading(false);
        return;
      }
      setLoading(true);
      setError('');
      try {
        const [a, r, inst, nodeList, secretList] = await Promise.all([
          getApplication(numericId),
          listApplicationRuns(numericId, 10).catch(() => [] as ApplicationRun[]),
          listApplicationInstallations(numericId).catch(() => [] as ApplicationInstallation[]),
          listNodes().catch(() => [] as Node[]),
          listApplicationSecrets(numericId).catch(() => [] as ApplicationSecret[]),
        ]);
        if (cancelled) return;
        setApp(a);
        setRuns(r);
        setInstallations(inst);
        setNodes(nodeList);
        setSecrets(secretList);
      } catch (e: any) {
        if (!cancelled) setError(getErrorMessage(e, 'Failed to load application'));
      } finally {
        if (!cancelled) setLoading(false);
      }
    };
    load();
    return () => { cancelled = true; };
  }, [id, numericId, validId]);

  const back = () => navigate('/applications');

  const handleDelete = async () => {
    if (!app) return;
    if (!(await confirm({ title: 'Delete application', message: `Delete application "${app.name}"? This cannot be undone.`, tone: 'danger', confirmLabel: 'Delete' }))) return;
    setDeleting(true);
    try {
      await deleteApplication(app.id);
      navigate('/applications');
    } catch (e: any) {
      alert(getErrorMessage(e, 'Delete failed'));
    } finally {
      setDeleting(false);
    }
  };

  const [instOpen, setInstOpen] = useState(false);
  const [instName, setInstName] = useState('');
  const [instNode, setInstNode] = useState(0);
  const [instConfig, setInstConfig] = useState<Record<string, string>>({});
  const [instAutoRestart, setInstAutoRestart] = useState(true);
  const [instMemory, setInstMemory] = useState(0);
  const [instPids, setInstPids] = useState(0);
  const [instBusy, setInstBusy] = useState(false);
  const [instErr, setInstErr] = useState('');
  const [logsFor, setLogsFor] = useState<ApplicationInstallation | null>(null);
  const [logsData, setLogsData] = useState('');
  const [logsStream, setLogsStream] = useState<'stdout' | 'stderr'>('stdout');
  const [secretsOpen, setSecretsOpen] = useState(false);
  const [secretDraft, setSecretDraft] = useState<Record<string, string>>({});
  const [secretErr, setSecretErr] = useState('');
  const [secretBusy, setSecretBusy] = useState(false);

  const openSecrets = () => {
    const draft: Record<string, string> = {};
    for (const s of secrets) draft[s.key] = '';
    setSecretDraft(draft);
    setSecretErr('');
    setSecretsOpen(true);
  };

  const saveSecrets = async () => {
    if (!app) return;
    setSecretBusy(true);
    setSecretErr('');
    try {
      const filled: Record<string, string> = {};
      for (const [k, v] of Object.entries(secretDraft)) {
        if (v !== '') filled[k] = v;
      }
      const next = await setApplicationSecrets(app.id, filled);
      setSecrets(next);
      setSecretsOpen(false);
    } catch (e: any) {
      setSecretErr(getErrorMessage(e, 'Save failed'));
    } finally {
      setSecretBusy(false);
    }
  };

  const handleRestore = async () => {
    if (!app) return;
    try {
      const next = await restoreApplication(app.id);
      setApp(next);
    } catch (e: any) {
      alert(getErrorMessage(e, 'Restore failed'));
    }
  };

  const handlePurge = async () => {
    if (!app) return;
    if (!(await confirm({ title: 'Purge application', message: `Permanently delete archived application "${app.name}" and all its history?`, tone: 'danger', confirmLabel: 'Purge' }))) return;
    try {
      await purgeApplication(app.id);
      navigate('/applications');
    } catch (e: any) {
      alert(getErrorMessage(e, 'Purge failed'));
    }
  };

  const openInstall = () => {
    setInstName(`${app?.name || 'Application'} install`);
    setInstNode(nodes[0]?.id || 0);
    setInstConfig({});
    setInstAutoRestart(true);
    setInstMemory(0);
    setInstPids(0);
    setInstErr('');
    setInstOpen(true);
  };

  const createInstall = async () => {
    if (!app) return;
    if (!instName.trim() || !instNode) { setInstErr('Name and node are required'); return; }
    setInstBusy(true);
    setInstErr('');
    try {
      await createApplicationInstallation(app.id, {
        name: instName.trim(),
        node_id: instNode,
        config: instConfig,
        auto_restart: instAutoRestart,
        memory_mb: instMemory,
        pids_limit: instPids,
      });
      setInstOpen(false);
      setInstallations(await listApplicationInstallations(app.id));
    } catch (e: any) {
      setInstErr(getErrorMessage(e, 'Create failed'));
    } finally {
      setInstBusy(false);
    }
  };

  const refreshInstall = async (id: number) => {
    try {
      const next = await getApplicationInstallationStatus(id);
      setInstallations((prev) => prev.map((i) => (i.id === id ? next : i)));
    } catch (e: any) {
      alert(getErrorMessage(e, 'Status refresh failed'));
    }
  };

  const startInstall = async (id: number) => {
    setInstBusy(true);
    try {
      const next = await startApplicationInstallation(id);
      setInstallations((prev) => prev.map((i) => (i.id === id ? next : i)));
    } catch (e: any) {
      alert(getErrorMessage(e, 'Start failed'));
    } finally {
      setInstBusy(false);
    }
  };

  const stopInstall = async (id: number) => {
    setInstBusy(true);
    try {
      const next = await stopApplicationInstallation(id);
      setInstallations((prev) => prev.map((i) => (i.id === id ? next : i)));
    } catch (e: any) {
      alert(getErrorMessage(e, 'Stop failed'));
    } finally {
      setInstBusy(false);
    }
  };

  const removeInstall = async (inst: ApplicationInstallation) => {
    if (!(await confirm({ title: 'Delete installation', message: `Stop and delete installation "${inst.name}"?`, tone: 'danger', confirmLabel: 'Delete' }))) return;
    setInstBusy(true);
    try {
      await deleteApplicationInstallation(inst.id);
      setInstallations((prev) => prev.filter((i) => i.id !== inst.id));
    } catch (e: any) {
      alert(getErrorMessage(e, 'Delete failed'));
    } finally {
      setInstBusy(false);
    }
  };

  const openLogs = async (inst: ApplicationInstallation, stream: 'stdout' | 'stderr') => {
    setLogsFor(inst);
    setLogsStream(stream);
    setLogsData('Loading…');
    try {
      const res = await getApplicationInstallationLogs(inst.id, stream);
      setLogsData(res.data || '(no output)');
    } catch (e: any) {
      setLogsData(getErrorMessage(e, 'Failed to load logs'));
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
          <h2 className="text-xl font-semibold text-white">Application Detail</h2>
        </div>
        <ErrorState
          variant="error"
          title="Failed to load application"
          description={error}
          retryLabel="Retry"
          onRetry={() => window.location.reload()}
          backLabel="Back"
          onBack={back}
        />
      </div>
    );
  }
  if (!app) {
    return (
      <div className="space-y-4">
        <div className="flex items-center gap-3">
          <button onClick={back} className="ks-btn-header ks-icon-btn" aria-label="Back">
            <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" className="w-5 h-5"><polyline points="15 18 9 12 15 6" /></svg>
          </button>
          <h2 className="text-xl font-semibold text-white">Application Detail</h2>
        </div>
        <ErrorState variant="not-found" title="Application not found" backLabel="Back" onBack={back} />
      </div>
    );
  }

  const grants = app.permission_rows || [];
  const pending = app.pending ?? grants.filter((g) => !g.granted).length;

  return (
    <div className="space-y-4">
      <PageActionsPill>
        <CardMenu
          ariaLabel={`Actions for application ${app.name}`}
          items={[
            { key: 'configure', label: 'Configure', tone: 'default' },
            { key: 'edit', label: 'Edit', tone: 'default' },
            { key: 'delete', label: deleting ? 'Deleting…' : 'Delete', tone: 'danger' },
          ]}
          onSelect={(k) => {
            if (k === 'configure') navigate(`/applications/${app.id}/configure`);
            if (k === 'edit') navigate(`/applications/${app.id}/edit`);
            if (k === 'delete') handleDelete();
          }}
        />
      </PageActionsPill>

      <GlassCard className="p-4">
        <div className="flex items-center gap-3">
          <span className="w-10 h-10 rounded-lg border border-white/10 flex items-center justify-center text-xl shrink-0" style={{ background: `${app.color || '#6366f1'}22` }}>
            {app.icon || '⚙️'}
          </span>
          <div className="flex-1 min-w-0">
            <h2 className="text-xl font-semibold text-white truncate flex items-center gap-2">
              {app.name}
              <span className="font-mono text-xs text-gray-400">v{app.version}</span>
              {app.active
                ? <span className="text-[10px] uppercase tracking-wide px-1.5 py-0.5 rounded-md border bg-emerald-900/30 border-emerald-700/30 text-emerald-200">Active</span>
                : <span className="text-[10px] uppercase tracking-wide px-1.5 py-0.5 rounded-md border bg-white/5 border-white/10 text-gray-300">Inactive</span>}
              {pending > 0 ? <span className="text-[10px] uppercase tracking-wide px-1.5 py-0.5 rounded-md border bg-amber-900/30 border-amber-700/30 text-amber-200">{pending} pending</span> : null}
              {app.archived ? <span className="text-[10px] uppercase tracking-wide px-1.5 py-0.5 rounded-md border bg-red-900/30 border-red-700/30 text-red-200">Archived</span> : null}
            </h2>
            <p className="text-xs text-gray-500 truncate">ID {app.id} · {app.slug} · {relativeTime(app.created_at)}</p>
            {app.description && <p className="text-sm text-gray-300 mt-1">{app.description}</p>}
          </div>
        </div>
      </GlassCard>

      <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
        <GlassCard className="p-3">
          <h4 className="text-xs uppercase tracking-wide text-gray-500">Details</h4>
          <div className="mt-2 space-y-1.5 text-sm">
            <div className="flex justify-between gap-2"><span className="text-gray-400">Slug</span><span className="text-white font-mono text-xs">{app.slug}</span></div>
            <div className="flex justify-between gap-2"><span className="text-gray-400">Category</span><span className="text-white">{app.category}</span></div>
            <div className="flex justify-between gap-2"><span className="text-gray-400">Runtime</span><span className="text-white font-mono text-xs">{app.runtime}</span></div>
            <div className="flex justify-between gap-2"><span className="text-gray-400">Entrypoint</span><span className="text-white font-mono text-xs truncate max-w-[160px]" title={app.entrypoint}>{app.entrypoint}</span></div>
            <div className="flex justify-between gap-2"><span className="text-gray-400">Source</span><span className="text-white font-mono text-xs">{app.source}{app.source_url ? ` · ${app.source_url.slice(0, 24)}…` : ''}</span></div>
          </div>
        </GlassCard>
        <GlassCard className="p-3">
          <h4 className="text-xs uppercase tracking-wide text-gray-500">Capabilities · {grants.length}</h4>
          <div className="mt-2 space-y-1.5 text-sm">
            {grants.length === 0 && <p className="text-gray-500 text-xs">No capabilities requested.</p>}
            {grants.slice(0, 5).map((g) => (
              <div key={g.id} className="flex justify-between gap-2">
                <span className="text-gray-300 text-xs truncate">{appCapabilityMeta(g.capability)?.label || g.capability}</span>
                <span className={g.granted ? 'text-emerald-300 text-xs' : 'text-amber-300 text-xs'}>{g.granted ? 'granted' : 'pending'}</span>
              </div>
            ))}
            {grants.length > 5 && <p className="text-[11px] text-gray-500">+{grants.length - 5} more — see Configure</p>}
          </div>
        </GlassCard>
        <GlassCard className="p-3">
          <h4 className="text-xs uppercase tracking-wide text-gray-500">Timeline</h4>
          <div className="mt-2 space-y-1.5 text-sm">
            <div className="flex justify-between gap-2"><span className="text-gray-400">Created</span><span className="text-white text-xs" title={formatDate(app.created_at)}>{relativeTime(app.created_at)}</span></div>
            <div className="flex justify-between gap-2"><span className="text-gray-400">Updated</span><span className="text-white text-xs" title={formatDate(app.updated_at)}>{relativeTime(app.updated_at)}</span></div>
            {app.owner_name && <div className="flex justify-between gap-2"><span className="text-gray-400">Owner</span><span className="text-white text-xs">{app.owner_name}</span></div>}
            <div className="pt-1 flex gap-2">
              <button onClick={() => navigate(`/applications/${app.id}/configure`)} className="flex-1 px-3 py-1.5 text-xs rounded-md bg-white text-black hover:bg-gray-200">Configure</button>
              <button onClick={() => navigate(`/applications/${app.id}/edit`)} className="px-3 py-1.5 text-xs rounded-md border border-white/10 bg-white/5 hover:bg-white/10 text-white">Edit</button>
            </div>
          </div>
        </GlassCard>
      </div>

      <GlassCard className="p-4">
        <div className="flex items-center justify-between gap-2 mb-2">
          <h4 className="text-xs uppercase tracking-wide text-gray-500">Installations · {installations.length}</h4>
          <button onClick={openInstall} className="text-xs px-2.5 py-1 rounded-md bg-white text-black hover:bg-gray-200">+ Install on node</button>
        </div>
        {installations.length === 0 ? (
          <p className="text-sm text-gray-500">No persistent installations yet. An installation runs the application as a supervised service on an edge node.</p>
        ) : (
          <div className="divide-y divide-white/5">
            {installations.map((i) => {
              const busy = instBusy || i.status === 'starting' || i.status === 'stopping';
              return (
                <div key={i.id} className="py-2 flex flex-wrap items-center gap-2 text-sm">
                  <span className="font-medium text-white">{i.name}</span>
                  <span className="text-[10px] uppercase tracking-wide px-1.5 py-0.5 rounded-md border bg-white/5 border-white/10 text-gray-300">{i.status}</span>
                  <span className="text-xs text-gray-500">node {i.node_id} · rev {i.revision}{i.auto_restart ? ' · auto-restart' : ''}</span>
                  {i.last_error && <span className="text-xs text-red-300 truncate max-w-[220px]" title={i.last_error}>{i.last_error}</span>}
                  <span className="ml-auto flex items-center gap-1.5">
                    {i.status === 'running' ? (
                      <button disabled={busy} onClick={() => void stopInstall(i.id)} className="text-xs px-2 py-1 rounded border border-amber-700/40 bg-amber-900/20 text-amber-200 disabled:opacity-50">Stop</button>
                    ) : (
                      <button disabled={busy} onClick={() => void startInstall(i.id)} className="text-xs px-2 py-1 rounded border border-emerald-700/40 bg-emerald-900/20 text-emerald-200 disabled:opacity-50">Start</button>
                    )}
                    <button disabled={busy} onClick={() => void refreshInstall(i.id)} className="text-xs px-2 py-1 rounded border border-white/10 bg-white/5 text-gray-300 disabled:opacity-50">Status</button>
                    <button onClick={() => void openLogs(i, 'stdout')} className="text-xs px-2 py-1 rounded border border-white/10 bg-white/5 text-gray-300">Logs</button>
                    <button disabled={busy} onClick={() => void removeInstall(i)} className="text-xs px-2 py-1 rounded border border-red-900/40 bg-red-900/20 text-red-200 disabled:opacity-50">Delete</button>
                  </span>
                </div>
              );
            })}
          </div>
        )}
      </GlassCard>

      <GlassCard className="p-4">
        <div className="flex items-center justify-between gap-2 mb-2">
          <h4 className="text-xs uppercase tracking-wide text-gray-500">Catalog secrets · {secrets.length}</h4>
          <button onClick={openSecrets} className="text-xs px-2.5 py-1 rounded-md border border-white/10 bg-white/5 text-gray-300 hover:bg-white/10">Manage secrets</button>
        </div>
        {secrets.length === 0 ? (
          <p className="text-sm text-gray-500">No catalog secrets. Values are encrypted at rest and injected into every run/installation; they are never returned by the API.</p>
        ) : (
          <div className="flex flex-wrap gap-1.5">
            {secrets.map((s) => (
              <span key={s.id} className="font-mono text-[11px] px-1.5 py-0.5 rounded border border-white/10 bg-white/5 text-gray-300">{s.key}</span>
            ))}
          </div>
        )}
      </GlassCard>

      <GlassCard className="p-4">
        <h4 className="text-xs uppercase tracking-wide text-gray-500 mb-2">Recent runs · {runs.length}</h4>
        {runs.length === 0 ? (
          <p className="text-sm text-gray-500">No runs recorded yet.</p>
        ) : (
          <div className="divide-y divide-white/5">
            {runs.map((r) => (
              <div key={r.id} className="py-2 flex items-center gap-3 text-sm">
                <span className={`text-[10px] uppercase tracking-wide px-1.5 py-0.5 rounded-md border shrink-0 ${runTone(r.status)}`}>{r.status}</span>
                <span className="text-gray-300 font-mono text-xs shrink-0">{r.target}/{r.exec_mode}</span>
                <span className="text-gray-500 font-mono text-xs shrink-0">exit {r.exit_code}</span>
                {r.node_name && <span className="text-gray-400 text-xs truncate">{r.node_name}</span>}
                <span className="ml-auto text-gray-500 text-xs shrink-0" title={formatDate(r.created_at)}>{relativeTime(r.created_at)}</span>
              </div>
            ))}
          </div>
        )}
      </GlassCard>

      {secretsOpen && (
        <div className="fixed inset-0 z-50 bg-black/60 flex items-center justify-center p-4" onClick={() => !secretBusy && setSecretsOpen(false)}>
          <GlassCard className="w-full max-w-lg p-5">
            <div onClick={(e) => e.stopPropagation()}>
              <h3 className="text-base font-semibold text-white mb-1">Catalog secrets</h3>
              <p className="text-xs text-gray-500 mb-3">Leave a value blank to keep/delete it. Only keys shown here are kept; secrets are sealed with the panel master key.</p>
              <div className="space-y-2">
                {Object.keys(secretDraft).map((key) => (
                  <label key={key} className="text-xs text-gray-400 block">
                    <span className="font-mono text-gray-300">{key}</span>
                    <input type="password" autoComplete="new-password" className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white" value={secretDraft[key]} onChange={(e) => setSecretDraft((p) => ({ ...p, [key]: e.target.value }))} placeholder="new value (optional)" />
                  </label>
                ))}
                {Object.keys(secretDraft).length === 0 && <p className="text-sm text-gray-500">No secrets defined yet — add keys below.</p>}
              </div>
              <div className="mt-3 flex gap-2">
                <input id="new-secret-key" placeholder="NEW_SECRET_KEY" className="flex-1 rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm font-mono text-white" />
                <button
                  type="button"
                  className="px-3 py-2 text-sm rounded-lg border border-white/10 text-gray-300 hover:bg-white/5"
                  onClick={() => {
                    const el = document.getElementById('new-secret-key') as HTMLInputElement | null;
                    const key = el?.value.trim() || '';
                    if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(key)) { setSecretErr('Secret key must be a POSIX identifier'); return; }
                    setSecretDraft((p) => ({ ...p, [key]: '' }));
                    if (el) el.value = '';
                    setSecretErr('');
                  }}
                >Add key</button>
                <button
                  type="button"
                  className="px-3 py-2 text-sm rounded-lg border border-red-900/40 text-red-200 hover:bg-red-900/20"
                  onClick={() => {
                    const el = document.getElementById('new-secret-key') as HTMLInputElement | null;
                    const key = el?.value.trim() || '';
                    if (!key) return;
                    setSecretDraft((p) => { const next = { ...p }; delete next[key]; return next; });
                  }}
                >Remove key</button>
              </div>
              {secretErr && <p className="mt-2 text-xs text-red-300">{secretErr}</p>}
              <div className="mt-5 flex justify-end gap-2">
                <button type="button" onClick={() => setSecretsOpen(false)} disabled={secretBusy} className="px-3 py-2 text-sm rounded-lg border border-white/10 text-gray-300 hover:bg-white/5">Cancel</button>
                <button type="button" onClick={() => void saveSecrets()} disabled={secretBusy} className="px-3 py-2 text-sm rounded-lg bg-white text-black hover:bg-gray-200 disabled:opacity-50">{secretBusy ? 'Saving…' : 'Save secrets'}</button>
              </div>
            </div>
          </GlassCard>
        </div>
      )}

      {instOpen && (
        <div className="fixed inset-0 z-50 bg-black/60 flex items-center justify-center p-4" onClick={() => !instBusy && setInstOpen(false)}>
          <GlassCard className="w-full max-w-lg p-5 max-h-[90vh] overflow-y-auto">
            <div onClick={(e) => e.stopPropagation()}>
              <h3 className="text-base font-semibold text-white mb-4">Install {app.name}</h3>
              <div className="space-y-3">
                <label className="text-xs text-gray-400 block">Name
                  <input className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white" value={instName} onChange={(e) => setInstName(e.target.value)} />
                </label>
                <label className="text-xs text-gray-400 block">Edge node
                  <select className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white" value={instNode} onChange={(e) => setInstNode(Number(e.target.value))}>
                    <option value={0}>— select —</option>
                    {nodes.map((n) => <option key={n.id} value={n.id}>{n.name} ({n.address})</option>)}
                  </select>
                </label>
                {(app.config_schema || []).map((f) => (
                  <label key={f.key} className="text-xs text-gray-400 block">
                    {f.label || f.key}{f.required ? ' *' : ''}
                    {f.type === 'textarea' ? (
                      <textarea className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white" rows={3} value={instConfig[f.key] ?? ''} onChange={(e) => setInstConfig((p) => ({ ...p, [f.key]: e.target.value }))} placeholder={f.placeholder} />
                    ) : (
                      <input type={f.type === 'secret' ? 'password' : f.type === 'number' ? 'number' : 'text'} className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white" value={instConfig[f.key] ?? ''} onChange={(e) => setInstConfig((p) => ({ ...p, [f.key]: e.target.value }))} placeholder={f.placeholder} />
                    )}
                    {f.description && <span className="block mt-0.5 text-[11px] text-gray-500">{f.description}</span>}
                  </label>
                ))}
                <div className="grid grid-cols-2 gap-2">
                  <label className="text-xs text-gray-400 block">Memory limit (MB, 0 = none)
                    <input type="number" min={0} className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white" value={instMemory} onChange={(e) => setInstMemory(Number(e.target.value) || 0)} />
                  </label>
                  <label className="text-xs text-gray-400 block">PID limit (0 = none)
                    <input type="number" min={0} className="mt-1 w-full rounded-lg bg-black/40 border border-white/10 px-3 py-2 text-sm text-white" value={instPids} onChange={(e) => setInstPids(Number(e.target.value) || 0)} />
                  </label>
                </div>
                <label className="text-xs text-gray-400 flex items-center gap-2">
                  <input type="checkbox" checked={instAutoRestart} onChange={(e) => setInstAutoRestart(e.target.checked)} /> Restart automatically on failure
                </label>
              </div>
              {instErr && <p className="mt-3 text-xs text-red-300">{instErr}</p>}
              <div className="mt-5 flex justify-end gap-2">
                <button type="button" onClick={() => setInstOpen(false)} disabled={instBusy} className="px-3 py-2 text-sm rounded-lg border border-white/10 text-gray-300 hover:bg-white/5">Cancel</button>
                <button type="button" onClick={() => void createInstall()} disabled={instBusy} className="px-3 py-2 text-sm rounded-lg bg-white text-black hover:bg-gray-200 disabled:opacity-50">{instBusy ? 'Creating…' : 'Create installation'}</button>
              </div>
            </div>
          </GlassCard>
        </div>
      )}

      {logsFor && (
        <div className="fixed inset-0 z-50 bg-black/60 flex items-center justify-center p-4" onClick={() => setLogsFor(null)}>
          <GlassCard className="w-full max-w-3xl p-5">
            <div onClick={(e) => e.stopPropagation()}>
              <div className="flex items-center justify-between gap-2 mb-3">
                <h3 className="text-base font-semibold text-white">Logs · {logsFor.name}</h3>
                <div className="flex gap-1.5">
                  <button onClick={() => void openLogs(logsFor, 'stdout')} className={`text-xs px-2 py-1 rounded border ${logsStream === 'stdout' ? 'border-white/30 bg-white/10 text-white' : 'border-white/10 text-gray-400'}`}>stdout</button>
                  <button onClick={() => void openLogs(logsFor, 'stderr')} className={`text-xs px-2 py-1 rounded border ${logsStream === 'stderr' ? 'border-white/30 bg-white/10 text-white' : 'border-white/10 text-gray-400'}`}>stderr</button>
                  <button onClick={() => setLogsFor(null)} className="text-xs px-2 py-1 rounded border border-white/10 text-gray-300">Close</button>
                </div>
              </div>
              <pre className="max-h-[60vh] overflow-auto rounded-lg bg-black/60 border border-white/10 p-3 text-xs text-gray-200 whitespace-pre-wrap">{logsData}</pre>
            </div>
          </GlassCard>
        </div>
      )}

      <div className="flex gap-2">
        <button onClick={() => navigate(`/applications/${app.id}/configure`)} className="px-4 py-2 text-sm rounded-lg bg-white text-black hover:bg-gray-200">Configure</button>
        {app.archived ? (
          <>
            <button onClick={() => void handleRestore()} className="px-4 py-2 text-sm rounded-lg border border-emerald-900/40 bg-emerald-900/20 hover:bg-emerald-900/30 text-emerald-200">Restore</button>
            <button onClick={() => void handlePurge()} className="px-4 py-2 text-sm rounded-lg border border-red-900/40 bg-red-900/20 hover:bg-red-900/30 text-red-200">Purge</button>
          </>
        ) : (
          <button onClick={handleDelete} disabled={deleting} className="px-4 py-2 text-sm rounded-lg border border-red-900/40 bg-red-900/20 hover:bg-red-900/30 text-red-200 disabled:opacity-50">{deleting ? 'Archiving…' : 'Archive'}</button>
        )}
        <button onClick={back} className="ml-auto px-4 py-2 text-sm rounded-lg border border-white/10 bg-white/5 hover:bg-white/10 text-gray-300">Back to applications</button>
      </div>
    </div>
  );
};
export default ApplicationDetail;
