import client from '@/shared/api/client';
import type {
  Mod,
  ModUpsertPayload,
  ModActivateConflict,
  SlotRegistryResponse,
  ModEngineDiagnostics,
  ModEngineToggleResponse,
  ModSample,
  ModLogEntry,
  ModSettingsResponse,
  ModStatusResponse,
  ModHistoryEntry,
} from '@/shared/types/mod';

// Admin Mods API — operates on the /api/mods collection, gated by
// MANAGE_MODS on the backend (requirePermission middleware). The session is
// carried by the HttpOnly cookie, so no extra headers.
//
// Mods install INACTIVE; activation only succeeds after the admin explicitly
// approves every requested capability (setModGrants), so the grant + activate
// cycle is always admin-driven.

// extractApiErrorMessage normalises an axios error's response body into a
// human-readable string. The backend handlers in this package return a MIX of
// plain-text bodies (via http.Error) and small JSON envelopes (via
// writeJSONStatus writing {"error": "..."} / {"message": "..."}). Without
// normalising, the JSON envelopes would render in the UI as the literal
// string "[object Object]" (caught once on the URL-install error path where
// the 502 fallback uses a JSON envelope). The union here covers both shapes
// so callers can keep the simple `setError(extractApiErrorMessage(e, "…"))`
// pattern regardless of which handler produced the refusal.
export function extractApiErrorMessage(e: any, fallback: string): string {
  const data = e?.response?.data;
  if (typeof data === 'string' && data.trim()) return data;
  if (data && typeof data === 'object') {
    const msg = data.error ?? data.message ?? data.detail;
    if (typeof msg === 'string' && msg.trim()) return msg;
    // Last resort: surface the JSON so the admin can paste it into a bug
    // report rather than seeing "[object Object]".
    try {
      const json = JSON.stringify(data);
      if (json && json !== '{}') return json;
    } catch {
      /* fall through */
    }
  }
  if (typeof e?.message === 'string' && e.message.trim()) return e.message;
  return fallback;
}

// GrantDecision is one (capability -> approved) decision the admin sends when
// approving. capability must be one the mod actually requested; the backend
// skips unknown caps (an empty list means "deny all / leave pending").
export interface GrantDecision {
  capability: string;
  granted: boolean;
}

export async function listMods(): Promise<Mod[]> {
  const res = await client.get<Mod[]>('/api/mods/');
  return res.data;
}

export async function getMod(id: number): Promise<Mod> {
  const res = await client.get<Mod>(`/api/mods/${id}`);
  return res.data;
}

// Derived lifecycle state (M-lifecycle): running / ready / pending / blocked /
// incompatible / error, plus the evidence behind it. Fetched on demand so the
// list endpoint stays cheap.
export async function getModStatus(id: number): Promise<ModStatusResponse> {
  const res = await client.get<ModStatusResponse>(`/api/mods/${id}/status`);
  return res.data;
}

// Install / upgrade / rollback audit trail, newest first.
export async function getModHistory(id: number, limit = 50): Promise<ModHistoryEntry[]> {
  const res = await client.get<ModHistoryEntry[]>(`/api/mods/${id}/history`, {
    params: { limit },
  });
  return res.data;
}

// Upload a .kspm package (zip archive with manifest.json at its root plus the
// files its entrypoints reference). Multipart keeps the SPA from base64-ing
// the zip; the server validates and extracts it into the configured storage
// root, then installs the mod inactive with every grant pending.
export async function uploadModPackage(
  packageFile: File,
  source: 'file' | 'studio' = 'file',
): Promise<Mod> {
  const form = new FormData();
  form.append('package', packageFile);
  const res = await client.post<Mod>('/api/mods/', form, {
    headers: { 'Content-Type': 'multipart/form-data', 'X-KS-Source': source },
    responseType: 'json',
  });
  return res.data;
}

// Upgrade an installed mod by uploading a replacement .kspm package. The
// backend snapshots the current install, validates the new package, keeps the
// slug, diffs the permission request set and refuses while the mod is active.
export async function upgradeModPackage(
  id: number,
  packageFile: File,
  source: 'file' | 'studio' = 'file',
): Promise<Mod> {
  const form = new FormData();
  form.append('package', packageFile);
  const res = await client.post<Mod>(`/api/mods/${id}/upgrade`, form, {
    headers: { 'Content-Type': 'multipart/form-data', 'X-KS-Source': source },
    responseType: 'json',
  });
  return res.data;
}

// Download a mod's .kspm package zip. Returns the blob so the SPA can trigger a
// browser save-as with the mod's slug as the filename. Mods installed from a
// zip serve the original bytes; Studio/URL/JSON mods are synthesised server-side
// from their manifest + spec so every mod is downloadable.
export async function downloadMod(id: number): Promise<Blob> {
  const res = await client.get<Blob>(`/api/mods/${id}/download`, {
    responseType: 'blob',
  });
  return res.data;
}

// Editable fields only: name / version / description / spec. The requested
// permission set is NOT mutable here — re-declaring capabilities is a
// re-upload, otherwise the grant contract would silently change under the
// admin.
export async function updateMod(
  id: number,
  payload: Pick<ModUpsertPayload, 'name' | 'version' | 'description' | 'spec'>,
): Promise<Mod> {
  const res = await client.put<Mod>(`/api/mods/${id}`, payload);
  return res.data;
}

