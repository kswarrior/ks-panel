import React, { useCallback, useEffect, useState } from 'react';
import {
  createDatabaseHost,
  deleteDatabaseHost,
  listDatabaseEngineCapabilities,
  listDatabaseHostAllocations,
  listDatabaseHosts,
  testDatabaseHost,
  updateDatabaseHost,
  type DatabaseEngineCapability,
  type DatabaseHost,
  type DatabaseHostAllocation,
  type DatabaseHostInput,
} from '@/features/database/api/databaseHosts';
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

const btnPrimary = 'px-3 py-1.5 rounded-md text-sm bg-white text-black hover:bg-gray-200 disabled:opacity-50 transition-colors';
const btnGhost = 'px-3 py-1.5 rounded-md text-sm border border-white/10 bg-white/5 text-white hover:bg-white/10 disabled:opacity-50 transition-colors';
const btnDanger = 'px-3 py-1.5 rounded-md text-sm bg-red-800 text-white hover:bg-red-700 disabled:opacity-50 transition-colors';

interface HostForm {
  name: string;
  engine: string;
  host: string;
  port: number;
  public_host: string;
  public_port: number;
  admin_username: string;
  admin_password: string;
  tls: boolean;
  options: string;
  enabled: boolean;
  maintenance: boolean;
  priority: number;
  max_databases: number;
  allowed_prefixes: string;
  allowed_instances: string;
}

const emptyHost = (engine = 'mysql', port = 3306): HostForm => ({
  name: '',
  engine,
  host: '',
  port,
  public_host: '',
  public_port: 0,
  admin_username: '',
  admin_password: '',
  tls: false,
  options: '',
  enabled: true,
  maintenance: false,
  priority: 0,
  max_databases: 0,
  allowed_prefixes: '',
  allowed_instances: '',
});

