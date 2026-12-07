import { useEffect, useState } from 'react';
import { getMetrics, getMetricsHistory } from '@/features/instances/api/instanceAdvanced';
import type { MetricsSnapshot } from '@/features/instances/types/instanceAdvanced';

// num coerces a metrics blob field to a finite non-negative number or null.
export function metricsNum(v: unknown): number | null {
  const n = typeof v === 'number' ? v : parseFloat(String(v ?? ''));
  return Number.isFinite(n) && (n as number) >= 0 ? (n as number) : null;
}

export interface LivePoint {
  t: number;
  cpu: number | null;
  ramPct: number | null;
  diskPct: number | null;
  memUsed: number | null;
  memTotal: number | null;
  diskUsed: number | null;
  diskTotal: number | null;
  uptime: number | null;
  netRx: number | null;
  netTx: number | null;
  netRxRate: number | null;
  netTxRate: number | null;
  netInterfaces: string[];
  netScope: 'instance' | 'host' | null;
  netAvailable: boolean;
  netRateAvailable: boolean;
  netCounterReset: boolean;
  netInterfaceChanged: boolean;
}

function toPoint(m: MetricsSnapshot, t = Date.now()): LivePoint {
  const memUsed = metricsNum(m?.mem_used ?? m?.mem);
  const memTotal = metricsNum(m?.mem_total);
  const diskUsed = metricsNum(m?.disk_used ?? m?.disk);
  const diskTotal = metricsNum(m?.disk_total);
  const netRx = metricsNum(m?.net_rx ?? m?.net_in);
  const netTx = metricsNum(m?.net_tx ?? m?.net_out);
  const netRxRate = metricsNum(m?.net_rx_rate);
  const netTxRate = metricsNum(m?.net_tx_rate);
  const unsupported = Array.isArray(m?.unsupported) ? m.unsupported.map(String) : [];
  const netUnsupported = unsupported.includes('net_in') || unsupported.includes('net_out');
  const ifaceNames = Array.isArray(m?.net_interfaces)
    ? m.net_interfaces
        .map((it) => (typeof it?.name === 'string' ? it.name : ''))
        .filter((name): name is string => name.length > 0)
    : [];
  const scopeRaw = typeof m?.net_scope === 'string' ? m.net_scope : m?.metrics_scope;
  const netScope = scopeRaw === 'instance' || scopeRaw === 'host' ? scopeRaw : null;
  return {
    t,
    cpu: metricsNum(m?.cpu_pct ?? m?.cpu),
    ramPct:
      memUsed !== null && memTotal !== null && memTotal > 0
        ? (memUsed / memTotal) * 100
        : metricsNum(m?.mem_pct),
    diskPct:
      diskUsed !== null && diskTotal !== null && diskTotal > 0
        ? (diskUsed / diskTotal) * 100
        : metricsNum(m?.disk_pct),
    memUsed,
    memTotal,
    diskUsed,
    diskTotal,
    uptime: metricsNum(m?.uptime),
    netRx,
    netTx,
    netRxRate,
    netTxRate,
    netInterfaces: ifaceNames,
    netScope,
    netAvailable: !netUnsupported && (netRx !== null || netTx !== null),
    netRateAvailable: m?.net_rate_available === true || netRxRate !== null || netTxRate !== null,
    netCounterReset: m?.net_counter_reset === true,
    netInterfaceChanged: m?.net_interface_changed === true,
  };
}

function mergeHistory(base: LivePoint[], incoming: LivePoint[], keep: number): LivePoint[] {
  const byTime = new Map<number, LivePoint>();
  for (const point of [...base, ...incoming]) {
    if (Number.isFinite(point.t)) byTime.set(point.t, point);
  }
  return Array.from(byTime.values())
    .sort((a, b) => a.t - b.t)
    .slice(-Math.max(1, keep));
}

