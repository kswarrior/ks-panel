export interface MonitoringThresholds {
  cpuWarn: number;
  cpuDanger: number;
  memWarn: number;
  memDanger: number;
  diskWarn: number;
  diskDanger: number;
}

function pct(value: unknown, fallback: number): number {
  const n = typeof value === 'number' ? value : parseFloat(String(value ?? ''));
  if (!Number.isFinite(n)) return fallback;
  return Math.min(100, Math.max(1, Math.round(n)));
}

// monitoringThresholds reads optional per-instance overrides from the
// instance config so the built-in Monitoring tab follows the same warning
// semantics a custom page can opt into. Unknown/invalid values fall back to
// the historical defaults instead of breaking the tab.
export function monitoringThresholds(rawConfig?: string | null): MonitoringThresholds {
  let cfg: any = {};
  try {
    cfg = rawConfig ? JSON.parse(rawConfig) : {};
  } catch {
    cfg = {};
  }
  const m = cfg && typeof cfg.monitoring === 'object' && cfg.monitoring ? cfg.monitoring : {};
  const cpuWarn = pct(m.cpu_warn_pct, 80);
  const memWarn = pct(m.mem_warn_pct, 85);
  const diskWarn = pct(m.disk_warn_pct, 80);
  const cpuDanger = Math.max(cpuWarn, pct(m.cpu_danger_pct, 95));
  const memDanger = Math.max(memWarn, pct(m.mem_danger_pct, 95));
  const diskDanger = Math.max(diskWarn, pct(m.disk_danger_pct, 92));
  return { cpuWarn, cpuDanger, memWarn, memDanger, diskWarn, diskDanger };
}
