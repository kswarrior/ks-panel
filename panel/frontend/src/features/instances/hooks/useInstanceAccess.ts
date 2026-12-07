import { useEffect, useState } from 'react';
import { getInstanceAccess } from '@/features/instances/api/instanceAccess';
import { useAuthStore } from '@/shared/stores/authStore';
import {
  EMPTY_INSTANCE_ACCESS,
  type InstanceAccess,
} from '@/features/instances/utils/instancePermissions';

// Keyed by account + instance: the SPA can switch between remembered
// accounts without a reload, and permissions are per-user.
const cache = new Map<string, InstanceAccess>();
const inflight = new Map<string, Promise<InstanceAccess>>();

function cacheKey(userId: number, instanceId: number): string {
  return `${userId}:${instanceId}`;
}

function load(key: string, instanceId: number): Promise<InstanceAccess> {
  const existing = inflight.get(key);
  if (existing) return existing;
  const p = getInstanceAccess(instanceId)
    .then((access) => {
      cache.set(key, access);
      inflight.delete(key);
      return access;
    })
    .catch(() => {
      cache.set(key, EMPTY_INSTANCE_ACCESS);
      inflight.delete(key);
      return EMPTY_INSTANCE_ACCESS;
    });
  inflight.set(key, p);
  return p;
}

/** Resolves the caller's instance-scoped permissions. Returns null while the
 *  first fetch is in flight so callers can avoid flashing a locked-down UI. */
export function useInstanceAccess(instanceId: number | null | undefined): InstanceAccess | null {
  const userId = useAuthStore((s) => s.user?.id ?? 0);
  const key = instanceId ? cacheKey(userId, instanceId) : '';

  const [access, setAccess] = useState<InstanceAccess | null>(() =>
    key ? cache.get(key) ?? null : null,
  );

  useEffect(() => {
    if (!instanceId || !key) {
      setAccess(null);
      return;
    }
    const cached = cache.get(key);
    if (cached) {
      setAccess(cached);
      return;
    }
    // Drop the previous account/instance value until the new one resolves.
    setAccess(null);
    let alive = true;
    load(key, instanceId).then((resolved) => {
      if (alive) setAccess(resolved);
    });
    return () => {
      alive = false;
    };
  }, [instanceId, key]);

  return access;
}

export function invalidateInstanceAccess(instanceId: number): void {
  for (const key of Array.from(cache.keys())) {
    if (key.endsWith(`:${instanceId}`)) cache.delete(key);
  }
}
