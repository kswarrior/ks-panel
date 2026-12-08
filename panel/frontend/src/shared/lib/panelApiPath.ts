// panelApiPath — pure resolver for the sandboxed page SDK's fetchPanel().
//
// A custom page may only speak to the API surface of ITS OWN instance. The
// raw path is checked and then URL-normalised (dot segments, percent-encoded
// dots, backslashes) BEFORE the prefix test, so traversal payloads like
//   /api/instances/1/../2/processes
//   /api/instances/1/%2e%2e/2/processes
// can never reach instance 2. Returns null on anything unsafe; callers must
// fail closed. Kept dependency-free so it can be unit-tested directly.

export const PANEL_API_MAX_PATH_CHARS = 2048;

/**
 * resolvePanelApiPath binds a caller-supplied path to /api/instances/<id>.
 *
 * - '' targets the instance root (needed by saveEnv).
 * - Relative paths must start with a single '/'.
 * - The normalised pathname must equal /api/instances/<id> or live under it.
 * - Protocol-relative URLs, fragments, backslashes, encoded dot/slash
 *   segments, control characters and oversized paths are rejected.
 */
export function resolvePanelApiPath(instanceId: number, rawPath: string): string | null {
  if (!Number.isSafeInteger(instanceId) || instanceId <= 0) return null;
  if (typeof rawPath !== 'string' || rawPath.length > PANEL_API_MAX_PATH_CHARS) return null;
  if (/[\u0000-\u001f\u007f]/.test(rawPath)) return null;
  if (rawPath.includes('#')) return null;

  const prefix = `/api/instances/${instanceId}`;
  if (rawPath === '') return prefix;
  if (!rawPath.startsWith('/') || rawPath.startsWith('//')) return null;

  // Inspect only the pathname: query strings legitimately carry percent-
  // encoded slashes (files?path=%2Fetc%2Fapp.conf), so encoded-separator
  // rejection must not look there.
  const qIdx = rawPath.indexOf('?');
  const rawPathname = qIdx === -1 ? rawPath : rawPath.slice(0, qIdx);

  // Backslashes are URL-normalised to '/' for special schemes; reject them
  // instead of silently rewriting an author-supplied path.
  if (rawPathname.includes('\\')) return null;

  // Encoded dot / slash / backslash segments: never needed in an API route
  // path and the classic traversal bypass. Case-insensitive after decoding
  // the percent triplet is unnecessary — match both cases directly.
  const lowerPathname = rawPathname.toLowerCase();
  if (/%(2e|2f|5c)/.test(lowerPathname)) return null;
  // Literal dot-dot segments are rejected up front; URL normalisation below
  // is the second line of defence.
  if (rawPathname.split('/').some((seg) => seg === '..')) return null;

  let url: URL;
  try {
    url = new URL(rawPathname + (qIdx === -1 ? '' : rawPath.slice(qIdx)), 'https://panel.invalid');
  } catch {
    return null;
  }
  // A path starting with '//' would have been rejected above; this also
  // rejects any scheme/host that slipped through as a relative URL.
  if (url.origin !== 'https://panel.invalid') return null;

  const pathname = url.pathname;
  if (pathname === prefix || pathname.startsWith(prefix + '/')) {
    return pathname + url.search;
  }
  // Auto-bind instance-relative paths ("/processes", "/metrics?…") exactly
  // like the historical fetchPanel did. Anything that already names an API
  // root must resolve to OUR instance — never silently re-root it.
  if (pathname === '/api' || pathname.startsWith('/api/')) return null;
  return prefix + pathname + url.search;
}
