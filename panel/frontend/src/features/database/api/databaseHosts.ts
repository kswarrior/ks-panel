import client from '@/shared/api/client';

export interface DatabaseHost {
  id: number;
  name: string;
  engine: string;
  host: string;
  port: number;
  public_host: string;
  public_port: number;
  admin_username: string;
  has_password: boolean;
  tls: boolean;
  options: string;
  enabled: boolean;
  maintenance: boolean;
  priority: number;
  max_databases: number;
  allowed_prefixes: string;
  allowed_instances: string;
  version: string;
  health: string;
  last_health_at: string;
  last_error: string;
  allocations: number;
  created_at: string;
  updated_at: string;
}

export interface DatabaseHostInput {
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

export interface DatabaseEngineCapability {
  engine: string;
  default_port: number;
  max_database_len: number;
  max_username_len: number;
  backup_supported: boolean;
}

export interface DatabaseHostAllocation {
  database_id: number;
  instance_id: number;
  instance_name: string;
  name: string;
  engine: string;
  remote_name: string;
  state: string;
  provisioned: boolean;
  engine_version: string;
  last_error: string;
  created_at: string;
}

export async function listDatabaseHosts(): Promise<DatabaseHost[]> {
  const res = await client.get<{ hosts: DatabaseHost[] }>('/api/database-hosts');
  return Array.isArray(res.data?.hosts) ? res.data.hosts : [];
}

export async function listDatabaseEngineCapabilities(): Promise<DatabaseEngineCapability[]> {
  const res = await client.get<{ engines: DatabaseEngineCapability[] }>('/api/database-hosts/engines');
  return Array.isArray(res.data?.engines) ? res.data.engines : [];
}

export async function createDatabaseHost(input: DatabaseHostInput): Promise<DatabaseHost> {
  const res = await client.post<{ host: DatabaseHost }>('/api/database-hosts', input);
  return res.data.host;
}

export async function updateDatabaseHost(id: number, input: DatabaseHostInput): Promise<DatabaseHost> {
  const res = await client.put<{ host: DatabaseHost }>(`/api/database-hosts/${id}`, input);
  return res.data.host;
}

export async function deleteDatabaseHost(id: number): Promise<void> {
  await client.delete(`/api/database-hosts/${id}`);
}

export async function testDatabaseHost(id: number): Promise<{ ok: boolean; version?: string }> {
  const res = await client.post<{ ok: boolean; version?: string }>(`/api/database-hosts/${id}/test`);
  return res.data;
}

export async function listDatabaseHostAllocations(id: number): Promise<DatabaseHostAllocation[]> {
  const res = await client.get<{ allocations: DatabaseHostAllocation[] }>(`/api/database-hosts/${id}/allocations`);
  return Array.isArray(res.data?.allocations) ? res.data.allocations : [];
}
