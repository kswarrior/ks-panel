import client from '@/shared/api/client';
import type { InstanceAccess } from '@/features/instances/utils/instancePermissions';

export async function getInstanceAccess(instanceId: number): Promise<InstanceAccess> {
  const res = await client.get<Partial<InstanceAccess>>(`/api/instances/${instanceId}/access`);
  return {
    unrestricted: res.data?.unrestricted === true,
    permissions: Array.isArray(res.data?.permissions) ? res.data.permissions : [],
  };
}
