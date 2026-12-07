import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { listInstanceAuditPage } from '../api/instanceAdvanced';
import type {
  InstanceAuditPage,
  InstanceAuditRow,
} from '@/features/instances/types/instanceAdvanced';

interface AuditFilters {
  action: string;
  actor: string;
  source: string;
  from: string;
  to: string;
  ip: string;
}

const EMPTY_FILTERS: AuditFilters = {
  action: '',
  actor: '',
  source: '',
  from: '',
  to: '',
  ip: '',
};

const PAGE_SIZE = 25;

const SOURCE_META: Record<string, { label: string; color: string }> = {
  dashboard: { label: 'Dashboard', color: 'var(--ks-info)' },
  api: { label: 'API', color: 'var(--ks-purple)' },
  system: { label: 'System', color: 'var(--ks-muted)' },
  automation: { label: 'Automation', color: 'var(--ks-warn)' },
};

function fmtDate(iso: string | undefined | null): string {
  if (!iso) return '—';
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? '—' : d.toLocaleString();
}

function actionLabel(action: string): string {
  const parts = action.split(/[._]/).filter(Boolean);
  if (parts.length === 0) return 'Event';
  const label = parts.join(' ');
  return label.charAt(0).toUpperCase() + label.slice(1);
}

function actionIcon(action: string): React.ReactNode {
  const head = action.toLowerCase().split(/[._]/)[0];
  const cls = 'w-4 h-4 shrink-0';
  const icons: Record<string, React.ReactNode> = {
    start: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={cls} style={{ color: 'var(--ks-ok)' }}><polygon points="5 3 19 12 5 21 5 3" /></svg>,
    stop: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={cls} style={{ color: 'var(--ks-bad)' }}><rect x="6" y="6" width="12" height="12" /></svg>,
    restart: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={cls} style={{ color: 'var(--ks-warn)' }}><path d="M23 4v6h-6" /><path d="M1 20v-6h6" /><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15" /></svg>,
    destroy: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={cls} style={{ color: 'var(--ks-bad)' }}><polyline points="3 6 5 6 21 6" /><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" /></svg>,
    reinstall: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={cls} style={{ color: 'var(--ks-info)' }}><path d="M23 4v6h-6" /><path d="M1 20v-6h6" /><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15" /></svg>,
    create: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={cls} style={{ color: 'var(--ks-purple)' }}><line x1="12" y1="5" x2="12" y2="19" /><line x1="5" y1="12" x2="19" y2="12" /></svg>,
    deploy: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={cls} style={{ color: 'var(--ks-cyan)' }}><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" /><polyline points="17 8 12 3 7 8" /><line x1="12" y1="3" x2="12" y2="15" /></svg>,
    suspend: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={cls} style={{ color: 'var(--ks-warn)' }}><circle cx="12" cy="12" r="10" /><line x1="4.93" y1="4.93" x2="19.07" y2="19.07" /></svg>,
    unsuspend: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={cls} style={{ color: 'var(--ks-ok)' }}><circle cx="12" cy="12" r="10" /><path d="M9 12l2 2 4-4" /></svg>,
    snapshot: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={cls} style={{ color: 'var(--ks-pink)' }}><rect x="3" y="3" width="18" height="18" rx="2" /><circle cx="8.5" cy="8.5" r="1.5" /><path d="M21 15l-5-5L5 21" /></svg>,
    ports: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={cls} style={{ color: 'var(--ks-cyan)' }}><circle cx="12" cy="12" r="9" /><path d="M3 12h18M12 3a15 15 0 0 1 0 18M12 3a15 15 0 0 0 0 18" /></svg>,
    automation: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={cls} style={{ color: 'var(--ks-warn)' }}><circle cx="12" cy="12" r="9" /><path d="M12 7v5l3 2" /></svg>,
    secret: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={cls} style={{ color: 'var(--ks-purple)' }}><path d="M21 2l-2 2m-1.5 1.5a5 5 0 0 0-7 7L3 21l3 .5.5 3L14 17a5 5 0 0 0 7-7L17.5 13.5" /></svg>,
    sftp: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={cls} style={{ color: 'var(--ks-info)' }}><path d="M13 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V9z" /><polyline points="13 2 13 9 20 9" /></svg>,
    rename: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={cls} style={{ color: 'var(--ks-info)' }}><path d="M12 20h9" /><path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4z" /></svg>,
  };
  return icons[head] ?? (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={cls} style={{ color: 'var(--ks-muted)' }}><circle cx="12" cy="12" r="10" /><path d="M12 8h.01M12 12v4" /></svg>
  );
}

const fieldClass =
  'w-full rounded-lg border border-white/10 bg-white/5 px-2.5 py-1.5 text-xs outline-none focus:border-white/30';

