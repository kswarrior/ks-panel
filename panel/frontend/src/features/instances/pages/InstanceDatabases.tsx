import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  cancelInstanceDatabaseBackup,
  createInstanceDatabase,
  createInstanceDatabaseBackup,
  deleteInstanceDatabase,
  deleteInstanceDatabaseBackup,
  downloadInstanceDatabaseBackup,
  exportInstanceDatabase,
  getInstanceDatabases,
  listInstanceDatabaseBackups,
  restoreInstanceDatabaseBackup,
  retryInstanceDatabaseProvisioning,
  revealInstanceDatabasePassword,
  rotateInstanceDatabasePassword,
  testInstanceDatabase,
  updateExternalDatabaseCredentials,
  type BackupsSnapshot,
  type DatabaseBackup,
  type DatabaseMode,
  type InstanceDatabase,
  type InstanceDatabasesSnapshot,
} from '@/features/instances/api/instanceDatabases';
import { useConfirm } from '@/shared/stores/confirmStore';
import Modal from '@/shared/components/ui/Modal';

function toast(msg: string, type: 'success' | 'error' | 'info' = 'info') {
  window.dispatchEvent(new CustomEvent('ks-toast', { detail: { message: msg, type } }));
}

function errText(e: unknown, fallback: string): string {
  const err = e as { response?: { data?: { error?: unknown } | string }; message?: string };
  const data = err?.response?.data;
  if (typeof data === 'string' && data) return data;
  if (data && typeof data === 'object' && typeof data.error === 'string') return data.error;
  return err?.message || fallback;
}

function copyText(t: string) {
  const done = () => toast('Copied to clipboard', 'success');
  if (navigator.clipboard && navigator.clipboard.writeText) {
    navigator.clipboard.writeText(t).then(done, () => toast('Copy failed', 'error'));
    return;
  }
  try {
    const ta = document.createElement('textarea');
    ta.value = t;
    document.body.appendChild(ta);
    ta.select();
    document.execCommand('copy');
    document.body.removeChild(ta);
    done();
  } catch {
    toast('Copy failed', 'error');
  }
}

function downloadText(filename: string, content: string, contentType: string) {
  const blob = new Blob([content], { type: contentType });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}

