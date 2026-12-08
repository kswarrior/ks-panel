import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { useLocation, matchPath } from 'react-router-dom';
import { resolveInstanceNav, ResolvedNavEntry } from '@/shared/utils/instancePages';
import {
  instanceAllows,
  instancePermissionForPageSlug,
  type InstanceAccess,
} from '@/features/instances/utils/instancePermissions';

// InstanceNavContext carries the resolved sidebar nav for the currently
// active /instances/:id/ route. The Sidebar is mounted far up the tree so
// it can't fetch template state itself without an extra round-trip per nav
// hover; instead the InstanceDetail shell pushes the resolved entries
// here whenever the route changes.
//
// PAGES ARE PER-INSTANCE: the nav is resolved from the INSTANCE's own
// config (the deploy-time snapshot of the merged spec — template spec +
// per-deploy page overrides), NOT from the live template. That way a user
// who adds/removes/renames pages in the deploy form sees exactly those
// pages on their instance, and later template edits don't mutate already
// deployed instances.
//
// `loading` reflects whether the underlying instance fetch is still in
// flight — while it's true the global sidebar / InstanceTabs header shows
// a shimmering skeleton in place of the resolved entries. Without it the
// tab bar would render `null` for a few hundred ms before the first
// payload arrived (the existing "show nothing until nav populates" rule
// looked like the whole sub-page had disappeared).
interface InstanceNavContextValue {
  nav: ResolvedNavEntry[];
  instanceId: number | null;
  loading: boolean;
  access: InstanceAccess | null;
  setActiveInstance: (
    id: number | null,
    spec: Record<string, any> | null,
    loading?: boolean,
    access?: InstanceAccess | null,
  ) => void;
}

const Ctx = createContext<InstanceNavContextValue>({
  nav: [],
  instanceId: null,
  loading: false,
  access: null,
  setActiveInstance: () => {},
});

export const InstanceNavProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [instanceId, setInstanceId] = useState<number | null>(null);
  const [spec, setSpec] = useState<Record<string, any> | null>(null);
  const [loading, setLoading] = useState<boolean>(false);
  const [access, setAccess] = useState<InstanceAccess | null>(null);

  // setActiveInstance must be referentially stable: it's a dependency of the
  // useInstanceNavSync effect and the provider re-renders whenever the spec
  // updates. A fresh function identity here would re-trigger consumers'
  // effects on every provider render, which — combined with a freshly-parsed
  // spec object — drove an infinite render loop ("Too many re-renders") that
  // blanked the whole app the moment an instance's pages loaded.
  const setActiveInstance = useCallback(
    (
      id: number | null,
      s: Record<string, any> | null,
      isLoading?: boolean,
      nextAccess?: InstanceAccess | null,
    ) => {
      setInstanceId(id);
      setSpec(s);
      if (typeof isLoading === 'boolean') setLoading(isLoading);
      setAccess(nextAccess ?? null);
    },
    [],
  );

  const nav = useMemo<ResolvedNavEntry[]>(() => {
    if (instanceId == null) return [];
    // resolveInstanceNav applies custom page view permissions + navigation
    // (hidden / visible_if) when access is known; builtin permission keys
    // are filtered below. While access is null (loading) every configured
    // page is shown to avoid an empty tab bar flash.
    const entries = resolveInstanceNav(spec, access);
    // While access is still loading show every configured page (avoids an
    // empty tab bar flash); once it resolves hide pages the caller can't use.
    if (!access) return entries;
    return entries.filter((entry) => {
      const key = instancePermissionForPageSlug(entry.to);
      return !key || instanceAllows(access, key);
    });
  }, [instanceId, spec, access]);

  return (
    <Ctx.Provider value={{ nav, instanceId, loading, access, setActiveInstance }}>
      {children}
    </Ctx.Provider>
  );
};

export const useInstanceNav = (): InstanceNavContextValue => useContext(Ctx);

// useInstanceNavSync is a no-render hook that the InstanceDetail shell
// calls so the provider learns about the current route. It's deliberately
// separate from InstanceNavProvider so consumers that don't need
// /instances/:id/* (e.g. login) don't pay the template-fetch cost.
// `spec` is the parsed instance config (parseConfig(instance.config)).
// `loading` propagates the InstanceDetail loading flag into the context so
// InstanceTabs / the global sidebar can show a skeleton placeholder
// instead of an empty tab bar while the first GET is in flight.
export const useInstanceNavSync = (
  instanceId: number | null,
  spec: Record<string, any> | null,
  loading: boolean = false,
  access: InstanceAccess | null = null,
): void => {
  const { setActiveInstance } = useContext(Ctx);
  const location = useLocation();
  useEffect(() => {
    const m = matchPath('/instances/:id/*', location.pathname);
    const activeId = m && instanceId != null ? instanceId : null;
    setActiveInstance(
      activeId,
      activeId != null ? spec : null,
      activeId != null ? loading : false,
      activeId != null ? access : null,
    );
  }, [location.pathname, instanceId, spec, loading, access, setActiveInstance]);
};