// useLiveMetrics polls the instance's live metrics endpoint (the same feed
// the Home page tiles read) while `live`, keeping a history ring for
// graphs plus the latest point for tiles. The endpoint is self-sufficient:
// it serves the built-in menu + Overview without requiring any custom
// instance page.
//
// Failure policy: transient errors keep the last snapshot (reads as '—'
// only when nothing ever arrived). A 403 — ownership scope denial — stops
// polling until `live` flips, instead of hammering a guaranteed denial
// every few seconds.
//
// opts.history seeds the ring from the server-side metrics history so a page
// refresh does not erase the chart. It is opt-in because the Home page renders
// one hook per instance and should not issue N history queries.
export function useLiveMetrics(
  instanceId: number,
  live: boolean,
  opts?: {
    intervalMs?: number;
    keep?: number;
    history?: boolean;
    historyMinutes?: number;
  },
): {
  latest: LivePoint | null;
  history: LivePoint[];
  loading: boolean;
  historyLoading: boolean;
  denied: boolean;
  error: string | null;
  stale: boolean;
} {
  const intervalMs = opts?.intervalMs ?? 4000;
  const keep = opts?.keep ?? 60;
  const historyMinutes = opts?.historyMinutes ?? 15;
  const withHistory = opts?.history ?? false;
  const [denied, setDenied] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [history, setHistory] = useState<LivePoint[]>([]);
  const [historyLoading, setHistoryLoading] = useState(false);
  const [clock, setClock] = useState(() => Date.now());

  // A fresh live window (e.g. stopped → running) re-arms after a denial.
  useEffect(() => {
    if (!live) {
      setDenied(false);
      setHistory([]);
      setError(null);
    }
  }, [live]);

  // A different instance must never inherit the previous instance's graph.
  useEffect(() => {
    setHistory([]);
    setDenied(false);
    setError(null);
  }, [instanceId]);

  useEffect(() => {
    if (!live) return;
    const id = window.setInterval(() => setClock(Date.now()), 5000);
    return () => window.clearInterval(id);
  }, [live]);

  useEffect(() => {
    if (!Number.isFinite(instanceId) || !live || denied || !withHistory) {
      setHistoryLoading(false);
      return;
    }
    let dead = false;
    setHistoryLoading(true);
    getMetricsHistory(instanceId, historyMinutes)
      .then((res) => {
        if (dead) return;
        const points = (res.points ?? [])
          .filter((p) => Number.isFinite(p.t))
          .map((p) => toPoint(p, p.t));
        if (points.length > 0) {
          setHistory((h) => mergeHistory(h, points, keep));
        }
      })
      .catch(() => {
        /* live polling still works without server history */
      })
      .finally(() => {
        if (!dead) setHistoryLoading(false);
      });
    return () => {
      dead = true;
    };
  }, [instanceId, live, denied, withHistory, historyMinutes, keep]);

  useEffect(() => {
    if (!Number.isFinite(instanceId) || !live || denied) {
      if (!live) setHistory([]);
      return;
    }
    let dead = false;
    // Skip a tick while the previous poll is still in flight: the edge
    // inspect aborts at ~10s but the interval is 4s, so without this guard
    // a wedged edge piles up overlapping slow requests that resolve out of
    // order and hammer the panel.
    let inFlight = false;
    const poll = async () => {
      if (inFlight) return;
      inFlight = true;
      try {
        const m = await getMetrics(instanceId);
        if (dead) return;
        const pt = toPoint(m ?? {});
        setHistory((h) => mergeHistory(h, [pt], keep));
        setError(null);
      } catch (e: any) {
        if (dead) return;
        if (e?.response?.status === 403) setDenied(true);
        else setError(e?.message || 'Metrics request failed');
        /* otherwise keep last snapshot */
      } finally {
        inFlight = false;
      }
    };
    // Pause the poll while the tab is hidden (battery / CPU on phones);
    // resume with one immediate tick so the graph has a fresh point.
    let timer: number | null = null;
    const start = () => {
      if (timer === null) timer = window.setInterval(() => { void poll(); }, intervalMs);
    };
    const stop = () => {
      if (timer !== null) {
        window.clearInterval(timer);
        timer = null;
      }
    };
    const onVisibility = () => {
      if (document.hidden) stop();
      else { void poll(); start(); }
    };
    void poll();
    if (!document.hidden) start();
    document.addEventListener('visibilitychange', onVisibility);
    return () => {
      dead = true;
      stop();
      document.removeEventListener('visibilitychange', onVisibility);
    };
  }, [instanceId, live, denied, intervalMs, keep]);

  const latest = history.length > 0 ? history[history.length - 1] : null;
  return {
    latest,
    history,
    // Loading = waiting for the first snapshot while live. Lets callers
    // render a skeleton instead of the '—' placeholder.
    loading: live && history.length === 0 && !denied,
    historyLoading,
    denied,
    error,
    stale:
      live &&
      !denied &&
      latest !== null &&
      clock - latest.t > Math.max(intervalMs * 3, 15000),
  };
}
