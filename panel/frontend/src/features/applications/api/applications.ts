import client from '@/shared/api/client';
import type {
  Application,
  ApplicationConfigField,
  ApplicationUpsertPayload,
  ApplicationActivateConflict,
  ApplicationPermissionReq,
  ApplicationRun,
  ApplicationRunRequest,
  ApplicationInstallation,
  ApplicationSecret,
  ApplicationSchedule,
  ApplicationScheduleInput,
} from '@/features/applications/types/application';

// Re-export types for convenience
export type {
  Application,
  ApplicationConfigField,
  ApplicationActivateConflict,
  ApplicationPermissionReq,
  ApplicationRun,
  ApplicationRunRequest,
  ApplicationInstallation,
  ApplicationSecret,
  ApplicationSchedule,
  ApplicationScheduleInput,
};

export interface GrantDecision {
  capability: string;
  granted: boolean;
}

// Admin Applications API — operates on /api/applications, gated by
// MANAGE_APPLICATIONS on the backend. Mirrors the mods API exactly.

export async function listApplications(): Promise<Application[]> {
  const res = await client.get<Application[]>('/api/applications/');
  return res.data;
}

export async function getApplication(id: number): Promise<Application> {
  const res = await client.get<Application>(`/api/applications/${id}`);
  return res.data;
}

export async function createApplication(payload: ApplicationUpsertPayload): Promise<Application> {
  const res = await client.post<Application>('/api/applications/', payload);
  return res.data;
}

export async function uploadApplicationFile(
  manifestFile: File,
  specFile?: File,
): Promise<Application> {
  const form = new FormData();
  form.append('manifest', manifestFile);
  if (specFile) form.append('spec', specFile);
  const res = await client.post<Application>('/api/applications/', form, {
    headers: { 'Content-Type': 'multipart/form-data' },
  });
  return res.data;
}

export async function updateApplication(
  id: number,
  payload: Pick<ApplicationUpsertPayload, 'name' | 'category' | 'version' | 'description' | 'icon' | 'color' | 'runtime' | 'entrypoint' | 'config_schema'> &
    Partial<Pick<ApplicationUpsertPayload, 'files'>>,
): Promise<Application> {
  const res = await client.put<Application>(`/api/applications/${id}`, payload);
  return res.data;
}

export async function installApplicationFromUrl(url: string): Promise<Application> {
  const res = await client.post<Application>(
    '/api/applications/url',
    { url },
    { headers: { 'Content-Type': 'application/json' } },
  );
  return res.data;
}

export async function deleteApplication(id: number): Promise<void> {
  await client.delete(`/api/applications/${id}`);
}

export async function restoreApplication(id: number): Promise<Application> {
  const res = await client.post<Application>(`/api/applications/${id}/restore`);
  return res.data;
}

export async function purgeApplication(id: number): Promise<void> {
  await client.delete(`/api/applications/${id}/purge`);
}

export async function setApplicationGrants(
  id: number,
  grants: GrantDecision[],
): Promise<void> {
  await client.put(`/api/applications/${id}/grants`, { grants });
}

export async function activateApplication(
  id: number,
): Promise<void | ApplicationActivateConflict> {
  try {
    await client.post(`/api/applications/${id}/activate`);
    return;
  } catch (e: any) {
    if (e?.response?.status === 409) {
      return e.response.data as ApplicationActivateConflict;
    }
    throw e;
  }
}

export async function deactivateApplication(id: number): Promise<void> {
  await client.post(`/api/applications/${id}/deactivate`);
}

export async function updateApplicationEnv(
  id: number,
  env: Record<string, string>
): Promise<void> {
  await client.post(`/api/applications/${id}/env`, { env });
}

// Executes the application's script once on the chosen target and returns
// the completed run row (status/output/exit_code). Rejects with an Axios
// error whose `.response.data` is the plain-text backend reason. Runs are
// synchronous and may legally take up to timeout_sec (5–1800s), so the 15s
// client default is explicitly lifted for THIS call only (timeout: 0 = no
// client-side abort) — same pattern as switchDatabaseEngine in admin.ts.
const TERMINAL_RUN = new Set(['succeeded', 'failed', 'error', 'cancelled']);

// Executes the application's script once on the chosen target. The backend
// always queues the run and returns 202 until it reaches a terminal state, so
// this helper polls while the durable queue worker executes it. Send
// X-KS-Async to opt out and manage the run yourself.
export async function runApplication(
  id: number,
  req: ApplicationRunRequest,
): Promise<ApplicationRun> {
  const res = await client.post<ApplicationRun>(`/api/applications/${id}/run`, req, {
    timeout: 0,
  });
  let run = res.data;
  if (res.status !== 202 || TERMINAL_RUN.has(run.status)) return run;
  const deadline = Date.now() + Math.max(30, (req.timeout_sec ?? 300) + 30) * 1000;
  while (Date.now() < deadline) {
    await new Promise((r) => setTimeout(r, 750));
    run = await getApplicationRun(run.id);
    if (TERMINAL_RUN.has(run.status)) return run;
  }
  return run;
}

