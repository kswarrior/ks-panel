// Per-instance advanced feature types: secrets/env vault, automation jobs +
// runs, snapshots, the per-instance audit feed, and cached live state.

export interface Secret {
  id: number;
  instance_id: number;
  key: string;
  /** Visible-env value OR the revealed secret. Always present for is_secret=0;
   * populated for is_secret=1 only when an explicit reveal call was made. */
  value?: string;
  /** Masked preview, e.g. "ab••••cd". Present for is_secret=1 secrets. */
  masked_value?: string;
  is_secret: boolean;
  description?: string;
  created_at: string;
  updated_at: string;
}

export interface SecretUpsert {
  key: string;
  value: string;
  is_secret: boolean;
  description?: string;
}

export interface Automation {
  id: number;
  instance_id: number;
  name: string;
  command: string;
  /** 5-field cron expression, or '' for on-demand-only jobs. */
  schedule: string;
  enabled: boolean;
  secret_refs: string[];
  timeout_sec: number;
  last_run_at?: string;
  next_run_at?: string;
  created_at: string;
  updated_at: string;
}

export interface AutomationUpsert {
  name: string;
  command: string;
  schedule: string;
  enabled: boolean;
  secret_refs?: string[];
  timeout_sec?: number;
}

export interface AutomationRun {
  id: number;
  job_id: number;
  instance_id: number;
  trigger: 'schedule' | 'manual';
  command: string;
  stdout: string;
  stderr: string;
  exit_code: number;
  duration_ms: number;
  error?: string;
  started_at: string;
  finished_at?: string;
}

/** Result of a manual "Run now" trigger. Mirrors the backend response. */
export interface AutomationRunResult {
  run_id: number;
  exit_code: number;
  duration_ms: number;
  stdout: string;
  stderr: string;
  error?: string;
}

export interface InstanceSnapshot {
  id: number;
  instance_id: number;
  name: string;
  external_ref?: string;
  size_bytes?: number;
  note?: string;
  created_at: string;
}

export interface InstanceAuditRow {
  id: number;
  instance_id: number;
  actor: string;
  action: string;
  detail?: string;
  /** dashboard | api | system | automation (omitted on very old rows). */
  source?: string;
  /** Structured, non-secret context; only present with AUDIT_VIEW_METADATA. */
  metadata?: Record<string, unknown> | null;
  /** Redacted unless the caller holds AUDIT_VIEW_METADATA. */
  ip_address?: string;
  user_agent?: string;
  created_at: string;
}

export interface InstanceAuditFacets {
  actions: string[];
  actors: string[];
  sources: string[];
}

export interface InstanceAuditPage {
  rows: InstanceAuditRow[];
  next_cursor?: string;
  has_more: boolean;
  total: number;
  facets: InstanceAuditFacets;
  can_view_metadata: boolean;
}

export interface InstanceAuditQuery {
  action?: string;
  actor?: string;
  source?: string;
  from?: string;
  to?: string;
  ip?: string;
  cursor?: string;
  limit?: number;
}

/** Opaque driver-supplied live-state shapes. Decoded inline by the pages. */
export interface ProcessRow {
  pid: number;
  cmd?: string;
  name?: string;
  cpu?: number;
  mem?: number;
  rss?: number;
  user?: string;
}

export interface PortRow {
  proto?: string;
  laddr?: string;
  raddr?: string;
  pid?: number;
  state?: string;
}

export interface MetricsSnapshot {
  cpu?: number;
  cpu_pct?: number;
  mem?: number;
  mem_pct?: number;
  mem_used?: number;
  mem_total?: number;
  disk?: number;
  disk_pct?: number;
  disk_used?: number;
  disk_total?: number;
  net_rx?: number;
  net_tx?: number;
  net_in?: number;
  net_out?: number;
  net_rx_rate?: number;
  net_tx_rate?: number;
  net_rate_available?: boolean;
  net_counter_reset?: boolean;
  net_interface_changed?: boolean;
  net_scope?: string;
  metrics_scope?: string;
  net_interfaces?: Array<{ name?: string; rx?: number; tx?: number; virtual?: boolean }>;
  unsupported?: string[];
  load1?: number;
  uptime?: number;
  [k: string]: unknown;
}

export interface MetricsHistoryPoint extends MetricsSnapshot {
  t: number;
}

export interface MetricsHistoryResponse {
  points: MetricsHistoryPoint[];
  window_minutes: number;
  retention_minutes: number;
  sample_seconds: number;
}

/** Cached resource usage for instance cards - from /api/instances/cached-resources */
export interface CachedResource {
  id: number;
  cpu_pct: number;
  mem_used: number;
  mem_total: number;
  disk_used: number;
  disk_total: number;
  uptime: number;
  status?: string;
  updated_at: string;
}