// Install a mod by fetching a .kspm package from a URL. The server-side
// handler SSRF-guards the fetch (public IPs only, DNS-pinned, size/time
// capped), validates the archive, and installs it through the same pipeline
// as a file upload.
export async function installModFromUrl(url: string): Promise<Mod> {
  const res = await client.post<Mod>(
    '/api/mods/url',
    { url },
    { headers: { 'Content-Type': 'application/json' } },
  );
  return res.data;
}

export async function deleteMod(id: number): Promise<void> {
  await client.delete(`/api/mods/${id}`);
}

// Approve / deny each requested capability. The backend stores only
// capabilities the mod actually requested and skips the rest (an empty list
// means "deny all / leave pending"). Activation refuses to flip until every
// requested cap has granted = true.
export async function setModGrants(
  id: number,
  grants: GrantDecision[],
): Promise<void> {
  await client.put(`/api/mods/${id}/grants`, { grants });
}

// Activate a mod. Resolves `void` on success. On a 409 (permissions still
// pending) it resolves the refusal body instead of throwing, so the caller can
// drive the grant modal inline. Any non-409 error still throws.
export async function activateMod(
  id: number,
): Promise<void | ModActivateConflict> {
  try {
    await client.post(`/api/mods/${id}/activate`);
    return;
  } catch (e: any) {
    if (e?.response?.status === 409) {
      return e.response.data as ModActivateConflict;
    }
    throw e;
  }
}

export async function deactivateMod(id: number): Promise<void> {
  await client.post(`/api/mods/${id}/deactivate`);
}

// ---------------------------------------------------------------------------
// Typed settings (GET/PUT /api/mods/{id}/settings) — plan item M8.
// ---------------------------------------------------------------------------

// Fetch the manifest-declared settings schema plus current values. Password
// settings never carry a value — only is_set — so this response is safe to
// hold in component state.
export async function getModSettings(id: number, scope?: string): Promise<ModSettingsResponse> {
  const res = await client.get<ModSettingsResponse>(`/api/mods/${id}/settings`, {
    params: scope && scope !== 'global' ? { scope } : undefined,
  });
  return res.data;
}

// Write settings values (string form for every type). Server-side rules:
// unknown keys and type violations are 400 with no partial writes; an empty
// value clears a non-secret setting and is a no-op for a password.
export async function updateModSettings(
  id: number,
  values: Record<string, string>,
  scope?: string,
): Promise<ModSettingsResponse> {
  const res = await client.put<ModSettingsResponse>(`/api/mods/${id}/settings`, { values }, {
    params: scope && scope !== 'global' ? { scope } : undefined,
  });
  return res.data;
}

// ---------------------------------------------------------------------------
// Mod Engine v2 slot registry.
// ---------------------------------------------------------------------------

// Fetch the union of every active mod's declared UI slots plus the runtime
// mode (noop vs goja). The React <Slot /> component calls this once and caches
// so mounting injection points across the layout costs a single round-trip.
export async function fetchSlots(): Promise<SlotRegistryResponse> {
  const res = await client.get<SlotRegistryResponse>('/api/mods/slots');
  return res.data;
}

// ---------------------------------------------------------------------------
// Installed-package storage settings.
// ---------------------------------------------------------------------------

export interface ModStorageInfo {
  path: string;
  default_path: string;
  mods: number;
  bytes: number;
  writable: boolean;
  is_default: boolean;
}

export interface ModStorageValidation {
  path: string;
  default_path: string;
  valid: boolean;
}

export async function getModStorage(): Promise<ModStorageInfo> {
  const res = await client.get<ModStorageInfo>('/api/mods/storage');
  return res.data;
}

export async function validateModStorage(path: string): Promise<ModStorageValidation> {
  const res = await client.put<ModStorageValidation>('/api/mods/storage', {
    path,
    migrate: false,
    validate_only: true,
  });
  return res.data;
}

export async function setModStorage(path: string, migrate: boolean): Promise<ModStorageInfo> {
  const res = await client.put<ModStorageInfo>('/api/mods/storage', { path, migrate });
  return res.data;
}

// ---------------------------------------------------------------------------
// Mod Engine diagnostics + kill switch.
// ---------------------------------------------------------------------------

// Fetch the engine snapshot: runtime mode (noop/goja), kill-switch state and
// one status row per tracked mod slug.
export async function getEngineStatus(): Promise<ModEngineDiagnostics> {
  const res = await client.get<ModEngineDiagnostics>('/api/mods/engine');
  return res.data;
}

// Flip the panel-wide mod engine kill switch. Disabling stops every running
// runtime immediately; enabling only lifts the gate — mods must be
// re-activated explicitly afterwards.
export async function setEngineEnabled(enabled: boolean): Promise<ModEngineToggleResponse> {
  const res = await client.put<ModEngineToggleResponse>('/api/mods/engine', { enabled });
  return res.data;
}

// Fetch a mod's bounded log ring (ks.log output + engine lifecycle events),
// oldest line first.
export async function getModLogs(id: number): Promise<{ slug: string; state: string; logs: ModLogEntry[] }> {
  const res = await client.get(`/api/mods/${id}/logs`);
  return res.data;
}

// ---------------------------------------------------------------------------
// Built-in sample mods ("test mods").
// ---------------------------------------------------------------------------

export async function listSampleMods(): Promise<ModSample[]> {
  const res = await client.get<ModSample[]>('/api/mods/samples');
  return res.data;
}

// Install a built-in sample as a real mod row through the same validated
// pipeline as a file upload (inactive + pending grants until approved).
export async function installSampleMod(key: string): Promise<Mod> {
  const res = await client.post<Mod>(`/api/mods/samples/${encodeURIComponent(key)}`);
  return res.data;
}