const InstanceActivityTab: React.FC<{ instanceId: number }> = ({ instanceId }) => {
  const [filters, setFilters] = useState<AuditFilters>({ ...EMPTY_FILTERS });
  const [ipDraft, setIpDraft] = useState('');
  const [page, setPage] = useState<InstanceAuditPage | null>(null);
  const [loading, setLoading] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState('');
  const [expanded, setExpanded] = useState<number | null>(null);
  const [cursorStack, setCursorStack] = useState<Array<string | undefined>>([undefined]);
  const [cursorIndex, setCursorIndex] = useState(0);
  const [reloadKey, setReloadKey] = useState(0);

  const cursor = cursorStack[cursorIndex];
  const filterKey = useMemo(() => JSON.stringify(filters), [filters]);

  useEffect(() => {
    let dead = false;
    setError('');
    if (!page) setLoading(true);
    else setRefreshing(true);
    listInstanceAuditPage(instanceId, {
      ...filters,
      cursor,
      limit: PAGE_SIZE,
    })
      .then((next) => {
        if (dead) return;
        setPage(next);
        setExpanded((current) =>
          current !== null && next.rows.some((row) => row.id === current) ? current : null,
        );
      })
      .catch((e: unknown) => {
        if (dead) return;
        const data = (e as { response?: { data?: unknown } })?.response?.data;
        const serverMsg =
          typeof data === 'string'
            ? data
            : data && typeof (data as { error?: unknown }).error === 'string'
              ? String((data as { error: string }).error)
              : '';
        setError(serverMsg || (e instanceof Error ? e.message : 'Failed to load activity'));
      })
      .finally(() => {
        if (dead) return;
        setLoading(false);
        setRefreshing(false);
      });
    return () => {
      dead = true;
    };
    // filterKey serialises the object so each applied change fires once.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [instanceId, filterKey, cursor, reloadKey]);

  const applyFilters = useCallback((next: Partial<AuditFilters>) => {
    setExpanded(null);
    setCursorStack([undefined]);
    setCursorIndex(0);
    setFilters((prev) => ({ ...prev, ...next }));
  }, []);

  const setFilter = (key: keyof AuditFilters, value: string) => {
    applyFilters({ [key]: value } as Partial<AuditFilters>);
  };

  const clearFilters = () => {
    setIpDraft('');
    setExpanded(null);
    setCursorStack([undefined]);
    setCursorIndex(0);
    setFilters({ ...EMPTY_FILTERS });
  };

  const hasFilters = Object.values(filters).some(Boolean);
  const actions = useMemo(
    () => Array.from(new Set([...(page?.facets.actions ?? []), filters.action].filter(Boolean))),
    [page?.facets.actions, filters.action],
  );
  const actors = useMemo(
    () => Array.from(new Set([...(page?.facets.actors ?? []), filters.actor].filter(Boolean))),
    [page?.facets.actors, filters.actor],
  );
  const sources = useMemo(
    () => Array.from(new Set([...(page?.facets.sources ?? []), filters.source].filter(Boolean))),
    [page?.facets.sources, filters.source],
  );

  const rows = page?.rows ?? [];
  const canViewMetadata = page?.can_view_metadata ?? false;

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-xl font-semibold flex items-center gap-2" style={{ color: 'var(--ks-text-heading)' }}>
          Activity
          {page && (
            <span
              className="px-2 py-0.5 rounded-full text-[10px] font-medium tabular-nums"
              style={{
                color: 'var(--ks-info)',
                background: 'color-mix(in srgb, var(--ks-info) 14%, transparent)',
                border: '1px solid color-mix(in srgb, var(--ks-info) 45%, transparent)',
              }}
            >
              {page.total}
            </span>
          )}
        </h2>
        <button
          type="button"
          onClick={() => setReloadKey((n) => n + 1)}
          disabled={loading || refreshing}
          className="inline-flex items-center gap-1.5 rounded-lg border border-white/10 bg-white/5 px-3 py-1.5 text-xs hover:border-white/25 transition disabled:opacity-50"
          style={{ color: 'var(--ks-text-body)' }}
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className={`w-3.5 h-3.5 ${refreshing ? 'animate-spin' : ''}`} aria-hidden="true"><path d="M23 4v6h-6" /><path d="M1 20v-6h6" /><path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15" /></svg>
          Refresh
        </button>
      </div>

      <div className="glass-card rounded-xl p-4 space-y-3">
        <div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-6">
          <label className="space-y-1">
            <span className="block text-[10px] uppercase tracking-wide" style={{ color: 'var(--ks-muted)' }}>Action</span>
            <select className={fieldClass} value={filters.action} onChange={(e) => setFilter('action', e.target.value)}>
              <option value="">All actions</option>
              {actions.map((value) => <option key={value} value={value}>{actionLabel(value)}</option>)}
            </select>
          </label>
          <label className="space-y-1">
            <span className="block text-[10px] uppercase tracking-wide" style={{ color: 'var(--ks-muted)' }}>Actor</span>
            <select className={fieldClass} value={filters.actor} onChange={(e) => setFilter('actor', e.target.value)}>
              <option value="">All actors</option>
              {actors.map((value) => <option key={value} value={value}>{value}</option>)}
            </select>
          </label>
          <label className="space-y-1">
            <span className="block text-[10px] uppercase tracking-wide" style={{ color: 'var(--ks-muted)' }}>Source</span>
            <select className={fieldClass} value={filters.source} onChange={(e) => setFilter('source', e.target.value)}>
              <option value="">All sources</option>
              {sources.map((value) => <option key={value} value={value}>{SOURCE_META[value]?.label ?? value}</option>)}
            </select>
          </label>
          <label className="space-y-1">
            <span className="block text-[10px] uppercase tracking-wide" style={{ color: 'var(--ks-muted)' }}>From</span>
            <input type="date" className={fieldClass} value={filters.from} onChange={(e) => setFilter('from', e.target.value)} />
          </label>
          <label className="space-y-1">
            <span className="block text-[10px] uppercase tracking-wide" style={{ color: 'var(--ks-muted)' }}>To</span>
            <input type="date" className={fieldClass} value={filters.to} onChange={(e) => setFilter('to', e.target.value)} />
          </label>
          {canViewMetadata ? (
            <label className="space-y-1">
              <span className="block text-[10px] uppercase tracking-wide" style={{ color: 'var(--ks-muted)' }}>IP address</span>
              <div className="flex gap-1">
                <input
                  type="text"
                  inputMode="numeric"
                  placeholder="10.0.0.5"
                  className={fieldClass}
                  value={ipDraft}
                  onChange={(e) => setIpDraft(e.target.value.trim())}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter') setFilter('ip', ipDraft);
                  }}
                />
                <button
                  type="button"
                  onClick={() => setFilter('ip', ipDraft)}
                  className="shrink-0 rounded-lg border border-white/10 bg-white/5 px-2 text-[11px] hover:border-white/25"
                  style={{ color: 'var(--ks-text-body)' }}
                >
                  Apply
                </button>
              </div>
            </label>
          ) : (
            <div className="flex items-end">
              <p className="text-[10px] leading-tight" style={{ color: 'var(--ks-muted)' }}>
                IP, user-agent and structured metadata require AUDIT_VIEW_METADATA.
              </p>
            </div>
          )}
        </div>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="text-[11px] tabular-nums" style={{ color: 'var(--ks-muted)' }}>
            {page ? `Showing ${rows.length} of ${page.total}` : 'Loading…'}
            {hasFilters ? ' (filtered)' : ''}
          </span>
          {hasFilters && (
            <button
              type="button"
              onClick={clearFilters}
              className="text-[11px] underline underline-offset-2"
              style={{ color: 'var(--ks-info)' }}
            >
              Clear filters
            </button>
          )}
        </div>
      </div>

      <div className="glass-card rounded-xl p-4">
        {loading ? (
          <div className="space-y-2 animate-pulse" aria-hidden="true">
            {[0, 1, 2, 3].map((i) => <div key={i} className="h-11 rounded bg-neutral-800" />)}
          </div>
        ) : error ? (
          <div className="space-y-2">
            <p className="text-[13px]" style={{ color: 'var(--ks-bad)' }}>{error}</p>
            <button type="button" onClick={() => setReloadKey((n) => n + 1)} className="text-xs underline" style={{ color: 'var(--ks-info)' }}>
              Try again
            </button>
          </div>
        ) : rows.length === 0 ? (
          <div className="py-8 text-center space-y-2">
            <p className="text-[13px]" style={{ color: 'var(--ks-text-body)' }}>
              {hasFilters ? 'No events match these filters.' : 'No recorded events for this instance yet.'}
            </p>
            {hasFilters && (
              <button type="button" onClick={clearFilters} className="text-xs underline" style={{ color: 'var(--ks-info)' }}>
                Clear filters
              </button>
            )}
          </div>
        ) : (
          <>
            <ul className="max-h-[65vh] overflow-y-auto divide-y divide-white/5">
              {rows.map((event: InstanceAuditRow) => {
                const isOpen = expanded === event.id;
                const source = SOURCE_META[event.source ?? ''] ?? {
                  label: event.source || 'Unknown',
                  color: 'var(--ks-muted)',
                };
                return (
                  <li key={event.id} className="py-1">
                    <button
                      type="button"
                      onClick={() => setExpanded(isOpen ? null : event.id)}
                      aria-expanded={isOpen}
                      className="w-full text-left py-2 rounded-lg px-1 hover:bg-white/[0.03] transition-colors"
                    >
                      <div className="flex items-start justify-between gap-3">
                        <div className="flex items-center gap-2 min-w-0">
                          {actionIcon(event.action)}
                          <span className="font-medium text-sm truncate" style={{ color: 'var(--ks-text-heading)' }}>
                            {actionLabel(event.action)}
                          </span>
                          <span
                            className="shrink-0 px-1.5 py-0.5 rounded text-[9px] font-medium uppercase tracking-wide"
                            style={{
                              color: source.color,
                              background: `color-mix(in srgb, ${source.color} 12%, transparent)`,
                              border: `1px solid color-mix(in srgb, ${source.color} 42%, transparent)`,
                            }}
                          >
                            {source.label}
                          </span>
                        </div>
                        <span className="shrink-0 text-[10px] tabular-nums" style={{ color: 'var(--ks-muted)' }}>
                          {fmtDate(event.created_at)}
                        </span>
                      </div>
                      <div className="flex items-end justify-between gap-3 mt-1.5">
                        <p className="text-xs break-words flex-1" style={{ color: 'var(--ks-text-body)', opacity: 0.72 }}>
                          {event.detail || '—'}
                        </p>
                        {event.actor && event.actor !== 'system' && (
                          <span
                            className="shrink-0 px-2 py-0.5 rounded text-[10px] font-medium"
                            style={{
                              background: 'color-mix(in srgb, var(--ks-info) 15%, transparent)',
                              color: 'var(--ks-info)',
                              border: '1px solid color-mix(in srgb, var(--ks-info) 50%, transparent)',
                            }}
                          >
                            {event.actor}
                          </span>
                        )}
                      </div>
                    </button>
                    {isOpen && (
                      <div
                        className="mx-1 mb-2 rounded-lg border border-white/10 bg-black/20 p-3 text-[11px] space-y-2"
                        style={{ color: 'var(--ks-text-body)' }}
                      >
                        <div className="grid gap-2 sm:grid-cols-2">
                          <div><span style={{ color: 'var(--ks-muted)' }}>Actor: </span>{event.actor || 'system'}</div>
                          <div><span style={{ color: 'var(--ks-muted)' }}>Source: </span>{source.label}</div>
                          <div><span style={{ color: 'var(--ks-muted)' }}>Action: </span><code>{event.action}</code></div>
                          <div><span style={{ color: 'var(--ks-muted)' }}>Row: </span>#{event.id}</div>
                          {canViewMetadata && (
                            <>
                              <div><span style={{ color: 'var(--ks-muted)' }}>IP: </span>{event.ip_address || '—'}</div>
                              <div className="truncate" title={event.user_agent}><span style={{ color: 'var(--ks-muted)' }}>User-Agent: </span>{event.user_agent || '—'}</div>
                            </>
                          )}
                        </div>
                        {canViewMetadata ? (
                          event.metadata && Object.keys(event.metadata).length > 0 ? (
                            <div>
                              <div className="mb-1" style={{ color: 'var(--ks-muted)' }}>Metadata</div>
                              <pre className="max-h-48 overflow-auto rounded bg-black/30 p-2 text-[10px] whitespace-pre-wrap break-all">
                                {JSON.stringify(event.metadata, null, 2)}
                              </pre>
                            </div>
                          ) : null
                        ) : (
                          <p style={{ color: 'var(--ks-muted)' }}>
                            IP, user-agent and structured metadata are hidden for your role.
                          </p>
                        )}
                      </div>
                    )}
                  </li>
                );
              })}
            </ul>
            <div className="mt-3 flex items-center justify-between gap-2 border-t border-white/5 pt-3">
              <button
                type="button"
                onClick={() => setCursorIndex((i) => Math.max(0, i - 1))}
                disabled={cursorIndex === 0 || refreshing}
                className="rounded-lg border border-white/10 bg-white/5 px-3 py-1.5 text-xs hover:border-white/25 disabled:opacity-40"
                style={{ color: 'var(--ks-text-body)' }}
              >
                Previous
              </button>
              <span className="text-[11px] tabular-nums" style={{ color: 'var(--ks-muted)' }}>
                Page {cursorIndex + 1}
              </span>
              <button
                type="button"
                onClick={() => {
                  if (!page?.next_cursor) return;
                  setCursorStack((prev) => [...prev.slice(0, cursorIndex + 1), page.next_cursor]);
                  setCursorIndex((i) => i + 1);
                }}
                disabled={!page?.has_more || refreshing}
                className="rounded-lg border border-white/10 bg-white/5 px-3 py-1.5 text-xs hover:border-white/25 disabled:opacity-40"
                style={{ color: 'var(--ks-text-body)' }}
              >
                Next
              </button>
            </div>
          </>
        )}
      </div>
    </div>
  );
};

export default InstanceActivityTab;
