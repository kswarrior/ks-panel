import React, { useEffect, useMemo, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import GlassCard from '@/shared/components/ui/Card';
import GlassModal from '@/shared/components/ui/Modal';
import SearchDropdown from '@/shared/components/ui/SearchDropdown';
import { PageActionsPill, PILL_TAB_STYLE } from '@/shared/components/ui/PageActionsPill';
import { useConfirm } from '@/shared/stores/confirmStore';
import { formatCardDate } from '@/shared/utils/cardDate';
import ListCount from '@/shared/components/ui/ListCount';
import {
  fetchFrontendPackages,
  installFrontendPackageFromUrl,
  uploadFrontendPackage,
  activateFrontendPackage,
  deactivateFrontendPackage,
  removeFrontendPackage,
  type FrontendPackage,
} from '@/features/settings/api/frontendPackages';

const FrontendPackages: React.FC = () => {
  const navigate = useNavigate();
  const confirm = useConfirm();
  const [packages, setPackages] = useState<FrontendPackage[]>([]);
  const [activeId, setActiveId] = useState<string>('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');

  // Install modal state
  const [installOpen, setInstallOpen] = useState(false);
  const [installTab, setInstallTab] = useState<'file' | 'url'>('file');
  const [uploadFile, setUploadFile] = useState<File | null>(null);
  const [uploadError, setUploadError] = useState('');
  const [uploading, setUploading] = useState(false);
  const [urlInput, setUrlInput] = useState('');
  const [urlError, setUrlError] = useState('');
  const [urlBusy, setUrlBusy] = useState(false);

  // Filter state
  const [search, setSearch] = useState('');

  const loadPackages = async () => {
    setLoading(true);
    setError('');
    try {
      const data = await fetchFrontendPackages();
      setPackages(data.packages);
      setActiveId(data.active_id);
    } catch (e: any) {
      setError(e?.response?.data || 'Failed to load frontend packages');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadPackages();
  }, []);

  const filteredPackages = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return packages;
    return packages.filter((p) =>
      p.name.toLowerCase().includes(q) ||
      p.description.toLowerCase().includes(q) ||
      p.version.toLowerCase().includes(q)
    );
  }, [packages, search]);

  const handleActivate = async (id: string) => {
    setError('');
    setSuccess('');
    try {
      await activateFrontendPackage(id);
      setSuccess('Frontend activated. Refresh the page to see changes.');
      await loadPackages();
    } catch (e: any) {
      setError(e?.response?.data || 'Failed to activate frontend');
    }
  };

  const handleDeactivate = async () => {
    if (!(await confirm({ title: 'Use default frontend', message: 'Switch back to the embedded default frontend?', tone: 'warning', confirmLabel: 'Switch' }))) return;
    setError('');
    setSuccess('');
    try {
      await deactivateFrontendPackage();
      setSuccess('Switched to embedded default frontend. Refresh the page to see changes.');
      await loadPackages();
    } catch (e: any) {
      setError(e?.response?.data || 'Failed to switch frontend');
    }
  };

  const handleRemove = async (id: string, name: string) => {
    if (!(await confirm({ title: 'Remove frontend', message: `Remove frontend package "${name}"? This cannot be undone.`, tone: 'danger', confirmLabel: 'Remove' }))) return;
    setError('');
    setSuccess('');
    try {
      await removeFrontendPackage(id);
      setSuccess('Frontend package removed.');
      await loadPackages();
    } catch (e: any) {
      setError(e?.response?.data || 'Failed to remove frontend package');
    }
  };

  const onPickUpload = (file: File) => {
    setUploadFile(file);
    setUploadError('');
    if (!file.name.toLowerCase().endsWith('.zip')) {
      setUploadError('File must be a .zip archive');
      setUploadFile(null);
    }
  };

  const doUpload = async () => {
    if (!uploadFile) { setUploadError('Choose a .zip file first.'); return; }
    setUploading(true);
    setUploadError('');
    try {
      await uploadFrontendPackage(uploadFile);
      setInstallOpen(false);
      setUploadFile(null);
      setSuccess('Frontend package installed.');
      await loadPackages();
    } catch (e: any) {
      setUploadError(e?.response?.data || 'Upload failed');
    } finally {
      setUploading(false);
    }
  };

  const doUrlInstall = async () => {
    if (!urlInput.trim()) { setUrlError('Enter a ZIP download URL.'); return; }
    setUrlBusy(true);
    setUrlError('');
    try {
      await installFrontendPackageFromUrl(urlInput.trim());
      setInstallOpen(false);
      setUrlInput('');
      setSuccess('Frontend package installed from URL.');
      await loadPackages();
    } catch (e: any) {
      setUrlError(e?.response?.data || 'Install failed');
    } finally {
      setUrlBusy(false);
    }
  };

  const openInstall = () => {
    setInstallOpen(true);
    setInstallTab('file');
    setUploadFile(null);
    setUploadError('');
    setUrlInput('');
    setUrlError('');
  };

  const formatBytes = (bytes: number): string => {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / 1024 / 1024).toFixed(2)} MB`;
  };

  return (
    <div>
      {/* Fixed top-right pill */}
      <PageActionsPill>
        <SearchDropdown
          value={search}
          onChange={setSearch}
          placeholder="Search name, description, version…"
          ariaLabel="Search frontend packages"
          buttonClassName="ks-tab inline-flex items-center justify-center"
          buttonStyle={PILL_TAB_STYLE}
        />
        <button
          onClick={openInstall}
          aria-label="Install Frontend Package"
          className="ks-tab inline-flex items-center justify-center"
          style={PILL_TAB_STYLE}
          title="Install Frontend Package"
        >
          <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4">
            <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
            <polyline points="7 10 12 15 17 10" />
            <line x1="12" y1="15" x2="12" y2="3" />
          </svg>
        </button>
      </PageActionsPill>

      <div className="flex items-center justify-between mb-3">
        <ListCount shown={filteredPackages.length} total={packages.length} label="package" />
      </div>

      {loading ? (
        <div className="space-y-3">
          {[1, 2, 3].map((i) => <div key={i} className="animate-pulse"><div className="h-24 bg-white/5 rounded-xl" /></div>)}
        </div>
      ) : filteredPackages.length === 0 ? (
        <GlassCard className="text-center py-12">
          <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" className="w-12 h-12 mx-auto text-gray-500 mb-3">
            <rect x="3" y="3" width="18" height="18" rx="2" />
            <path d="M3 9h18" />
            <path d="M3 15h18" />
          </svg>
          <h3 className="text-lg font-medium text-white mb-1">No frontend packages installed</h3>
          <p className="text-gray-400 mb-4">Install a custom frontend package (ZIP) to replace the embedded default frontend.</p>
          <button onClick={openInstall} className="ks-primary-btn inline-flex items-center gap-2 px-4 py-2 rounded">
            <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" /><polyline points="7 10 12 15 17 10" /><line x1="12" y1="15" x2="12" y2="3" /></svg>
            Install Package
          </button>
        </GlassCard>
      ) : (
        <div className="space-y-3">
          {filteredPackages.map((pkg) => (
            <article key={pkg.id} className="ks-card glass-card rounded-xl flex flex-col gap-3 transition-colors">
              <div className="flex items-start gap-4 p-4">
                <div className="w-12 h-12 rounded-xl bg-white/5 flex items-center justify-center shrink-0">
                  <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" className="w-6 h-6 text-white">
                    <rect x="3" y="3" width="18" height="18" rx="2" />
                    <path d="M3 9h18" />
                    <path d="M3 15h18" />
                  </svg>
                </div>
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2">
                    <h3 className="text-sm font-semibold truncate text-white">{pkg.name}</h3>
                    {pkg.active && <span className="px-2 py-0.5 text-[10px] bg-emerald-500/20 text-emerald-300 border border-emerald-500/30 rounded-full">Active</span>}
                    {pkg.id === activeId && !pkg.active && <span className="px-2 py-0.5 text-[10px] bg-amber-500/20 text-amber-300 border border-amber-500/30 rounded-full">Selected</span>}
                  </div>
                  <p className="text-[11px] truncate mt-0.5 font-mono text-gray-400">{pkg.id}{pkg.version ? ` · v${pkg.version}` : ''}</p>
                  {pkg.description && <p className="text-[11px] truncate mt-1 text-gray-500">{pkg.description}</p>}
                </div>
                <div className="flex items-center gap-2 shrink-0">
                  <div className="text-right text-[11px] text-gray-500 hidden sm:block">
                    <div>{formatBytes(pkg.size_bytes)}</div>
                    <div>{pkg.file_count.toLocaleString()} files</div>
                  </div>
                  <div className="flex items-center gap-1">
                    {!pkg.active && (
                      <button
                        onClick={() => handleActivate(pkg.id)}
                        disabled={loading}
                        className="ks-btn-sm px-3 py-1.5 rounded text-xs bg-emerald-500/20 text-emerald-300 border border-emerald-500/30 hover:bg-emerald-500/30 disabled:opacity-50"
                      >
                        Activate
                      </button>
                    )}
                    {pkg.active && (
                      <span className="ks-btn-sm px-3 py-1.5 rounded text-xs bg-white/10 text-white/60">Active</span>
                    )}
                    {!pkg.active && pkg.id !== activeId && (
                      <button
                        onClick={() => handleRemove(pkg.id, pkg.name)}
                        disabled={loading}
                        className="ks-btn-sm px-3 py-1.5 rounded text-xs bg-red-500/20 text-red-300 border border-red-500/30 hover:bg-red-500/30 disabled:opacity-50"
                      >
                        Remove
                      </button>
                    )}
                  </div>
                </div>
              </div>
              <div className="border-t px-4 py-2 text-[11px] text-gray-500" style={{ borderColor: 'var(--ks-card-border)' }}>
                <span>Installed {formatCardDate(pkg.installed_at)}</span>
                {pkg.installer_name && <span className="mx-2">· by {pkg.installer_name}</span>}
              </div>
            </article>
          ))}
        </div>
      )}

      {/* Default frontend section */}
      <GlassCard className="mt-4 p-4">
        <div className="flex items-center justify-between">
          <div>
            <h3 className="text-sm font-medium text-white">Embedded Default Frontend</h3>
            <p className="text-xs text-gray-400 mt-0.5">The built-in React frontend that ships with KS Panel. Always available as a fallback.</p>
          </div>
          {activeId === '' ? (
            <span className="px-3 py-1 text-xs bg-emerald-500/20 text-emerald-300 border border-emerald-500/30 rounded-full">Active (Default)</span>
          ) : (
            <button
              onClick={handleDeactivate}
              disabled={loading}
              className="ks-btn-sm px-3 py-1.5 rounded text-xs bg-white/5 text-white border border-white/10 hover:bg-white/10 disabled:opacity-50"
            >
              Switch to Default
            </button>
          )}
        </div>
      </GlassCard>

      {error && <p className="mt-3 text-sm text-red-400">{error}</p>}
      {success && <p className="mt-3 text-sm text-green-400">{success}</p>}

      {/* ---- Install Frontend modal ---- */}
      <GlassModal
        open={installOpen}
        onClose={() => setInstallOpen(false)}
        title="Install Frontend Package"
        maxWidth="max-w-lg"
        footer={
          installTab === 'file' ? (
            <>
              <button onClick={() => setInstallOpen(false)} className="ks-btn-cancel ks-btn-ghost">Cancel</button>
              <button onClick={doUpload} disabled={uploading || !uploadFile} className="ks-btn-form ks-btn-primary">
                {uploading ? 'Installing…' : 'Install'}
              </button>
            </>
          ) : (
            <>
              <button onClick={() => setInstallOpen(false)} className="ks-btn-cancel ks-btn-ghost">Cancel</button>
              <button onClick={doUrlInstall} disabled={urlBusy || !urlInput.trim()} className="ks-btn-form ks-btn-primary">
                {urlBusy ? 'Installing…' : 'Install from URL'}
              </button>
            </>
          )
        }
      >
        {/* Tab switcher */}
        <div className="flex gap-1 mb-3 bg-black/30 border border-white/10 rounded-md p-1">
          <button
            onClick={() => setInstallTab('file')}
            className={`ks-tab flex-1 px-3 py-1.5 rounded text-sm flex items-center justify-center gap-1.5 ${installTab === 'file' ? 'ks-tab-active' : ''}`}
          >
            <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4">
              <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
              <polyline points="17 8 12 3 7 8" />
              <line x1="12" y1="3" x2="12" y2="15" />
            </svg>
            Upload ZIP
          </button>
          <button
            onClick={() => setInstallTab('url')}
            className={`ks-tab flex-1 px-3 py-1.5 rounded text-sm flex items-center justify-center gap-1.5 ${installTab === 'url' ? 'ks-tab-active' : ''}`}
          >
            <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4">
              <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
              <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
            </svg>
            From URL
          </button>
        </div>

        {installTab === 'file' && (
          <>
            <p className="text-xs text-gray-400 mb-3">
              Choose a frontend package ZIP file. The package must contain a complete React SPA
              with an <code className="text-gray-300">index.html</code> at its root (or in a single top-level folder).
              Maximum size: 100 MiB extracted.
            </p>
            <label className="block">
              <span className="text-xs text-gray-400">Package ZIP</span>
              <input
                type="file"
                accept=".zip,application/zip"
                onChange={(e) => { const f = e.target.files?.[0] || null; if (f) onPickUpload(f); }}
                className="block w-full mt-1 text-sm text-gray-300 file:mr-3 file:px-3 file:py-1.5 file:rounded file:border-0 file:bg-white file:text-black file:text-sm hover:file:bg-gray-200"
              />
            </label>
            {uploadFile && (
              <GlassCard className="mt-3 text-xs">
                <p className="text-gray-300 font-medium">{uploadFile.name}</p>
                <p className="text-gray-500">{(uploadFile.size / 1024 / 1024).toFixed(2)} MB</p>
              </GlassCard>
            )}
            {uploadError && <p className="mt-2 text-red-400 text-xs">{uploadError}</p>}
          </>
        )}

        {installTab === 'url' && (
          <>
            <p className="text-xs text-gray-400 mb-3">
              Enter a direct download URL for a frontend package ZIP. The panel fetches it
              <span className="text-emerald-300">server-side</span> (SSRF-guarded — only public hosts,
              DNS-pinned, size + time capped), validates the archive, and installs it.
            </p>
            <label className="block">
              <span className="text-xs text-gray-400">ZIP Download URL</span>
              <input
                value={urlInput}
                onChange={(e) => setUrlInput(e.target.value)}
                placeholder="https://example.com/frontend-package.zip"
                className="block w-full mt-1 bg-black/30 border border-white/10 rounded-md text-sm text-white px-3 py-1.5 font-mono focus:outline-none focus:border-white/40"
              />
            </label>
            <p className="mt-1.5 text-[11px] text-gray-500">
              The ZIP must contain an <code className="text-gray-300">index.html</code>. Maximum download size: 100 MiB.
            </p>
            {urlError && <p className="mt-2 text-red-400 text-xs">{urlError}</p>}
          </>
        )}
      </GlassModal>
    </div>
  );
};

export default FrontendPackages;