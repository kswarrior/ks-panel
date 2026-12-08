import client from '@/shared/api/client';

export type DatabaseMode = 'external' | 'managed';
export type DatabaseState =
  | 'PENDING'
  | 'PROVISIONING'
  | 'ACTIVE'
  | 'FAILED'
  | 'ROTATING'
  | 'DELETING'
  | 'RECOVERY_REQUIRED'
  | '';

export interface InstanceDatabase {
  id: number;
  instance_id: number;
  name: string;
  engine: string;
  host: string;
  port: number;
  username: string;
  managed: boolean;
  host_id?: number;
  host_name?: string;
  host_health?: string;
  state?: DatabaseState;
  provisioned?: boolean;
  engine_version?: string;
  last_error?: string;
  last_rotated_at?: string;
  remote_name?: string;
  created_at: string;
  updated_at: string;
}

export interface ManagedHostChoice {
  id: number;
  name: string;
  engine: string;
  health: string;
  enabled: boolean;
  maintenance: boolean;
  available: boolean;
  allocations: number;
  max_databases: number;
}

export interface InstanceDatabasePermissions {
  create: boolean;
  read: boolean;
  update: boolean;
  delete: boolean;
  view_password: boolean;
  rotate_password: boolean;
  test_connection: boolean;
  export: boolean;
  backup: boolean;
}

export interface InstanceDatabasesSnapshot {
  databases: InstanceDatabase[];
  engines: string[];
  backup_engines: string[];
  can_manage: boolean;
  permissions: InstanceDatabasePermissions;
  managed_hosts: ManagedHostChoice[];
  max_databases: number;
}

const EMPTY_PERMISSIONS: InstanceDatabasePermissions = {
  create: false,
  read: false,
  update: false,
  delete: false,
  view_password: false,
  rotate_password: false,
  test_connection: false,
  export: false,
  backup: false,
};

export async function getInstanceDatabases(instanceId: number): Promise<InstanceDatabasesSnapshot> {
  const res = await client.get<Partial<InstanceDatabasesSnapshot>>(`/api/instances/${instanceId}/databases`);
  const data = res.data ?? {};
  return {
    databases: Array.isArray(data.databases) ? data.databases : [],
    engines: Array.isArray(data.engines) ? data.engines : [],
    backup_engines: Array.isArray(data.backup_engines) ? data.backup_engines : [],
    can_manage: data.can_manage === true,
    permissions: { ...EMPTY_PERMISSIONS, ...(data.permissions ?? {}) },
    managed_hosts: Array.isArray(data.managed_hosts) ? data.managed_hosts : [],
    max_databases: typeof data.max_databases === 'number' ? data.max_databases : 25,
  };
}

export interface CreateInstanceDatabaseInput {
  name: string;
  engine: string;
  mode: DatabaseMode;
  host?: string;
  port?: number;
  host_id?: number;
  username?: string;
  password?: string;
}

export interface CreateInstanceDatabaseResult {
  database: InstanceDatabase;
  password: string;
  managed: boolean;
  warning?: string;
}

export async function createInstanceDatabase(
  instanceId: number,
  input: CreateInstanceDatabaseInput,
): Promise<CreateInstanceDatabaseResult> {
  const res = await client.post<CreateInstanceDatabaseResult>(
    `/api/instances/${instanceId}/databases`,
    input,
  );
  return res.data;
}

export async function updateExternalDatabaseCredentials(
  instanceId: number,
  databaseId: number,
  input: { host: string; port: number; username: string; password: string },
): Promise<InstanceDatabase> {
  const res = await client.put<{ database: InstanceDatabase }>(
    `/api/instances/${instanceId}/databases/${databaseId}`,
    input,
  );
  return res.data.database;
}

export async function retryInstanceDatabaseProvisioning(
  instanceId: number,
  databaseId: number,
): Promise<InstanceDatabase> {
  const res = await client.post<{ database: InstanceDatabase }>(
    `/api/instances/${instanceId}/databases/${databaseId}/retry`,
  );
  return res.data.database;
}

