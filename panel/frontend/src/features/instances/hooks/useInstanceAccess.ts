import { useEffect, useState } from 'react';
import { getInstanceAccess } from '@/features/instances/api/instanceAccess';
import {
  EMPTY_INSTANCE_ACCESS,
  type InstanceAccess,
} from '@/features/instances/utils/instancePermissions';

const cache = new Map<number, InstanceAccess>();
const inflight = new Map<number, Promise<InstanceAccess>>();

function load(instanceId: number): Promise<InstanceAccess> {
  const existing = inflight.get(instanceId);
  if (existing) return existing;
  const p = getInstanceAccess(instanceId)
    .then((access) => {
      cache.set(instanceId, access);
      inflight.delete(instanceId);
      return access;
    })
    .catch(() => {
      cache.set(instanceId, EMPTY_INSTANCE_ACCESS);
      inflight.delete(instanceId);
      return EMPTY_INSTANCE_ACCESS;
    });
  inflight.set(instanceId, p);
  return p;
}

/** Resolves the caller's instance-scoped permissions. Returns null while the
 *  first fetch is in flight so callers can avoid flashing a locked-down UI. */
export function useInstanceAccess(instanceId: number | null | undefined): InstanceAccess | null {
  const [access, setAccess] = useState<InstanceAccess | null>(() =>
    instanceId ? cache.get(instanceId) ?? null : null,
  );

  useEffect(() => {
    if (!instanceId) {
      setAccess(null);
      return;
    }
    const cached = cache.get(instanceId);
    if (cached) {
      setAccess(cached);
      return;
    }
    let alive = true;
    load(instanceId).then((resolved) => {
      if (alive) setAccess(resolved);
    });
    return () => {
      alive = false;
    };
  }, [instanceId]);

  return access;
}

export function invalidateInstanceAccess(instanceId: number): void {
  cache.delete(instanceId);
}
