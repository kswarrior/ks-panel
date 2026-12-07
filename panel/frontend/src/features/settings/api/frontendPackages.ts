import client from '@/shared/api/client';

// Frontend package metadata returned by the API.
export interface FrontendPackage {
  id: string;
  name: string;
  description: string;
  version: string;
  path: string;
  index_html: string;
  size_bytes: number;
  file_count: number;
  installed_by: number | null;
  installer_name: string | null;
  installed_at: string;
  updated_at: string;
  active: boolean;
}

export interface FrontendPackageStoreResponse {
  packages: FrontendPackage[];
  active_id: string;
}

// fetchFrontendPackages returns all installed frontend packages.
export async function fetchFrontendPackages(): Promise<FrontendPackageStoreResponse> {
  const res = await client.get<FrontendPackageStoreResponse>('/api/frontend-packages');
  return res.data;
}

// installFrontendPackageFromUrl downloads and installs a frontend package from a URL.
export async function installFrontendPackageFromUrl(url: string): Promise<FrontendPackage> {
  const res = await client.post<FrontendPackage>('/api/frontend-packages/install-url', { url });
  return res.data;
}

// uploadFrontendPackage uploads a frontend package ZIP file.
export async function uploadFrontendPackage(file: File): Promise<FrontendPackage> {
  const form = new FormData();
  form.append('package', file);
  const res = await client.post<FrontendPackage>('/api/frontend-packages/upload', form, {
    headers: { 'Content-Type': 'multipart/form-data' },
  });
  return res.data;
}

// activateFrontendPackage activates a frontend package by ID.
export async function activateFrontendPackage(id: string): Promise<void> {
  await client.post(`/api/frontend-packages/${encodeURIComponent(id)}/activate`);
}

// deactivateFrontendPackage switches back to the embedded default frontend.
export async function deactivateFrontendPackage(): Promise<void> {
  await client.post('/api/frontend-packages/default');
}

// removeFrontendPackage removes a frontend package.
export async function removeFrontendPackage(id: string): Promise<void> {
  await client.delete(`/api/frontend-packages/${encodeURIComponent(id)}`);
}