function formatBytes(n: number): string {
  if (!n) return '—';
  const units = ['B', 'KB', 'MB', 'GB'];
  let v = n;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i += 1; }
  return `${v.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
}

function formatTime(s?: string): string {
  if (!s) return '—';
  const d = new Date(s.replace(' ', 'T'));
  if (Number.isNaN(d.getTime())) return s;
  return d.toLocaleString();
}

const btnPrimary = 'px-3 py-1.5 rounded-md text-sm bg-white text-black hover:bg-gray-200 disabled:opacity-50 transition-colors';
const btnGhost = 'px-3 py-1.5 rounded-md text-sm border border-white/10 bg-white/5 text-white hover:bg-white/10 disabled:opacity-50 transition-colors';
const btnDanger = 'px-3 py-1.5 rounded-md text-sm bg-red-800 text-white hover:bg-red-700 disabled:opacity-50 transition-colors';

const ENGINE_DEFAULT_PORT: Record<string, number> = {
  mysql: 3306,
  mariadb: 3306,
  postgres: 5432,
  mongodb: 27017,
  redis: 6379,
};

const FALLBACK_ENGINES = Object.keys(ENGINE_DEFAULT_PORT);
const NAME_RE = /^[a-z][a-z0-9_]{0,31}$/;
const HOST_RE = /^[A-Za-z0-9_.:-]{1,255}$/;
const USERNAME_RE = /^[A-Za-z0-9_]{1,64}$/;

const STATE_STYLE: Record<string, string> = {
  ACTIVE: 'ks-badge uppercase text-emerald-300 border-emerald-500/30',
  PENDING: 'ks-badge uppercase text-amber-300 border-amber-500/30',
  PROVISIONING: 'ks-badge uppercase text-amber-300 border-amber-500/30',
  ROTATING: 'ks-badge uppercase text-amber-300 border-amber-500/30',
  DELETING: 'ks-badge uppercase text-amber-300 border-amber-500/30',
  FAILED: 'ks-badge uppercase text-red-300 border-red-500/30',
  DELETE_FAILED: 'ks-badge uppercase text-red-300 border-red-500/30',
  RECOVERY_REQUIRED: 'ks-badge uppercase text-red-300 border-red-500/30',
};

interface FormState {
  name: string;
  engine: string;
  mode: DatabaseMode;
  hostId: number;
  host: string;
  port: number;
  username: string;
  password: string;
}

const emptyForm = (): FormState => ({
  name: '',
  engine: 'mysql',
  mode: 'external',
  hostId: 0,
  host: '127.0.0.1',
  port: ENGINE_DEFAULT_PORT.mysql,
  username: '',
  password: '',
});

interface CredentialForm {
  host: string;
  port: number;
  username: string;
  password: string;
}

const InstanceDatabases: React.FC<{ instanceId: number }> = ({ instanceId }) => {
  const confirm = useConfirm();
  const [snapshot, setSnapshot] = useState<InstanceDatabasesSnapshot | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [modalOpen, setModalOpen] = useState(false);
  const [form, setForm] = useState<FormState>(emptyForm);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');
  const [revealed, setRevealed] = useState<Record<number, string>>({});
  const [busyId, setBusyId] = useState<number | null>(null);
  const [oneTime, setOneTime] = useState<{ name: string; password: string; warning?: string } | null>(null);

  const [deleteTarget, setDeleteTarget] = useState<InstanceDatabase | null>(null);
  const [deleteDatabase, setDeleteDatabase] = useState(false);
  const [confirmName, setConfirmName] = useState('');

  const [credTarget, setCredTarget] = useState<InstanceDatabase | null>(null);
  const [credForm, setCredForm] = useState<CredentialForm>({ host: '', port: 3306, username: '', password: '' });
  const [credError, setCredError] = useState('');

  const [exportTarget, setExportTarget] = useState<InstanceDatabase | null>(null);
  const [exportFormat, setExportFormat] = useState<'json' | 'env' | 'uri'>('json');
  const [exportPassword, setExportPassword] = useState(false);
  const [exportResult, setExportResult] = useState<{ filename: string; content: string; contentType: string } | null>(null);
  const [exporting, setExporting] = useState(false);

  const [backupTarget, setBackupTarget] = useState<InstanceDatabase | null>(null);
  const [backups, setBackups] = useState<BackupsSnapshot | null>(null);
  const [backupsLoading, setBackupsLoading] = useState(false);
  const [backupBusy, setBackupBusy] = useState<number | 'create' | null>(null);
  const backupPoll = useRef<number | null>(null);

  const load = useCallback(async () => {
    if (!instanceId) return;
    setLoading(true);
    setError('');
    try {
      setSnapshot(await getInstanceDatabases(instanceId));
    } catch (e: unknown) {
      setError(errText(e, 'Failed to load databases'));
    } finally {
      setLoading(false);
    }
  }, [instanceId]);

  useEffect(() => { void load(); }, [load]);

  const perms = snapshot?.permissions;
  const canManage = snapshot?.can_manage ?? false;
  const engines = snapshot?.engines && snapshot.engines.length > 0 ? snapshot.engines : FALLBACK_ENGINES;
  const hostChoices = (snapshot?.managed_hosts ?? []).filter(
    (h) => h.engine === form.engine && h.available,
  );

  const updateForm = <K extends keyof FormState>(key: K, value: FormState[K]) => {
    setForm((prev) => ({ ...prev, [key]: value }));
  };

  const changeEngine = (engine: string) => {
    setForm((prev) => ({ ...prev, engine, hostId: 0, port: ENGINE_DEFAULT_PORT[engine] ?? prev.port }));
  };

  const openCreate = () => {
    setForm(emptyForm());
    setFormError('');
    setModalOpen(true);
  };

  const validate = (): string => {
    if (!NAME_RE.test(form.name.trim().toLowerCase())) {
      return 'Name must start with a letter and contain only lowercase letters, digits and underscores (max 32).';
    }
    if (form.mode === 'external') {
      if (!HOST_RE.test(form.host.trim())) return 'Enter a valid database host.';
      if (!Number.isInteger(form.port) || form.port < 1 || form.port > 65535) return 'Port must be 1-65535.';
      if (form.username.trim() !== '' && !USERNAME_RE.test(form.username.trim())) {
        return 'Username may contain only letters, digits and underscores (max 64).';
      }
    }
    if (form.password !== '' && (form.password.length < 8 || form.password.length > 128)) {
      return 'Password must be 8-128 characters (leave blank to generate one).';
    }
    return '';
  };

  const save = async () => {
    const problem = validate();
    if (problem) { setFormError(problem); return; }
    setSaving(true);
    setFormError('');
    try {
      const result = await createInstanceDatabase(instanceId, {
        name: form.name.trim().toLowerCase(),
        engine: form.engine,
        mode: form.mode,
        ...(form.mode === 'managed'
          ? { host_id: form.hostId || undefined }
          : { host: form.host.trim(), port: form.port, username: form.username.trim() }),
        password: form.password,
      });
      setOneTime({ name: result.database.name, password: result.password, warning: result.warning });
      setModalOpen(false);
      toast(result.warning ? 'Allocation created with a warning' : 'Database created', result.warning ? 'info' : 'success');
      await load();
    } catch (e: unknown) {
      const text = errText(e, 'Failed to create database');
      setFormError(text);
      toast(text, 'error');
    } finally {
      setSaving(false);
    }
  };

  const handleReveal = async (db: InstanceDatabase) => {
    setBusyId(db.id);
    try {
      const password = await revealInstanceDatabasePassword(instanceId, db.id);
      setRevealed((prev) => ({ ...prev, [db.id]: password }));
    } catch (e: unknown) {
      toast(errText(e, 'Failed to reveal password'), 'error');
    } finally {
      setBusyId(null);
    }
  };

  const hidePassword = (id: number) => {
    setRevealed((prev) => {
      const next = { ...prev };
      delete next[id];
      return next;
    });
  };

  const handleRotate = async (db: InstanceDatabase) => {
    const ok = await confirm({
      title: 'Rotate database password?',
      message: `The panel changes the login password for "${db.name}" on the host and stores the new value. Update the application using it.`,
      confirmLabel: 'Rotate',
      tone: 'default',
    });
    if (!ok) return;
    setBusyId(db.id);
    try {
      const password = await rotateInstanceDatabasePassword(instanceId, db.id);
      setRevealed((prev) => ({ ...prev, [db.id]: password }));
      toast('Database password rotated', 'success');
      await load();
    } catch (e: unknown) {
      toast(errText(e, 'Failed to rotate password'), 'error');
    } finally {
      setBusyId(null);
    }
  };

  const handleTest = async (db: InstanceDatabase) => {
    setBusyId(db.id);
    try {
      const res = await testInstanceDatabase(instanceId, db.id);
      toast(res.engine_version ? `Connection OK — ${res.engine_version}` : 'Connection OK', 'success');
    } catch (e: unknown) {
      toast(errText(e, 'Connection test failed'), 'error');
    } finally {
      setBusyId(null);
    }
  };

  const handleRetry = async (db: InstanceDatabase) => {
    setBusyId(db.id);
    try {
      await retryInstanceDatabaseProvisioning(instanceId, db.id);
      toast('Provisioning retried', 'success');
      await load();
    } catch (e: unknown) {
      toast(errText(e, 'Provisioning retry failed'), 'error');
    } finally {
      setBusyId(null);
    }
  };

  const openDelete = (db: InstanceDatabase) => {
    setDeleteTarget(db);
    setDeleteDatabase(false);
    setConfirmName('');
  };

  const submitDelete = async () => {
    if (!deleteTarget) return;
    if (deleteDatabase && confirmName.trim() !== deleteTarget.name) {
      toast('Type the database name exactly to confirm deletion', 'error');
      return;
    }
    setBusyId(deleteTarget.id);
    try {
      await deleteInstanceDatabase(instanceId, deleteTarget.id, deleteDatabase
        ? { deleteDatabase: true, confirmName: confirmName.trim() }
        : undefined);
      toast(deleteDatabase ? 'Database and allocation deleted' : 'Allocation removed', 'success');
      setDeleteTarget(null);
      setRevealed((prev) => {
        const next = { ...prev };
        delete next[deleteTarget.id];
        return next;
      });
      await load();
    } catch (e: unknown) {
      toast(errText(e, 'Failed to delete database'), 'error');
    } finally {
      setBusyId(null);
    }
  };

  const openCredentials = (db: InstanceDatabase) => {
    setCredTarget(db);
    setCredForm({ host: db.host, port: db.port, username: db.username, password: '' });
    setCredError('');
  };

  const saveCredentials = async () => {
    if (!credTarget) return;
    if (!HOST_RE.test(credForm.host.trim())) { setCredError('Enter a valid host.'); return; }
    if (!Number.isInteger(credForm.port) || credForm.port < 1 || credForm.port > 65535) { setCredError('Port must be 1-65535.'); return; }
    if (!USERNAME_RE.test(credForm.username.trim())) { setCredError('Invalid username.'); return; }
    if (credForm.password.length < 8 || credForm.password.length > 128) { setCredError('Password must be 8-128 characters.'); return; }
    setSaving(true);
    setCredError('');
    try {
      await updateExternalDatabaseCredentials(instanceId, credTarget.id, {
        host: credForm.host.trim(), port: credForm.port,
        username: credForm.username.trim(), password: credForm.password,
      });
      toast('Connection credentials updated', 'success');
      setCredTarget(null);
      await load();
    } catch (e: unknown) {
      setCredError(errText(e, 'Failed to update credentials'));
    } finally {
      setSaving(false);
    }
  };

  const openExport = (db: InstanceDatabase) => {
    setExportTarget(db);
    setExportFormat('json');
    setExportPassword(false);
    setExportResult(null);
  };

  const runExport = async () => {
    if (!exportTarget) return;
    setExporting(true);
    try {
      const res = await exportInstanceDatabase(instanceId, exportTarget.id, exportFormat, exportPassword);
      setExportResult({ filename: res.filename, content: res.content, contentType: res.content_type });
      toast('Configuration generated', 'success');
    } catch (e: unknown) {
      toast(errText(e, 'Export failed'), 'error');
    } finally {
      setExporting(false);
    }
  };

  const loadBackups = useCallback(async (databaseId: number, silent = false) => {
    if (!silent) setBackupsLoading(true);
    try {
      setBackups(await listInstanceDatabaseBackups(instanceId, databaseId));
    } catch (e: unknown) {
      if (!silent) toast(errText(e, 'Failed to load backups'), 'error');
    } finally {
      if (!silent) setBackupsLoading(false);
    }
  }, [instanceId]);

  const openBackups = (db: InstanceDatabase) => {
    setBackupTarget(db);
    setBackups(null);
    void loadBackups(db.id);
  };

  const closeBackups = () => {
    setBackupTarget(null);
    setBackups(null);
    if (backupPoll.current) {
      window.clearInterval(backupPoll.current);
      backupPoll.current = null;
    }
  };

  useEffect(() => {
    if (!backupTarget) return undefined;
    const busy = (backups?.backups ?? []).some(
      (b) => b.status === 'PENDING' || b.status === 'RUNNING' || b.restore_status === 'RUNNING',
    );
    if (!busy) {
      if (backupPoll.current) { window.clearInterval(backupPoll.current); backupPoll.current = null; }
      return undefined;
    }
    if (backupPoll.current) return undefined;
    backupPoll.current = window.setInterval(() => { void loadBackups(backupTarget.id, true); }, 4000);
    return () => {
      if (backupPoll.current) { window.clearInterval(backupPoll.current); backupPoll.current = null; }
    };
  }, [backups, backupTarget, loadBackups]);

  const handleCreateBackup = async () => {
    if (!backupTarget) return;
    setBackupBusy('create');
    try {
      await createInstanceDatabaseBackup(instanceId, backupTarget.id);
      toast('Backup started', 'success');
      await loadBackups(backupTarget.id, true);
    } catch (e: unknown) {
      toast(errText(e, 'Failed to start backup'), 'error');
    } finally {
      setBackupBusy(null);
    }
  };

  const handleCancelBackup = async (b: DatabaseBackup) => {
    if (!backupTarget) return;
    setBackupBusy(b.id);
    try {
      await cancelInstanceDatabaseBackup(instanceId, backupTarget.id, b.id);
      toast('Backup cancellation requested', 'info');
      await loadBackups(backupTarget.id, true);
    } catch (e: unknown) {
      toast(errText(e, 'Failed to cancel backup'), 'error');
    } finally {
      setBackupBusy(null);
    }
  };

  const handleRestoreBackup = async (b: DatabaseBackup) => {
    if (!backupTarget) return;
    const ok = await confirm({
      title: 'Restore this backup?',
      message: `Restoring overwrites current data in "${backupTarget.name}" with the contents of ${b.filename}. This cannot be undone.`,
      confirmLabel: 'Restore',
      tone: 'danger',
    });
    if (!ok) return;
    setBackupBusy(b.id);
    try {
      await restoreInstanceDatabaseBackup(instanceId, backupTarget.id, b.id);
      toast('Restore started', 'success');
      await loadBackups(backupTarget.id, true);
    } catch (e: unknown) {
      toast(errText(e, 'Failed to start restore'), 'error');
    } finally {
      setBackupBusy(null);
    }
  };

  const handleDownloadBackup = async (b: DatabaseBackup) => {
    if (!backupTarget) return;
    setBackupBusy(b.id);
    try {
      const blob = await downloadInstanceDatabaseBackup(instanceId, backupTarget.id, b.id);
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = b.filename || `backup-${b.id}.sql`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
    } catch (e: unknown) {
      toast(errText(e, 'Download failed'), 'error');
    } finally {
      setBackupBusy(null);
    }
  };

  const handleDeleteBackup = async (b: DatabaseBackup) => {
    if (!backupTarget) return;
    const ok = await confirm({
      title: 'Delete backup?',
      message: `Delete ${b.filename || `backup #${b.id}`} from panel storage. This cannot be undone.`,
      confirmLabel: 'Delete',
      tone: 'danger',
    });
    if (!ok) return;
    setBackupBusy(b.id);
    try {
      await deleteInstanceDatabaseBackup(instanceId, backupTarget.id, b.id);
      toast('Backup deleted', 'success');
      await loadBackups(backupTarget.id, true);
    } catch (e: unknown) {
      toast(errText(e, 'Failed to delete backup'), 'error');
    } finally {
      setBackupBusy(null);
    }
  };

  const backupsSupported = snapshot?.backup_engines.includes(backupTarget?.engine ?? '') ?? false;

  return (
    <div className="space-y-4">
      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div className="min-w-0">
          <h2 className="text-xl font-semibold" style={{ color: 'var(--ks-heading)' }}>Databases</h2>
          <p className="text-xs text-gray-500 mt-1">
            Connection records and panel-provisioned databases for this instance. Managed databases are created on administrator-configured hosts.
          </p>
        </div>
        <div className="flex items-center gap-2 flex-wrap">
          <button type="button" onClick={() => void load()} disabled={loading || saving} className={btnGhost} aria-label={loading ? 'Refreshing…' : 'Refresh'}>
            {loading ? 'Refreshing…' : 'Refresh'}
          </button>
          {perms?.create && (
            <button type="button" onClick={openCreate} disabled={saving || loading} className={btnPrimary}>
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4 mr-1 inline" aria-hidden="true"><path d="M12 5v14M5 12h14" /></svg>
              New database
            </button>
          )}
        </div>
      </div>

      {oneTime && (
        <div className="glass-card rounded-xl p-4" role="status">
          <div className="flex items-start justify-between gap-3 flex-wrap">
            <div className="min-w-0">
              <p className="text-sm text-gray-200">
                Password for <span className="font-mono text-white">{oneTime.name}</span>
              </p>
              <p className="text-[11px] text-gray-500 mt-1">
                Copy it now — the list only shows it again through the audited reveal action.
              </p>
              {oneTime.warning && <p className="text-[11px] text-amber-300 mt-1">{oneTime.warning}</p>}
            </div>
            <div className="flex items-center gap-2 flex-wrap">
              <code className="font-mono text-sm text-white break-all">{oneTime.password}</code>
              <button type="button" className={btnGhost} onClick={() => copyText(oneTime.password)}>Copy</button>
              <button type="button" className={btnGhost} onClick={() => setOneTime(null)}>Dismiss</button>
            </div>
          </div>
        </div>
      )}

      <div className="glass-card rounded-xl p-6 space-y-4">
        {error && (
          <div className="ks-card" role="alert" style={{ borderColor: 'var(--ks-bad-line)', color: 'var(--ks-bad)', fontSize: 12 }}>{error}</div>
        )}
        {loading && !snapshot ? (
          <div className="space-y-2 animate-pulse" aria-busy="true">
            <div className="h-4 w-40 rounded bg-neutral-800" />
            <div className="h-4 w-64 rounded bg-neutral-800" />
            <div className="h-4 w-52 rounded bg-neutral-800" />
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="text-left border-b border-white/10 text-gray-400">
                  <th className="px-3 py-2 font-medium">Name</th>
                  <th className="px-3 py-2 font-medium">Engine</th>
                  <th className="px-3 py-2 font-medium">Allocation</th>
                  <th className="px-3 py-2 font-medium">Endpoint</th>
                  <th className="px-3 py-2 font-medium">Username</th>
                  <th className="px-3 py-2 font-medium">Password</th>
                  <th className="px-3 py-2 font-medium text-right">Actions</th>
                </tr>
              </thead>
              <tbody>
                {snapshot?.databases.length === 0 ? (
                  <tr>
                    <td colSpan={7} className="px-3 py-8 text-center text-gray-500">No databases yet.</td>
                  </tr>
                ) : snapshot?.databases.map((db) => (
                  <tr key={db.id} className="border-t border-white/5 align-top">
                    <td className="px-3 py-2 font-mono text-gray-200">
                      {db.name}
                      {db.last_error && (
                        <p className="mt-1 text-[11px] text-red-300 max-w-xs break-words">{db.last_error}</p>
                      )}
                    </td>
                    <td className="px-3 py-2"><span className="ks-badge uppercase">{db.engine}</span></td>
                    <td className="px-3 py-2 text-xs">
                      {db.managed ? (
                        <div className="space-y-1">
                          <span className={STATE_STYLE[db.state ?? ''] ?? 'ks-badge uppercase'}>{db.state || 'MANAGED'}</span>
                          <p className="text-gray-400">{db.host_name || 'managed host'}</p>
                          {db.engine_version && <p className="text-gray-500 font-mono">{db.engine_version}</p>}
                        </div>
                      ) : (
                        <span className="text-gray-500">External</span>
                      )}
                    </td>
                    <td className="px-3 py-2 font-mono text-gray-300 break-all">{db.host}:{db.port}</td>
                    <td className="px-3 py-2 font-mono text-gray-300 break-all">{db.username || '—'}</td>
                    <td className="px-3 py-2 font-mono text-gray-300">
                      {revealed[db.id] ? (
                        <span className="break-all">{revealed[db.id]}</span>
                      ) : (
                        <span className="text-gray-500">•••• (vaulted)</span>
                      )}
                    </td>
                    <td className="px-3 py-2 text-right">
                      <div className="flex items-center justify-end gap-2 flex-wrap">
                        {perms?.view_password && (revealed[db.id] ? (
                          <>
                            <button type="button" className={btnGhost} onClick={() => copyText(revealed[db.id])}>Copy</button>
                            <button type="button" className={btnGhost} onClick={() => hidePassword(db.id)}>Hide</button>
                          </>
                        ) : (
                          <button type="button" className={btnGhost} onClick={() => void handleReveal(db)} disabled={busyId === db.id}>
                            {busyId === db.id ? 'Revealing…' : 'Reveal'}
                          </button>
                        ))}
                        {db.managed && perms?.test_connection && db.state === 'ACTIVE' && (
                          <button type="button" className={btnGhost} onClick={() => void handleTest(db)} disabled={busyId === db.id}>Test</button>
                        )}
                        {db.managed && perms?.rotate_password && (
                          <button type="button" className={btnGhost} onClick={() => void handleRotate(db)} disabled={busyId === db.id}>Rotate</button>
                        )}
                        {!db.managed && perms?.update && (
                          <button type="button" className={btnGhost} onClick={() => openCredentials(db)} disabled={busyId === db.id}>Credentials</button>
                        )}
                        {db.managed && perms?.update && (db.state === 'FAILED' || db.state === 'PENDING' || db.state === 'RECOVERY_REQUIRED') && (
                          <button type="button" className={btnGhost} onClick={() => void handleRetry(db)} disabled={busyId === db.id}>Retry</button>
                        )}
                        {perms?.export && (
                          <button type="button" className={btnGhost} onClick={() => openExport(db)} disabled={busyId === db.id}>Export</button>
                        )}
                        {db.managed && perms?.backup && (
                          <button type="button" className={btnGhost} onClick={() => openBackups(db)} disabled={busyId === db.id}>Backups</button>
                        )}
                        {perms?.delete && (
                          <button type="button" className={btnDanger} onClick={() => openDelete(db)} disabled={busyId === db.id}>Delete</button>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        <p className="text-[11px] text-gray-500">
          {snapshot?.max_databases ?? 25} database records per instance. External allocations store connection metadata only; the panel never dials them.
        </p>
      </div>

      <Modal
        open={modalOpen}
        onClose={() => { if (!saving) { setModalOpen(false); setFormError(''); } }}
        title="New database"
        footer={(
          <>
            <button type="button" className={btnGhost} onClick={() => { setModalOpen(false); setFormError(''); }} disabled={saving}>Cancel</button>
            <button type="button" className={btnPrimary} onClick={() => void save()} disabled={saving}>
              {saving ? 'Creating…' : 'Create'}
            </button>
          </>
        )}
      >
        {formError && <p className="text-xs" role="alert" style={{ color: 'var(--ks-bad)' }}>{formError}</p>}
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <label className="block text-xs text-gray-400" htmlFor="instance-db-name">
            Database name
            <input
              id="instance-db-name"
              value={form.name}
              onChange={(e) => updateForm('name', e.target.value)}
              placeholder="game_data"
              autoComplete="off"
              className="glass-field w-full mt-1 font-mono"
            />
          </label>
          <label className="block text-xs text-gray-400" htmlFor="instance-db-engine">
            Engine
            <select
              id="instance-db-engine"
              value={form.engine}
              onChange={(e) => changeEngine(e.target.value)}
              className="glass-field w-full mt-1"
            >
              {engines.map((engine) => <option key={engine} value={engine}>{engine}</option>)}
            </select>
          </label>
        </div>
        <fieldset className="space-y-2">
          <legend className="text-xs text-gray-400">Provisioning</legend>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              className={form.mode === 'external' ? btnPrimary : btnGhost}
              aria-pressed={form.mode === 'external'}
              onClick={() => updateForm('mode', 'external')}
            >
              External (record only)
            </button>
            <button
              type="button"
              className={form.mode === 'managed' ? btnPrimary : btnGhost}
              aria-pressed={form.mode === 'managed'}
              onClick={() => updateForm('mode', 'managed')}
            >
              Panel-provisioned
            </button>
          </div>
          <p className="text-[11px] text-gray-500">
            {form.mode === 'external'
              ? 'The panel stores these connection details; create the matching database and user yourself.'
              : 'The panel creates the database and login on a managed host, then seals the password in the vault.'}
          </p>
        </fieldset>
        {form.mode === 'external' ? (
          <>
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <label className="block text-xs text-gray-400 sm:col-span-2" htmlFor="instance-db-host">
                Host
                <input
                  id="instance-db-host"
                  value={form.host}
                  onChange={(e) => updateForm('host', e.target.value)}
                  placeholder="127.0.0.1"
                  autoComplete="off"
                  className="glass-field w-full mt-1 font-mono"
                />
              </label>
              <label className="block text-xs text-gray-400" htmlFor="instance-db-port">
                Port
                <input
                  id="instance-db-port"
                  type="number"
                  min={1}
                  max={65535}
                  value={form.port}
                  onChange={(e) => updateForm('port', Number(e.target.value))}
                  className="glass-field w-full mt-1 font-mono"
                />
              </label>
            </div>
            <label className="block text-xs text-gray-400" htmlFor="instance-db-username">
              Username (optional)
              <input
                id="instance-db-username"
                value={form.username}
                onChange={(e) => updateForm('username', e.target.value)}
                placeholder="generated from the instance id and database name"
                autoComplete="off"
                className="glass-field w-full mt-1 font-mono"
              />
            </label>
          </>
        ) : (
          <label className="block text-xs text-gray-400" htmlFor="instance-db-managed-host">
            Managed host
            <select
              id="instance-db-managed-host"
              value={form.hostId}
              onChange={(e) => updateForm('hostId', Number(e.target.value))}
              className="glass-field w-full mt-1"
            >
              <option value={0}>Auto-select the best available host</option>
              {hostChoices.map((h) => (
                <option key={h.id} value={h.id}>
                  {h.name} ({h.engine}, {h.health})
                </option>
              ))}
            </select>
            {hostChoices.length === 0 && (
              <p className="text-[11px] text-amber-300 mt-1">
                No available host is configured for this engine. Ask an administrator to add one.
              </p>
            )}
          </label>
        )}
        <label className="block text-xs text-gray-400" htmlFor="instance-db-password">
          Password (optional)
          <input
            id="instance-db-password"
            value={form.password}
            onChange={(e) => updateForm('password', e.target.value)}
            placeholder="Leave blank to generate a strong password"
            autoComplete="new-password"
            className="glass-field w-full mt-1 font-mono"
          />
        </label>
      </Modal>

      <Modal
        open={!!deleteTarget}
        onClose={() => { if (busyId === null) setDeleteTarget(null); }}
        title={deleteTarget?.managed && deleteDatabase ? 'Delete database permanently' : 'Remove database allocation'}
        footer={(
          <>
            <button type="button" className={btnGhost} onClick={() => setDeleteTarget(null)} disabled={busyId !== null}>Cancel</button>
            <button type="button" className={btnDanger} onClick={() => void submitDelete()} disabled={busyId !== null}>
              {busyId !== null ? 'Deleting…' : deleteDatabase ? 'Delete database' : 'Remove allocation'}
            </button>
          </>
        )}
      >
        {deleteTarget && (
          <div className="space-y-3 text-sm text-gray-300">
            <p>
              {deleteTarget.managed
                ? `Choose what to remove for "${deleteTarget.name}".`
                : `Removing "${deleteTarget.name}" deletes only the panel record. The database on your server is never touched.`}
            </p>
            {deleteTarget.managed && (
              <>
                <label className="flex items-start gap-2 text-xs text-gray-300">
                  <input
                    type="checkbox"
                    checked={deleteDatabase}
                    onChange={(e) => setDeleteDatabase(e.target.checked)}
                    className="mt-0.5"
                  />
                  <span>
                    Also drop the remote database and login. This is irreversible.
                  </span>
                </label>
                {deleteDatabase && (
                  <label className="block text-xs text-gray-400">
                    Type <span className="font-mono text-white">{deleteTarget.name}</span> to confirm
                    <input
                      value={confirmName}
                      onChange={(e) => setConfirmName(e.target.value)}
                      className="glass-field w-full mt-1 font-mono"
                      autoComplete="off"
                    />
                  </label>
                )}
              </>
            )}
          </div>
        )}
      </Modal>

      <Modal
        open={!!credTarget}
        onClose={() => { if (!saving) setCredTarget(null); }}
        title="Edit external credentials"
        footer={(
          <>
            <button type="button" className={btnGhost} onClick={() => setCredTarget(null)} disabled={saving}>Cancel</button>
            <button type="button" className={btnPrimary} onClick={() => void saveCredentials()} disabled={saving}>
              {saving ? 'Saving…' : 'Save'}
            </button>
          </>
        )}
      >
        {credError && <p className="text-xs" role="alert" style={{ color: 'var(--ks-bad)' }}>{credError}</p>}
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
          <label className="block text-xs text-gray-400 sm:col-span-2">
            Host
            <input value={credForm.host} onChange={(e) => setCredForm((p) => ({ ...p, host: e.target.value }))} className="glass-field w-full mt-1 font-mono" autoComplete="off" />
          </label>
          <label className="block text-xs text-gray-400">
            Port
            <input type="number" min={1} max={65535} value={credForm.port} onChange={(e) => setCredForm((p) => ({ ...p, port: Number(e.target.value) }))} className="glass-field w-full mt-1 font-mono" />
          </label>
        </div>
        <label className="block text-xs text-gray-400">
          Username
          <input value={credForm.username} onChange={(e) => setCredForm((p) => ({ ...p, username: e.target.value }))} className="glass-field w-full mt-1 font-mono" autoComplete="off" />
        </label>
        <label className="block text-xs text-gray-400">
          New password
          <input type="password" value={credForm.password} onChange={(e) => setCredForm((p) => ({ ...p, password: e.target.value }))} className="glass-field w-full mt-1 font-mono" autoComplete="new-password" />
        </label>
      </Modal>

      <Modal
        open={!!exportTarget}
        onClose={() => setExportTarget(null)}
        title={`Export ${exportTarget?.name ?? ''}`}
        footer={(
          <>
            <button type="button" className={btnGhost} onClick={() => setExportTarget(null)}>Close</button>
            <button type="button" className={btnPrimary} onClick={() => void runExport()} disabled={exporting}>
              {exporting ? 'Generating…' : 'Generate'}
            </button>
          </>
        )}
      >
        <div className="space-y-3">
          <label className="block text-xs text-gray-400">
            Format
            <select value={exportFormat} onChange={(e) => setExportFormat(e.target.value as 'json' | 'env' | 'uri')} className="glass-field w-full mt-1">
              <option value="json">JSON</option>
              <option value="env">.env</option>
              <option value="uri">Connection URI</option>
            </select>
          </label>
          <label className="flex items-center gap-2 text-xs text-gray-300">
            <input
              type="checkbox"
              checked={exportPassword}
              disabled={!perms?.view_password}
              onChange={(e) => setExportPassword(e.target.checked)}
            />
            Include password (requires password-view permission)
          </label>
          {exportResult && (
            <div className="space-y-2">
              <pre className="text-xs bg-black/40 border border-white/10 rounded-lg p-3 overflow-x-auto whitespace-pre-wrap break-all">{exportResult.content}</pre>
              <div className="flex gap-2 flex-wrap">
                <button type="button" className={btnGhost} onClick={() => copyText(exportResult.content)}>Copy</button>
                <button
                  type="button"
                  className={btnGhost}
                  onClick={() => downloadText(exportResult.filename, exportResult.content, exportResult.contentType)}
                >
                  Download
                </button>
              </div>
            </div>
          )}
        </div>
      </Modal>

      <Modal
        open={!!backupTarget}
        onClose={closeBackups}
        title={`Backups — ${backupTarget?.name ?? ''}`}
        footer={(
          <>
            <button type="button" className={btnGhost} onClick={closeBackups}>Close</button>
            <button
              type="button"
              className={btnPrimary}
              onClick={() => void handleCreateBackup()}
              disabled={!backupsSupported || !backups?.tools_available || backupBusy !== null}
              title={!backupsSupported
                ? 'This engine does not support panel-managed backups'
                : !backups?.tools_available
                  ? 'The database client tools are not installed on the panel host'
                  : undefined}
            >
              {backupBusy === 'create' ? 'Starting…' : 'Create backup'}
            </button>
          </>
        )}
      >
        <div className="space-y-3">
          {!backupsSupported && (
            <p className="text-xs text-amber-300">
              Panel-managed backups are available for MySQL/MariaDB and PostgreSQL allocations only.
            </p>
          )}
          {backupsSupported && backups && !backups.tools_available && (
            <p className="text-xs text-amber-300">
              Install mysqldump/mariadb-dump or pg_dump on the panel host to enable backups.
            </p>
          )}
          {backupsLoading && !backups ? (
            <p className="text-xs text-gray-500">Loading backups…</p>
          ) : (backups?.backups.length ?? 0) === 0 ? (
            <p className="text-xs text-gray-500">No backups yet.</p>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-xs">
                <thead>
                  <tr className="text-left border-b border-white/10 text-gray-400">
                    <th className="px-2 py-2 font-medium">Created</th>
                    <th className="px-2 py-2 font-medium">Status</th>
                    <th className="px-2 py-2 font-medium">Size</th>
                    <th className="px-2 py-2 font-medium">File</th>
                    <th className="px-2 py-2 font-medium text-right">Actions</th>
                  </tr>
                </thead>
                <tbody>
                  {backups?.backups.map((b) => {
                    const restoreRunning = b.restore_status === 'RUNNING';
                    const running = b.status === 'RUNNING' || b.status === 'PENDING';
                    return (
                      <tr key={b.id} className="border-t border-white/5 align-top">
                        <td className="px-2 py-2 text-gray-300">{formatTime(b.created_at)}</td>
                        <td className="px-2 py-2">
                          <span className="ks-badge uppercase">{b.status}</span>
                          {restoreRunning && <p className="text-[11px] text-amber-300 mt-1">Restore running</p>}
                          {b.restore_status === 'FAILED' && <p className="text-[11px] text-red-300 mt-1">{b.restore_error || 'Restore failed'}</p>}
                          {b.error && <p className="text-[11px] text-red-300 mt-1">{b.error}</p>}
                        </td>
                        <td className="px-2 py-2 text-gray-300">{formatBytes(b.size_bytes)}</td>
                        <td className="px-2 py-2 font-mono text-gray-400 break-all">{b.filename || '—'}</td>
                        <td className="px-2 py-2 text-right">
                          <div className="flex items-center justify-end gap-1 flex-wrap">
                            {running && (
                              <button type="button" className={btnGhost} onClick={() => void handleCancelBackup(b)} disabled={backupBusy === b.id}>Cancel</button>
                            )}
                            {b.status === 'COMPLETED' && (
                              <>
                                <button type="button" className={btnGhost} onClick={() => void handleDownloadBackup(b)} disabled={backupBusy === b.id}>Download</button>
                                <button type="button" className={btnGhost} onClick={() => void handleRestoreBackup(b)} disabled={backupBusy === b.id || running || restoreRunning}>Restore</button>
                              </>
                            )}
                            {!running && !restoreRunning && (
                              <button type="button" className={btnDanger} onClick={() => void handleDeleteBackup(b)} disabled={backupBusy === b.id}>Delete</button>
                            )}
                          </div>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
          <p className="text-[11px] text-gray-500">
            Backups are written to the panel data directory. Restoring overwrites the database with the selected dump.
          </p>
        </div>
      </Modal>
    </div>
  );
};

export default InstanceDatabases;
