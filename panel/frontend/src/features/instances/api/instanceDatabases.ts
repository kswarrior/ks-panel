import client from '@/shared/api/client';

export interface InstanceDatabase {
  id: number;
  instance_id: number;
  name: string;
  engine: string;
  host: string;
  port: number;
  username: string;
  created_at: string;
  updated_at: string;
}

export interface InstanceDatabasesSnapshot {
  databases: InstanceDatabase[];
  engines: string[];
  can_manage: boolean;
}

export interface CreateInstanceDatabaseInput {
  name: string;
  engine: string;
  host: string;
  port: number;
  username: string;
  password: string;
}

export async function getInstanceDatabases(instanceId: number): Promise<InstanceDatabasesSnapshot> {
  const res = await client.get<Partial<InstanceDatabasesSnapshot>>(`/api/instances/${instanceId}/databases`);
  const data = res.data ?? {};
  return {
    databases: Array.isArray(data.databases) ? data.databases : [],
    engines: Array.isArray(data.engines) ? data.engines : [],
    can_manage: data.can_manage === true,
  };
}

export async function createInstanceDatabase(
  instanceId: number,
  input: CreateInstanceDatabaseInput,
): Promise<{ database: InstanceDatabase; password: string }> {
  const res = await client.post<{ database: InstanceDatabase; password: string }>(
    `/api/instances/${instanceId}/databases`,
    input,
  );
  return res.data;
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

export async function deleteInstanceDatabase(instanceId: number, databaseId: number): Promise<void> {
  await client.delete(`/api/instances/${instanceId}/databases/${databaseId}`);
}
