import client from '@/shared/api/client';

export interface InstancePermissionDef {
  key: string;
  label: string;
  group: string;
}

export interface InstanceSubuser {
  id: number;
  instance_id: number;
  user_id: number;
  username: string;
  email: string;
  permissions: string[];
  created_at: string;
}

export interface InstanceOwner {
  id: number;
  username: string;
  email: string;
}

export interface InstanceUsersSnapshot {
  owner: InstanceOwner | null;
  users: InstanceSubuser[];
  permissions: InstancePermissionDef[];
  can_manage: boolean;
}

export async function getInstanceUsers(instanceId: number): Promise<InstanceUsersSnapshot> {
  const res = await client.get<Partial<InstanceUsersSnapshot>>(`/api/instances/${instanceId}/users`);
  const data = res.data ?? {};
  return {
    owner: data.owner ?? null,
    users: Array.isArray(data.users) ? data.users : [],
    permissions: Array.isArray(data.permissions) ? data.permissions : [],
    can_manage: data.can_manage === true,
  };
}

export async function addInstanceUser(
  instanceId: number,
  identifier: string,
  permissions: string[],
): Promise<InstanceSubuser> {
  const res = await client.post<{ user: InstanceSubuser }>(`/api/instances/${instanceId}/users`, {
    identifier,
    permissions,
  });
  return res.data.user;
}

export async function updateInstanceUser(
  instanceId: number,
  userId: number,
  permissions: string[],
): Promise<void> {
  await client.put(`/api/instances/${instanceId}/users/${userId}`, { permissions });
}

export async function removeInstanceUser(instanceId: number, userId: number): Promise<void> {
  await client.delete(`/api/instances/${instanceId}/users/${userId}`);
}