export async function revealInstanceDatabasePassword(instanceId: number, databaseId: number): Promise<string> {
  const res = await client.post<{ password: string }>(
    `/api/instances/${instanceId}/databases/${databaseId}/reveal`,
  );
  return res.data.password;
}

export async function rotateInstanceDatabasePassword(
  instanceId: number,
  databaseId: number,
): Promise<string> {
  const res = await client.post<{ password: string }>(
    `/api/instances/${instanceId}/databases/${databaseId}/rotate`,
    {},
  );
  return res.data.password;
}

export async function testInstanceDatabase(
  instanceId: number,
  databaseId: number,
): Promise<{ ok: boolean; engine_version?: string }> {
  const res = await client.post<{ ok: boolean; engine_version?: string }>(
    `/api/instances/${instanceId}/databases/${databaseId}/test`,
  );
  return res.data;
}

export interface ExportDatabaseResult {
  filename: string;
  content_type: string;
  content: string;
}

export async function exportInstanceDatabase(
  instanceId: number,
  databaseId: number,
  format: 'json' | 'env' | 'uri',
  includePassword: boolean,
): Promise<ExportDatabaseResult> {
  const res = await client.post<ExportDatabaseResult>(
    `/api/instances/${instanceId}/databases/${databaseId}/export`,
    { format, include_password: includePassword },
  );
  return res.data;
}

export interface DatabaseBackup {
  id: number;
  database_id: number;
  engine: string;
  status: 'PENDING' | 'RUNNING' | 'COMPLETED' | 'FAILED' | 'CANCELLED';
  filename: string;
  size_bytes: number;
  error?: string;
  restore_status?: string;
  restore_error?: string;
  created_at: string;
  updated_at: string;
}

export interface BackupsSnapshot {
  backups: DatabaseBackup[];
  backup_supported: boolean;
  tools_available: boolean;
}

export async function listInstanceDatabaseBackups(instanceId: number, databaseId: number): Promise<BackupsSnapshot> {
  const res = await client.get<BackupsSnapshot>(`/api/instances/${instanceId}/databases/${databaseId}/backups`);
  return res.data;
}

export async function createInstanceDatabaseBackup(instanceId: number, databaseId: number): Promise<DatabaseBackup> {
  const res = await client.post<{ backup: DatabaseBackup }>(
    `/api/instances/${instanceId}/databases/${databaseId}/backups`,
  );
  return res.data.backup;
}

export async function restoreInstanceDatabaseBackup(
  instanceId: number,
  databaseId: number,
  backupId: number,
): Promise<void> {
  await client.post(`/api/instances/${instanceId}/databases/${databaseId}/backups/${backupId}/restore`);
}

export async function cancelInstanceDatabaseBackup(
  instanceId: number,
  databaseId: number,
  backupId: number,
): Promise<void> {
  await client.post(`/api/instances/${instanceId}/databases/${databaseId}/backups/${backupId}/cancel`);
}

export async function deleteInstanceDatabaseBackup(
  instanceId: number,
  databaseId: number,
  backupId: number,
): Promise<void> {
  await client.delete(`/api/instances/${instanceId}/databases/${databaseId}/backups/${backupId}`);
}

export async function downloadInstanceDatabaseBackup(
  instanceId: number,
  databaseId: number,
  backupId: number,
): Promise<Blob> {
  const res = await client.get(
    `/api/instances/${instanceId}/databases/${databaseId}/backups/${backupId}/download`,
    { responseType: 'blob' },
  );
  return res.data as Blob;
}

export async function deleteInstanceDatabase(
  instanceId: number,
  databaseId: number,
  options?: { deleteDatabase?: boolean; confirmName?: string },
): Promise<void> {
  const params = new URLSearchParams();
  if (options?.deleteDatabase) {
    params.set('delete_database', 'true');
    params.set('confirm_name', options.confirmName ?? '');
  }
  const suffix = params.toString() ? `?${params.toString()}` : '';
  await client.delete(`/api/instances/${instanceId}/databases/${databaseId}${suffix}`);
}
