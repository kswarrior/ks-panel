// Instance-scoped "page.action" permission catalog. Mirrors the backend
// allow-list in panel/backend/internal/api/handlers/instance_permissions.go;
// keep both lists in sync.

export interface InstancePermissionDef {
  key: string;
  label: string;
  group: string;
}

export const INSTANCE_PERMISSION_CATALOG: InstancePermissionDef[] = [
  { key: 'control.console', label: 'Console access', group: 'Control' },
  { key: 'control.start', label: 'Start server', group: 'Control' },
  { key: 'control.stop', label: 'Stop server', group: 'Control' },
  { key: 'control.restart', label: 'Restart server', group: 'Control' },
  { key: 'control.kill', label: 'Kill server', group: 'Control' },
  { key: 'control.reinstall', label: 'Reinstall server', group: 'Control' },
  { key: 'control.suspend', label: 'Suspend server', group: 'Control' },

  { key: 'user.create', label: 'Create users', group: 'Users' },
  { key: 'user.read', label: 'View users', group: 'Users' },
  { key: 'user.update', label: 'Update users', group: 'Users' },
  { key: 'user.delete', label: 'Delete users', group: 'Users' },

  { key: 'file.create', label: 'Create files', group: 'Files' },
  { key: 'file.read', label: 'Read files', group: 'Files' },
  { key: 'file.update', label: 'Update files', group: 'Files' },
  { key: 'file.delete', label: 'Delete files', group: 'Files' },
  { key: 'file.archive', label: 'Archive files', group: 'Files' },
  { key: 'file.sftp', label: 'SFTP access', group: 'SFTP' },

  { key: 'allocation.read', label: 'View ports', group: 'Ports' },
  { key: 'allocation.update', label: 'Update ports', group: 'Ports' },

  { key: 'startup.read', label: 'View env secrets', group: 'Env' },
  { key: 'startup.update', label: 'Update env secrets', group: 'Env' },

  { key: 'database.create', label: 'Create databases', group: 'Databases' },
  { key: 'database.read', label: 'View databases', group: 'Databases' },
  { key: 'database.update', label: 'Update databases', group: 'Databases' },
  { key: 'database.delete', label: 'Delete databases', group: 'Databases' },

  { key: 'schedule.create', label: 'Create automation', group: 'Automation' },
  { key: 'schedule.read', label: 'View automation', group: 'Automation' },
  { key: 'schedule.update', label: 'Update automation', group: 'Automation' },
  { key: 'schedule.delete', label: 'Delete automation', group: 'Automation' },

  { key: 'settings.rename', label: 'Rename server', group: 'Manage' },
  { key: 'settings.update', label: 'Update config', group: 'Manage' },

  { key: 'activity.read', label: 'View activity', group: 'Activity' },
];

export const INSTANCE_PERMISSION_KEYS = new Set(
  INSTANCE_PERMISSION_CATALOG.map((def) => def.key),
);

export const DEFAULT_INSTANCE_USER_PERMISSIONS = [
  'control.console',
  'control.start',
  'control.stop',
  'control.restart',
];

export interface InstanceAccess {
  unrestricted: boolean;
  permissions: string[];
}

export const EMPTY_INSTANCE_ACCESS: InstanceAccess = { unrestricted: false, permissions: [] };

export function instanceAllows(access: InstanceAccess | null | undefined, key: string): boolean {
  if (!access) return false;
  return access.unrestricted || access.permissions.includes(key);
}

/** Required instance permission for a built-in page slug, or null when the
 *  page is cosmetic/custom and only needs membership. */
export function instancePermissionForPageSlug(slug: string): string | null {
  switch (slug) {
    case 'terminal':
      return 'control.console';
    case 'files':
      return 'file.read';
    case 'ports':
      return 'allocation.read';
    case 'users':
      return 'user.read';
    case 'databases':
      return 'database.read';
    case 'automation':
    case 'automation/edit':
      return 'schedule.read';
    case 'sftp':
      return 'file.sftp';
    case 'activity':
      return 'activity.read';
    default:
      return null;
  }
}
