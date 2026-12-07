import React, { useCallback, useEffect, useState } from 'react';
import {
  createInstanceDatabase,
  deleteInstanceDatabase,
  getInstanceDatabases,
  revealInstanceDatabasePassword,
  rotateInstanceDatabasePassword,
  type InstanceDatabase,
  type InstanceDatabasesSnapshot,
} from '@/features/instances/api/instanceDatabases';
import { useAuthStore } from '@/shared/stores/authStore';
import { PermissionKey, hasPermissionAny } from '@/shared/types/permissions';
import { useConfirm } from '@/shared/stores/confirmStore';
import Modal from '@/shared/components/ui/Modal';

function toast(msg: string, type: 'success' | 'error' | 'info' = 'info') {
  window.dispatchEvent(new CustomEvent('ks-toast', { detail: { message: msg, type } }));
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

interface FormState {
  name: string;
  engine: string;
  host: string;
  port: number;
  username: string;
  password: string;
}

const emptyForm = (): FormState => ({
  name: '',
  engine: 'mysql',
  host: '127.0.0.1',
  port: ENGINE_DEFAULT_PORT.mysql,
  username: '',
  password: '',
});

const InstanceDatabases: React.FC<{ instanceId: number }> = ({ instanceId }) => {
  const permissions = useAuthStore((s) => s.permissions);
  const canEditGlobal = hasPermissionAny(permissions, PermissionKey.INSTANCES_EDIT, PermissionKey.MANAGE_INSTANCES);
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
  const [oneTime, setOneTime] = useState<{ name: string; password: string } | null>(null);

  const load = useCallback(async () => {
    if (!instanceId) return;
    setLoading(true);
    setError('');
    try {
      setSnapshot(await getInstanceDatabases(instanceId));
    } catch (e: any) {
      setError(e?.response?.data?.error || e?.message || 'Failed to load databases');
    } finally {
      setLoading(false);
    }
  }, [instanceId]);

  useEffect(() => {
    load();
  }, [load]);

  const canManage = (snapshot?.can_manage ?? false) && canEditGlobal;
  const engines = snapshot?.engines && snapshot.engines.length > 0 ? snapshot.engines : FALLBACK_ENGINES;

  const openCreate = () => {
    setForm(emptyForm());
    setFormError('');
    setModalOpen(true);
  };

  const updateForm = <K extends keyof FormState>(key: K, value: FormState[K]) => {
    setForm((prev) => ({ ...prev, [key]: value }));
  };

  const changeEngine = (engine: string) => {
    setForm((prev) => ({ ...prev, engine, port: ENGINE_DEFAULT_PORT[engine] ?? prev.port }));
  };

  const validate = (): string => {
    if (!NAME_RE.test(form.name.trim().toLowerCase())) {
      return 'Name must start with a letter and contain only lowercase letters, digits and underscores (max 32).';
    }
    if (!HOST_RE.test(form.host.trim())) {
      return 'Enter a valid database host.';
    }
    if (!Number.isInteger(form.port) || form.port < 1 || form.port > 65535) {
      return 'Port must be 1-65535.';
    }
    if (form.username.trim() !== '' && !USERNAME_RE.test(form.username.trim())) {
      return 'Username may contain only letters, digits and underscores (max 64).';
    }
    if (form.password !== '' && (form.password.length < 8 || form.password.length > 128)) {
      return 'Password must be 8-128 characters (leave blank to generate one).';
    }
    return '';
  };

  const save = async () => {
    const problem = validate();
    if (problem) {
      setFormError(problem);
      return;
    }
    setSaving(true);
    setFormError('');
    try {
      const result = await createInstanceDatabase(instanceId, {
        name: form.name.trim().toLowerCase(),
        engine: form.engine,
        host: form.host.trim(),
        port: form.port,
        username: form.username.trim(),
        password: form.password,
      });
      setOneTime({ name: result.database.name, password: result.password });
      setModalOpen(false);
      toast('Database allocation created', 'success');
      await load();
    } catch (e: any) {
      const msg = e?.response?.data?.error || e?.response?.data || e?.message || 'Failed to create database';
      const text = typeof msg === 'string' ? msg : JSON.stringify(msg);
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
    } catch (e: any) {
      toast(e?.response?.data?.error || e?.message || 'Failed to reveal password', 'error');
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
      message: `The password recorded for "${db.name}" is replaced. Update the application using it.`,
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
    } catch (e: any) {
      toast(e?.response?.data?.error || e?.message || 'Failed to rotate password', 'error');
    } finally {
      setBusyId(null);
    }
  };

  const handleDelete = async (db: InstanceDatabase) => {
    const ok = await confirm({
      title: 'Delete database allocation?',
      message: `Remove the connection record and stored password for "${db.name}". This does not drop the database on your server.`,
      confirmLabel: 'Delete',
      tone: 'danger',
    });
    if (!ok) return;
    setBusyId(db.id);
    try {
      await deleteInstanceDatabase(instanceId, db.id);
      toast('Database allocation deleted', 'success');
      setRevealed((prev) => {
        const next = { ...prev };
        delete next[db.id];
        return next;
      });
      await load();
    } catch (e: any) {
      toast(e?.response?.data?.error || e?.message || 'Failed to delete database', 'error');
    } finally {
      setBusyId(null);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div className="min-w-0">
          <h2 className="text-xl font-semibold" style={{ color: 'var(--ks-heading)' }}>Databases</h2>
          <p className="text-xs text-gray-500 mt-1">Database allocations and connection credentials recorded for this instance.</p>
        </div>
        <div className="flex items-center gap-2 flex-wrap">
          <button type="button" onClick={() => void load()} disabled={loading || saving} className={btnGhost} aria-label={loading ? 'Refreshing…' : 'Refresh'}>
            {loading ? 'Refreshing…' : 'Refresh'}
          </button>
          {canManage && (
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
              <p className="text-[11px] text-gray-500 mt-1">Copy it now — the list only shows it again through the audited reveal action.</p>
            </div>
            <div className="flex items-center gap-2">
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
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="text-left border-b border-white/10 text-gray-400">
                  <th className="px-3 py-2 font-medium">Name</th>
                  <th className="px-3 py-2 font-medium">Engine</th>
                  <th className="px-3 py-2 font-medium">Host</th>
                  <th className="px-3 py-2 font-medium">Username</th>
                  <th className="px-3 py-2 font-medium">Password</th>
                  <th className="px-3 py-2 font-medium text-right">Actions</th>
                </tr>
              </thead>
              <tbody>
                {snapshot?.databases.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="px-3 py-8 text-center text-gray-500">
                      No databases allocated.
                    </td>
                  </tr>
                ) : (
                  snapshot?.databases.map((db) => (
                    <tr key={db.id} className="border-t border-white/5">
                      <td className="px-3 py-2 font-mono text-gray-200">{db.name}</td>
                      <td className="px-3 py-2"><span className="ks-badge uppercase">{db.engine}</span></td>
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
                          {revealed[db.id] ? (
                            <>
                              <button type="button" className={btnGhost} onClick={() => copyText(revealed[db.id])}>Copy</button>
                              <button type="button" className={btnGhost} onClick={() => hidePassword(db.id)}>Hide</button>
                            </>
                          ) : (
                            <button type="button" className={btnGhost} onClick={() => void handleReveal(db)} disabled={busyId === db.id}>
                              {busyId === db.id ? 'Revealing…' : 'Reveal'}
                            </button>
                          )}
                          {canManage && (
                            <>
                              <button type="button" className={btnGhost} onClick={() => void handleRotate(db)} disabled={busyId === db.id}>Rotate</button>
                              <button type="button" className={btnDanger} onClick={() => void handleDelete(db)} disabled={busyId === db.id}>Delete</button>
                            </>
                          )}
                        </div>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        )}
        <p className="text-[11px] text-gray-500">
          The panel stores these connection credentials; create the matching database and user on your database host. Deleting an allocation removes the record, not the database.
        </p>
      </div>

      <Modal
        open={modalOpen}
        onClose={() => { if (!saving) { setModalOpen(false); setFormError(''); } }}
        title="New database allocation"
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
        <p className="text-[11px] text-gray-500">Create the database and user on your database host with these values. The panel seals the password in its vault.</p>
      </Modal>
    </div>
  );
};

export default InstanceDatabases;