const DatabaseHosts: React.FC = () => {
  const confirm = useConfirm();
  const [hosts, setHosts] = useState<DatabaseHost[]>([]);
  const [engines, setEngines] = useState<DatabaseEngineCapability[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [busyId, setBusyId] = useState<number | null>(null);
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<DatabaseHost | null>(null);
  const [form, setForm] = useState<HostForm>(emptyHost());
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');
  const [allocHost, setAllocHost] = useState<DatabaseHost | null>(null);
  const [allocations, setAllocations] = useState<DatabaseHostAllocation[] | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [hostList, caps] = await Promise.all([
        listDatabaseHosts(),
        listDatabaseEngineCapabilities().catch(() => [] as DatabaseEngineCapability[]),
      ]);
      setHosts(hostList);
      setEngines(caps);
    } catch (e: unknown) {
      setError(errText(e, 'Failed to load database hosts'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { void load(); }, [load]);

  const updateForm = <K extends keyof HostForm>(key: K, value: HostForm[K]) => {
    setForm((prev) => ({ ...prev, [key]: value }));
  };

  const changeEngine = (engine: string) => {
    const cap = engines.find((c) => c.engine === engine);
    setForm((prev) => ({ ...prev, engine, port: cap?.default_port ?? prev.port }));
  };

  const openCreate = () => {
    const first = engines[0];
    setEditing(null);
    setForm(emptyHost(first?.engine ?? 'mysql', first?.default_port ?? 3306));
    setFormError('');
    setModalOpen(true);
  };

  const openEdit = (host: DatabaseHost) => {
    setEditing(host);
    setForm({
      name: host.name,
      engine: host.engine,
      host: host.host,
      port: host.port,
      public_host: host.public_host,
      public_port: host.public_port,
      admin_username: host.admin_username,
      admin_password: '',
      tls: host.tls,
      options: host.options,
      enabled: host.enabled,
      maintenance: host.maintenance,
      priority: host.priority,
      max_databases: host.max_databases,
      allowed_prefixes: host.allowed_prefixes,
      allowed_instances: host.allowed_instances,
    });
    setFormError('');
    setModalOpen(true);
  };

  const save = async () => {
    if (!form.name.trim() || !/^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$/.test(form.name.trim())) {
      setFormError('Name must be 1-64 letters, digits, dots, underscores or hyphens.');
      return;
    }
    if (!form.host.trim()) { setFormError('Host is required.'); return; }
    if (!Number.isInteger(form.port) || form.port < 1 || form.port > 65535) { setFormError('Port must be 1-65535.'); return; }
    if (!form.admin_username.trim()) { setFormError('Administrative username is required.'); return; }
    if (!editing && !form.admin_password) { setFormError('Administrative password is required.'); return; }
    if (form.admin_password && (form.admin_password.length < 8 || form.admin_password.length > 128)) {
      setFormError('Password must be 8-128 characters.');
      return;
    }
    if (form.options.trim()) {
      try {
        const parsed = JSON.parse(form.options);
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('not object');
      } catch {
        setFormError('Options must be a JSON object.');
        return;
      }
    }
    const input: DatabaseHostInput = {
      name: form.name.trim(),
      engine: form.engine,
      host: form.host.trim(),
      port: form.port,
      public_host: form.public_host.trim(),
      public_port: form.public_port,
      admin_username: form.admin_username.trim(),
      admin_password: form.admin_password,
      tls: form.tls,
      options: form.options.trim(),
      enabled: form.enabled,
      maintenance: form.maintenance,
      priority: form.priority,
      max_databases: form.max_databases,
      allowed_prefixes: form.allowed_prefixes.trim(),
      allowed_instances: form.allowed_instances.trim(),
    };
    setSaving(true);
    setFormError('');
    try {
      if (editing) {
        await updateDatabaseHost(editing.id, input);
        toast('Database host updated', 'success');
      } else {
        await createDatabaseHost(input);
        toast('Database host added', 'success');
      }
      setModalOpen(false);
      await load();
    } catch (e: unknown) {
      setFormError(errText(e, 'Failed to save database host'));
    } finally {
      setSaving(false);
    }
  };

  const handleTest = async (host: DatabaseHost) => {
    setBusyId(host.id);
    try {
      const res = await testDatabaseHost(host.id);
      toast(res.version ? `Host reachable — ${res.version}` : 'Host reachable', 'success');
      await load();
    } catch (e: unknown) {
      toast(errText(e, 'Host test failed'), 'error');
      await load();
    } finally {
      setBusyId(null);
    }
  };

  const handleDelete = async (host: DatabaseHost) => {
    const ok = await confirm({
      title: 'Delete database host?',
      message: `Remove "${host.name}" from the panel. Hosts with managed allocations cannot be deleted until those databases are removed.`,
      confirmLabel: 'Delete',
      tone: 'danger',
    });
    if (!ok) return;
    setBusyId(host.id);
    try {
      await deleteDatabaseHost(host.id);
      toast('Database host deleted', 'success');
      await load();
    } catch (e: unknown) {
      toast(errText(e, 'Failed to delete database host'), 'error');
    } finally {
      setBusyId(null);
    }
  };

  const openAllocations = async (host: DatabaseHost) => {
    setAllocHost(host);
    setAllocations(null);
    try {
      setAllocations(await listDatabaseHostAllocations(host.id));
    } catch (e: unknown) {
      toast(errText(e, 'Failed to load allocations'), 'error');
      setAllocations([]);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div>
          <h2 className="text-xl font-semibold" style={{ color: 'var(--ks-heading)' }}>Database hosts</h2>
          <p className="text-xs text-gray-500 mt-1">
            Servers the panel may provision instance databases on. Administrative credentials are encrypted at rest and never returned.
          </p>
        </div>
        <div className="flex items-center gap-2">
          <button type="button" className={btnGhost} onClick={() => void load()} disabled={loading}>Refresh</button>
          <button type="button" className={btnPrimary} onClick={openCreate} disabled={loading}>Add host</button>
        </div>
      </div>

      <div className="glass-card rounded-xl p-6 space-y-4">
        {error && <div className="ks-card" role="alert" style={{ borderColor: 'var(--ks-bad-line)', color: 'var(--ks-bad)', fontSize: 12 }}>{error}</div>}
        {loading && hosts.length === 0 ? (
          <div className="space-y-2 animate-pulse" aria-busy="true">
            <div className="h-4 w-52 rounded bg-neutral-800" />
            <div className="h-4 w-72 rounded bg-neutral-800" />
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="text-left border-b border-white/10 text-gray-400">
                  <th className="px-3 py-2 font-medium">Name</th>
                  <th className="px-3 py-2 font-medium">Engine</th>
                  <th className="px-3 py-2 font-medium">Address</th>
                  <th className="px-3 py-2 font-medium">Health</th>
                  <th className="px-3 py-2 font-medium">Allocations</th>
                  <th className="px-3 py-2 font-medium">State</th>
                  <th className="px-3 py-2 font-medium text-right">Actions</th>
                </tr>
              </thead>
              <tbody>
                {hosts.length === 0 ? (
                  <tr><td colSpan={7} className="px-3 py-8 text-center text-gray-500">No database hosts configured.</td></tr>
                ) : hosts.map((host) => (
                  <tr key={host.id} className="border-t border-white/5 align-top">
                    <td className="px-3 py-2 text-gray-200">
                      {host.name}
                      {host.last_error && <p className="text-[11px] text-red-300 mt-1 max-w-xs break-words">{host.last_error}</p>}
                    </td>
                    <td className="px-3 py-2"><span className="ks-badge uppercase">{host.engine}</span></td>
                    <td className="px-3 py-2 font-mono text-gray-300 break-all">
                      {host.host}:{host.port}
                      {host.public_host && <p className="text-[11px] text-gray-500">public: {host.public_host}:{host.public_port || host.port}</p>}
                    </td>
                    <td className="px-3 py-2 text-xs">
                      <span className="ks-badge uppercase">{host.health}</span>
                      {host.version && <p className="text-[11px] text-gray-500 mt-1 font-mono">{host.version}</p>}
                    </td>
                    <td className="px-3 py-2 text-gray-300">
                      {host.allocations}{host.max_databases > 0 ? ` / ${host.max_databases}` : ''}
                    </td>
                    <td className="px-3 py-2 text-xs text-gray-400">
                      {host.enabled ? 'Enabled' : 'Disabled'}
                      {host.maintenance && <span className="text-amber-300"> · maintenance</span>}
                      {host.tls && <span> · TLS</span>}
                    </td>
                    <td className="px-3 py-2 text-right">
                      <div className="flex items-center justify-end gap-2 flex-wrap">
                        <button type="button" className={btnGhost} onClick={() => void handleTest(host)} disabled={busyId === host.id}>
                          {busyId === host.id ? 'Testing…' : 'Test'}
                        </button>
                        <button type="button" className={btnGhost} onClick={() => void openAllocations(host)}>Allocations</button>
                        <button type="button" className={btnGhost} onClick={() => openEdit(host)}>Edit</button>
                        <button type="button" className={btnDanger} onClick={() => void handleDelete(host)} disabled={busyId === host.id}>Delete</button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      <Modal
        open={modalOpen}
        onClose={() => { if (!saving) setModalOpen(false); }}
        title={editing ? `Edit ${editing.name}` : 'Add database host'}
        footer={(
          <>
            <button type="button" className={btnGhost} onClick={() => setModalOpen(false)} disabled={saving}>Cancel</button>
            <button type="button" className={btnPrimary} onClick={() => void save()} disabled={saving}>
              {saving ? 'Saving…' : 'Save'}
            </button>
          </>
        )}
      >
        {formError && <p className="text-xs" role="alert" style={{ color: 'var(--ks-bad)' }}>{formError}</p>}
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <label className="block text-xs text-gray-400">
            Name
            <input value={form.name} onChange={(e) => updateForm('name', e.target.value)} className="glass-field w-full mt-1 font-mono" autoComplete="off" />
          </label>
          <label className="block text-xs text-gray-400">
            Engine
            <select
              value={form.engine}
              onChange={(e) => changeEngine(e.target.value)}
              className="glass-field w-full mt-1"
              disabled={!!editing && editing.allocations > 0}
            >
              {engines.length === 0
                ? <option value={form.engine}>{form.engine}</option>
                : engines.map((cap) => <option key={cap.engine} value={cap.engine}>{cap.engine}</option>)}
            </select>
          </label>
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
          <label className="block text-xs text-gray-400 sm:col-span-2">
            Host address
            <input value={form.host} onChange={(e) => updateForm('host', e.target.value)} className="glass-field w-full mt-1 font-mono" autoComplete="off" />
          </label>
          <label className="block text-xs text-gray-400">
            Port
            <input type="number" min={1} max={65535} value={form.port} onChange={(e) => updateForm('port', Number(e.target.value))} className="glass-field w-full mt-1 font-mono" />
          </label>
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
          <label className="block text-xs text-gray-400 sm:col-span-2">
            Public host (optional)
            <input value={form.public_host} onChange={(e) => updateForm('public_host', e.target.value)} placeholder="hostname players/apps use" className="glass-field w-full mt-1 font-mono" autoComplete="off" />
          </label>
          <label className="block text-xs text-gray-400">
            Public port
            <input type="number" min={0} max={65535} value={form.public_port} onChange={(e) => updateForm('public_port', Number(e.target.value))} className="glass-field w-full mt-1 font-mono" />
          </label>
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <label className="block text-xs text-gray-400">
            Admin username
            <input value={form.admin_username} onChange={(e) => updateForm('admin_username', e.target.value)} className="glass-field w-full mt-1 font-mono" autoComplete="off" />
          </label>
          <label className="block text-xs text-gray-400">
            Admin password {editing ? '(leave blank to keep)' : ''}
            <input type="password" value={form.admin_password} onChange={(e) => updateForm('admin_password', e.target.value)} className="glass-field w-full mt-1 font-mono" autoComplete="new-password" />
          </label>
        </div>
        <label className="block text-xs text-gray-400">
          Options (JSON, optional)
          <input value={form.options} onChange={(e) => updateForm('options', e.target.value)} placeholder='{"sslmode":"require"}' className="glass-field w-full mt-1 font-mono" autoComplete="off" />
        </label>
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
          <label className="block text-xs text-gray-400">
            Max databases (0 = unlimited)
            <input type="number" min={0} value={form.max_databases} onChange={(e) => updateForm('max_databases', Number(e.target.value))} className="glass-field w-full mt-1 font-mono" />
          </label>
          <label className="block text-xs text-gray-400">
            Priority
            <input type="number" min={0} max={10000} value={form.priority} onChange={(e) => updateForm('priority', Number(e.target.value))} className="glass-field w-full mt-1 font-mono" />
          </label>
          <label className="block text-xs text-gray-400">
            Allowed prefixes
            <input value={form.allowed_prefixes} onChange={(e) => updateForm('allowed_prefixes', e.target.value)} placeholder="mc_,game_" className="glass-field w-full mt-1 font-mono" autoComplete="off" />
          </label>
        </div>
        <label className="block text-xs text-gray-400">
          Allowed instance IDs (comma separated, * = any)
          <input value={form.allowed_instances} onChange={(e) => updateForm('allowed_instances', e.target.value)} placeholder="*" className="glass-field w-full mt-1 font-mono" autoComplete="off" />
        </label>
        <div className="flex flex-wrap items-center gap-4 text-xs text-gray-300">
          <label className="flex items-center gap-2"><input type="checkbox" checked={form.enabled} onChange={(e) => updateForm('enabled', e.target.checked)} /> Enabled</label>
          <label className="flex items-center gap-2"><input type="checkbox" checked={form.maintenance} onChange={(e) => updateForm('maintenance', e.target.checked)} /> Maintenance</label>
          <label className="flex items-center gap-2"><input type="checkbox" checked={form.tls} onChange={(e) => updateForm('tls', e.target.checked)} /> TLS</label>
        </div>
        <p className="text-[11px] text-gray-500">
          Supported options include sslmode (PostgreSQL), ssl (MySQL/MariaDB), authSource (MongoDB) and tls (Redis).
        </p>
      </Modal>

      <Modal
        open={!!allocHost}
        onClose={() => setAllocHost(null)}
        title={`Allocations — ${allocHost?.name ?? ''}`}
        footer={<button type="button" className={btnGhost} onClick={() => setAllocHost(null)}>Close</button>}
      >
        {allocations === null ? (
          <p className="text-xs text-gray-500">Loading…</p>
        ) : allocations.length === 0 ? (
          <p className="text-xs text-gray-500">No managed allocations on this host.</p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-xs">
              <thead>
                <tr className="text-left border-b border-white/10 text-gray-400">
                  <th className="px-2 py-2 font-medium">Instance</th>
                  <th className="px-2 py-2 font-medium">Database</th>
                  <th className="px-2 py-2 font-medium">Remote name</th>
                  <th className="px-2 py-2 font-medium">State</th>
                </tr>
              </thead>
              <tbody>
                {allocations.map((a) => (
                  <tr key={a.database_id} className="border-t border-white/5">
                    <td className="px-2 py-2 text-gray-300">{a.instance_name || `#${a.instance_id}`}</td>
                    <td className="px-2 py-2 font-mono text-gray-200">{a.name}</td>
                    <td className="px-2 py-2 font-mono text-gray-400 break-all">{a.remote_name}</td>
                    <td className="px-2 py-2">
                      <span className="ks-badge uppercase">{a.state}</span>
                      {a.last_error && <p className="text-[11px] text-red-300 mt-1">{a.last_error}</p>}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Modal>
    </div>
  );
};

export default DatabaseHosts;