export async function runApplicationAsync(
  id: number,
  req: ApplicationRunRequest,
): Promise<ApplicationRun> {
  const res = await client.post<ApplicationRun>(`/api/applications/${id}/run`, req, {
    headers: { 'X-KS-Async': '1' },
  });
  return res.data;
}

export async function getApplicationRun(runId: number): Promise<ApplicationRun> {
  const res = await client.get<ApplicationRun>(`/api/applications/runs/${runId}`);
  return res.data;
}

export async function cancelApplicationRun(runId: number): Promise<ApplicationRun> {
  const res = await client.post<ApplicationRun>(`/api/applications/runs/${runId}/cancel`);
  return res.data;
}

// Recent run history for one application, newest first.
export async function listApplicationRuns(id: number, limit = 25): Promise<ApplicationRun[]> {
  const res = await client.get<ApplicationRun[]>(`/api/applications/${id}/runs?limit=${limit}`);
  return res.data;
}

// ---- Installations --------------------------------------------------------

export async function listApplicationInstallations(appId?: number): Promise<ApplicationInstallation[]> {
  const path = appId ? `/api/applications/${appId}/installations` : '/api/applications/installations';
  const res = await client.get<ApplicationInstallation[]>(path);
  return res.data;
}

export interface ApplicationInstallationInput {
  name: string;
  node_id: number;
  config?: Record<string, string>;
  auto_restart?: boolean;
  memory_mb?: number;
  pids_limit?: number;
  cpu_shares?: number;
}

export async function createApplicationInstallation(
  appId: number,
  input: ApplicationInstallationInput,
): Promise<ApplicationInstallation> {
  const res = await client.post<ApplicationInstallation>(`/api/applications/${appId}/installations`, input);
  return res.data;
}

export async function updateApplicationInstallation(
  installId: number,
  input: Partial<ApplicationInstallationInput>,
): Promise<ApplicationInstallation> {
  const res = await client.put<ApplicationInstallation>(`/api/applications/installations/${installId}`, input);
  return res.data;
}

export async function deleteApplicationInstallation(installId: number): Promise<void> {
  await client.delete(`/api/applications/installations/${installId}`);
}

export async function startApplicationInstallation(installId: number): Promise<ApplicationInstallation> {
  const res = await client.post<{ installation: ApplicationInstallation }>(
    `/api/applications/installations/${installId}/start`,
  );
  return res.data.installation;
}

export async function stopApplicationInstallation(installId: number): Promise<ApplicationInstallation> {
  const res = await client.post<ApplicationInstallation>(`/api/applications/installations/${installId}/stop`);
  return res.data;
}

export async function getApplicationInstallationStatus(installId: number): Promise<ApplicationInstallation> {
  const res = await client.get<{ installation: ApplicationInstallation }>(
    `/api/applications/installations/${installId}/status`,
  );
  return res.data.installation;
}

export async function getApplicationInstallationLogs(
  installId: number,
  stream: 'stdout' | 'stderr' = 'stdout',
  tail = 65536,
): Promise<{ stream: string; data: string; size: number; truncated: boolean }> {
  const res = await client.get(`/api/applications/installations/${installId}/logs`, {
    params: { stream, tail },
  });
  return res.data;
}

// ---- Schedules ------------------------------------------------------------

export async function listApplicationSchedules(appId: number): Promise<ApplicationSchedule[]> {
  const res = await client.get<ApplicationSchedule[]>(`/api/applications/${appId}/schedules`);
  return res.data;
}

export async function createApplicationSchedule(
  appId: number,
  input: ApplicationScheduleInput,
): Promise<ApplicationSchedule> {
  const res = await client.post<ApplicationSchedule>(`/api/applications/${appId}/schedules`, input);
  return res.data;
}

export async function updateApplicationSchedule(
  scheduleId: number,
  input: ApplicationScheduleInput,
): Promise<ApplicationSchedule> {
  const res = await client.put<ApplicationSchedule>(`/api/applications/schedules/${scheduleId}`, input);
  return res.data;
}

export async function setApplicationScheduleEnabled(
  scheduleId: number,
  enabled: boolean,
): Promise<ApplicationSchedule> {
  const res = await client.post<ApplicationSchedule>(
    `/api/applications/schedules/${scheduleId}/toggle`,
    { enabled },
  );
  return res.data;
}

export async function deleteApplicationSchedule(scheduleId: number): Promise<void> {
  await client.delete(`/api/applications/schedules/${scheduleId}`);
}

// ---- Catalog secrets ------------------------------------------------------

export async function listApplicationSecrets(appId: number): Promise<ApplicationSecret[]> {
  const res = await client.get<ApplicationSecret[]>(`/api/applications/${appId}/secrets`);
  return res.data;
}

export async function setApplicationSecrets(
  appId: number,
  secrets: Record<string, string>,
): Promise<ApplicationSecret[]> {
  const res = await client.put<ApplicationSecret[]>(`/api/applications/${appId}/secrets`, { secrets });
  return res.data;
}

export async function deleteApplicationSecret(appId: number, key: string): Promise<void> {
  await client.delete(`/api/applications/${appId}/secrets/${encodeURIComponent(key)}`);
}
