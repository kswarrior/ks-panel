// Instance-scoped "page.action" permission catalog. Mirrors the backend
// allow-list in panel/backend/internal/api/handlers/instance_permissions.go;
// keep both lists in sync. Key prefixes are the panel page names.

export interface InstancePermissionDef {
  key: string;
  label: string;
  group: string;
}

export const INSTANCE_PERMISSION_CATALOG: InstancePermissionDef[] = [
  { key: 'terminal.access', label: 'Console access', group: 'Terminal' },

  { key: 'details.start', label: 'Start server', group: 'Details' },
  { key: 'details.stop', label: 'Stop server', group: 'Details' },
  { key: 'details.restart', label: 'Restart server', group: 'Details' },
  { key: 'details.kill', label: 'Kill server', group: 'Details' },
  { key: 'details.reinstall', label: 'Reinstall server', group: 'Details' },
  { key: 'details.suspend', label: 'Suspend server', group: 'Details' },

  { key: 'users.create', label: 'Create users', group: 'Users' },
  { key: 'users.read', label: 'View users', group: 'Users' },
  { key: 'users.update', label: 'Update users', group: 'Users' },
  { key: 'users.delete', label: 'Delete users', group: 'Users' },

  { key: 'files.create', label: 'Create files', group: 'Files' },
  { key: 'files.read', label: 'Read files', group: 'Files' },
  { key: 'files.update', label: 'Update files', group: 'Files' },
  { key: 'files.delete', label: 'Delete files', group: 'Files' },
  { key: 'files.archive', label: 'Archive files', group: 'Files' },
  { key: 'sftp.access', label: 'SFTP access', group: 'SFTP' },

  { key: 'ports.read', label: 'View ports', group: 'Ports' },
  { key: 'ports.update', label: 'Update ports', group: 'Ports' },

  { key: 'env.read', label: 'View env secrets', group: 'Env' },
  { key: 'env.update', label: 'Update env secrets', group: 'Env' },

  { key: 'databases.create', label: 'Create databases', group: 'Databases' },
  { key: 'databases.read', label: 'View databases', group: 'Databases' },
  { key: 'databases.update', label: 'Update databases', group: 'Databases' },
  { key: 'databases.delete', label: 'Delete databases', group: 'Databases' },
  { key: 'databases.view_password', label: 'Reveal database passwords', group: 'Databases' },
  { key: 'databases.rotate_password', label: 'Rotate database passwords', group: 'Databases' },
  { key: 'databases.test_connection', label: 'Test database connections', group: 'Databases' },
  { key: 'databases.export', label: 'Export database configs', group: 'Databases' },
  { key: 'databases.backup', label: 'Manage database backups', group: 'Databases' },

  { key: 'automation.create', label: 'Create automation', group: 'Automation' },
  { key: 'automation.read', label: 'View automation', group: 'Automation' },
  { key: 'automation.update', label: 'Update automation', group: 'Automation' },
  { key: 'automation.delete', label: 'Delete automation', group: 'Automation' },

  { key: 'manage.rename', label: 'Rename server', group: 'Manage' },
  { key: 'manage.update', label: 'Update config', group: 'Manage' },

  { key: 'activity.read', label: 'View activity', group: 'Activity' },
];

export const INSTANCE_PERMISSION_KEYS = new Set(
  INSTANCE_PERMISSION_CATALOG.map((def) => def.key),
);

export const DEFAULT_INSTANCE_USER_PERMISSIONS = [
  'terminal.access',
  'details.start',
  'details.stop',
  'details.restart',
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
      return 'terminal.access';
    case 'files':
      return 'files.read';
    case 'ports':
      return 'ports.read';
    case 'users':
      return 'users.read';
    case 'databases':
      return 'databases.read';
    case 'automation':
    case 'automation/edit':
      return 'automation.read';
    case 'sftp':
      return 'sftp.access';
    case 'activity':
      return 'activity.read';
    default:
      // The native file editor is a child route of the Files page
      // (files/edit/<path>) and carries the same read permission.
      if (slug === 'files/edit' || slug.startsWith('files/edit/')) return 'files.read';
      return null;
  }
}
