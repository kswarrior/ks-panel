import React, { useCallback, useEffect, useState } from 'react';
import {
  addInstanceUser,
  getInstanceUsers,
  removeInstanceUser,
  updateInstanceUser,
  type InstanceSubuser,
  type InstanceUsersSnapshot,
} from '@/features/instances/api/instanceUsers';
import { useAuthStore } from '@/shared/stores/authStore';
import {
  ALL_ACTIONS,
  PermissionKey,
  PERMISSION_AREAS,
  hasPermissionAny,
  type PermissionArea,
} from '@/shared/types/permissions';
import { useConfirm } from '@/shared/stores/confirmStore';
import Modal from '@/shared/components/ui/Modal';

function toast(msg: string, type: 'success' | 'error' | 'info' = 'info') {
  window.dispatchEvent(new CustomEvent('ks-toast', { detail: { message: msg, type } }));
}

const btnPrimary = 'px-3 py-1.5 rounded-md text-sm bg-white text-black hover:bg-gray-200 disabled:opacity-50 transition-colors';
const btnGhost = 'px-3 py-1.5 rounded-md text-sm border border-white/10 bg-white/5 text-white hover:bg-white/10 disabled:opacity-50 transition-colors';
const btnDanger = 'px-3 py-1.5 rounded-md text-sm bg-red-800 text-white hover:bg-red-700 disabled:opacity-50 transition-colors';

interface PermissionOption {
  key: string;
  hint?: string;
}

function permissionOptions(area: PermissionArea): PermissionOption[] {
  const out: PermissionOption[] = [];
  const seen = new Set<string>();
  const add = (key: string | undefined, hint?: string) => {
    if (!key || seen.has(key)) return;
    seen.add(key);
    out.push({ key, hint });
  };
  add(area.umbrella, 'full access');
  for (const action of ALL_ACTIONS) add(area.keys[action]);
  for (const key of area.extraKeys ?? []) add(key);
  for (const children of Object.values(area.subKeys ?? {})) for (const key of children) add(key);
  add(area.ownKey, 'own scope');
  add(area.allKey, 'all scope');
  return out;
}

const PERMISSION_GROUPS = PERMISSION_AREAS.map((area) => ({
  label: area.label,
  options: permissionOptions(area),
})).filter((group) => group.options.length > 0);

const KNOWN_PERMISSION_KEYS = new Set(
  PERMISSION_GROUPS.flatMap((group) => group.options.map((option) => option.key)),
);

const DEFAULT_INSTANCE_USER_PERMISSIONS = [
  PermissionKey.INSTANCES_VIEW,
  PermissionKey.INSTANCES_START,
  PermissionKey.INSTANCES_STOP,
  PermissionKey.INSTANCES_RESTART,
];

const InstanceUsers: React.FC<{ instanceId: number }> = ({ instanceId }) => {
  const permissions = useAuthStore((s) => s.permissions);
  const canEditGlobal = hasPermissionAny(permissions, PermissionKey.INSTANCES_EDIT, PermissionKey.MANAGE_INSTANCES);
  const confirm = useConfirm();

  const [snapshot, setSnapshot] = useState<InstanceUsersSnapshot | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<InstanceSubuser | null>(null);
  const [identifier, setIdentifier] = useState('');
  const [selected, setSelected] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');

  const load = useCallback(async () => {
    if (!instanceId) return;
    setLoading(true);
    setError('');
    try {
      setSnapshot(await getInstanceUsers(instanceId));
    } catch (e: any) {
      setError(e?.response?.data?.error || e?.message || 'Failed to load instance users');
    } finally {
      setLoading(false);
    }
  }, [instanceId]);

  useEffect(() => {
    load();
  }, [load]);

  const canManage = (snapshot?.can_manage ?? false) && canEditGlobal;
  const groups = useMemo(() => {
    const map = new Map<string, InstancePermissionDef[]>();
    for (const def of snapshot?.permissions ?? []) {
      const list = map.get(def.group) ?? [];
      list.push(def);
      map.set(def.group, list);
    }
    return Array.from(map.entries());
  }, [snapshot]);

  const openAdd = () => {
    setEditing(null);
    setIdentifier('');
    setSelected(defaultPermissions(snapshot?.permissions ?? []));
    setFormError('');
    setModalOpen(true);
  };

  const openEdit = (user: InstanceSubuser) => {
    setEditing(user);
    setIdentifier(user.username);
    setSelected([...user.permissions]);
    setFormError('');
    setModalOpen(true);
  };

  const togglePermission = (key: string) => {
    setSelected((prev) => (prev.includes(key) ? prev.filter((k) => k !== key) : [...prev, key]));
  };

  const save = async () => {
    if (!editing && identifier.trim() === '') {
      setFormError('Enter the username or email of an existing panel account.');
      return;
    }
    setSaving(true);
    setFormError('');
    try {
      if (editing) {
        await updateInstanceUser(instanceId, editing.user_id, selected);
        toast('User permissions updated', 'success');
      } else {
        await addInstanceUser(instanceId, identifier.trim(), selected);
        toast('User added to instance', 'success');
      }
      setModalOpen(false);
      await load();
    } catch (e: any) {
      const msg = e?.response?.data?.error || e?.response?.data || e?.message || 'Failed to save user';
      const text = typeof msg === 'string' ? msg : JSON.stringify(msg);
      setFormError(text);
      toast(text, 'error');
    } finally {
      setSaving(false);
    }
  };

  const handleRemove = async (user: InstanceSubuser) => {
    const ok = await confirm({
      title: 'Remove instance user?',
      message: `${user.username} loses the permissions recorded for this instance.`,
      confirmLabel: 'Remove',
      tone: 'danger',
    });
    if (!ok) return;
    try {
      await removeInstanceUser(instanceId, user.user_id);
      toast('User removed', 'success');
      await load();
    } catch (e: any) {
      const msg = e?.response?.data?.error || e?.message || 'Failed to remove user';
      setError(typeof msg === 'string' ? msg : JSON.stringify(msg));
      toast(typeof msg === 'string' ? msg : 'Failed to remove user', 'error');
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex items-start justify-between gap-4 flex-wrap">
        <div className="min-w-0">
          <h2 className="text-xl font-semibold" style={{ color: 'var(--ks-heading)' }}>Users</h2>
          <p className="text-xs text-gray-500 mt-1">Panel accounts linked to this instance and the permissions recorded for them.</p>
        </div>
        <div className="flex items-center gap-2 flex-wrap">
          <button type="button" onClick={() => void load()} disabled={loading || saving} className={btnGhost} aria-label={loading ? 'Refreshing…' : 'Refresh'}>
            {loading ? 'Refreshing…' : 'Refresh'}
          </button>
          {canManage && (
            <button type="button" onClick={openAdd} disabled={saving || loading} className={btnPrimary}>
              <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4 mr-1 inline" aria-hidden="true"><path d="M12 5v14M5 12h14" /></svg>
              Add user
            </button>
          )}
        </div>
      </div>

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
                  <th className="px-3 py-2 font-medium">User</th>
                  <th className="px-3 py-2 font-medium">Email</th>
                  <th className="px-3 py-2 font-medium">Permissions</th>
                  <th className="px-3 py-2 font-medium">Added</th>
                  <th className="px-3 py-2 font-medium text-right">Actions</th>
                </tr>
              </thead>
              <tbody>
                {snapshot?.owner && (
                  <tr className="border-t border-white/5">
                    <td className="px-3 py-2 text-gray-200">
                      <div className="flex items-center gap-2">
                        <span className="font-medium">{snapshot.owner.username}</span>
                        <span className="ks-badge" style={{ color: 'var(--ks-good)' }}>Owner</span>
                      </div>
                    </td>
                    <td className="px-3 py-2 text-gray-400 break-all">{snapshot.owner.email}</td>
                    <td className="px-3 py-2 text-gray-400">Full access</td>
                    <td className="px-3 py-2 text-gray-500">—</td>
                    <td className="px-3 py-2 text-right text-gray-500">—</td>
                  </tr>
                )}
                {snapshot?.users.length === 0 ? (
                  <tr>
                    <td colSpan={5} className="px-3 py-8 text-center text-gray-500">
                      No additional users linked to this instance.
                    </td>
                  </tr>
                ) : (
                  snapshot?.users.map((u) => (
                    <tr key={u.id} className="border-t border-white/5">
                      <td className="px-3 py-2 text-gray-200 font-medium">{u.username}</td>
                      <td className="px-3 py-2 text-gray-400 break-all">{u.email}</td>
                      <td className="px-3 py-2">
                        <div className="flex flex-wrap gap-1">
                          {u.permissions.length === 0 ? (
                            <span className="text-gray-500">None</span>
                          ) : (
                            u.permissions.map((p) => <span key={p} className="ks-badge font-mono text-[10px]">{p}</span>)
                          )}
                        </div>
                      </td>
                      <td className="px-3 py-2 text-gray-500">{u.created_at || '—'}</td>
                      <td className="px-3 py-2 text-right">
                        {canManage ? (
                          <div className="flex items-center justify-end gap-2">
                            <button type="button" onClick={() => openEdit(u)} disabled={saving} className={btnGhost}>Edit</button>
                            <button type="button" onClick={() => void handleRemove(u)} disabled={saving} className={btnDanger}>Remove</button>
                          </div>
                        ) : (
                          <span className="text-gray-500">—</span>
                        )}
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        )}
        <p className="text-[11px] text-gray-500">
          The owner always has full access. Linked users keep the permission set recorded here for instance-scoped actions.
        </p>
      </div>

      <Modal
        open={modalOpen}
        onClose={() => { if (!saving) { setModalOpen(false); setFormError(''); } }}
        title={editing ? `Edit ${editing.username}` : 'Add instance user'}
        footer={(
          <>
            <button type="button" className={btnGhost} onClick={() => { setModalOpen(false); setFormError(''); }} disabled={saving}>Cancel</button>
            <button type="button" className={btnPrimary} onClick={() => void save()} disabled={saving}>
              {saving ? 'Saving…' : editing ? 'Save' : 'Add user'}
            </button>
          </>
        )}
      >
        {formError && <p className="text-xs" role="alert" style={{ color: 'var(--ks-bad)' }}>{formError}</p>}
        {!editing && (
          <label className="block text-xs text-gray-400" htmlFor="instance-user-identifier">
            Username or email
            <input
              id="instance-user-identifier"
              value={identifier}
              onChange={(e) => setIdentifier(e.target.value)}
              placeholder="alice or alice@example.com"
              autoComplete="off"
              className="glass-field w-full mt-1"
            />
          </label>
        )}
        <div className="space-y-3">
          {groups.map(([group, defs]) => (
            <div key={group}>
              <p className="text-xs font-semibold uppercase tracking-wide text-gray-400 mb-1">{group}</p>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-1">
                {defs.map((def) => (
                  <label key={def.key} className="flex items-center gap-2 text-xs text-gray-300">
                    <input
                      type="checkbox"
                      checked={selected.includes(def.key)}
                      onChange={() => togglePermission(def.key)}
                      className="accent-white"
                    />
                    <span>{def.label}</span>
                    <code className="text-[10px] text-gray-500 font-mono">{def.key}</code>
                  </label>
                ))}
              </div>
            </div>
          ))}
        </div>
      </Modal>
    </div>
  );
};

export default InstanceUsers;
