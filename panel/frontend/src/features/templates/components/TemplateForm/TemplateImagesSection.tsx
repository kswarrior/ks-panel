import React, { useEffect, useRef, useState } from 'react';
import { glassFieldClass } from '@/shared/components/ui/Field';
import type { TemplateImage } from '@/features/templates/types/templateForm';

export interface ImagesSectionProps {
  images: TemplateImage[];
  onImageUpdate: (i: number, patch: Partial<TemplateImage>) => void;
  onImageAdd: () => void;
  onImageDelete: (i: number) => void;
  onImageDefault: (i: number) => void;
  sectionCls: string;
  labelCls: string;
  monoCls: string;
  addBtn: string;
}

export const TemplateImagesSection: React.FC<ImagesSectionProps> = ({
  images,
  onImageUpdate,
  onImageAdd,
  onImageDelete,
  onImageDefault,
  sectionCls,
  labelCls,
  monoCls,
  addBtn,
}) => {
  const [editingIdx, setEditingIdx] = useState<number | null>(null);
  // Open the freshly added runtime row straight away — a collapsed empty
  // "unnamed" card would hide the required Name / Image fields.
  const prevCount = useRef(images.length);
  useEffect(() => {
    if (images.length > prevCount.current) setEditingIdx(images.length - 1);
    prevCount.current = images.length;
  }, [images.length]);

  return (
    <div className={sectionCls}>
      <div className="flex items-center justify-between mb-1">
        <label className={labelCls}>
          Additional runtimes · multi-image ({images.length})
        </label>
        <button type="button" onClick={onImageAdd} className={addBtn} aria-label="Add runtime">
          <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4"><line x1="12" y1="5" x2="12" y2="19"/><line x1="5" y1="12" x2="19" y2="12"/></svg>
        </button>
      </div>
      <p className="text-[11px] text-gray-500 mb-2">
        Named runtimes the operator picks at deploy time (e.g. Java 21 vs Java 17). At
        least one runtime is required; the ★ row is the default when set. Per-image env
        differences live on the Env Variables tab (per-var image selector + auto-set).
      </p>
      {images.length === 0 && (
        <p className="text-xs text-gray-500 border border-dashed border-white/10 rounded-md px-3 py-2">
          At least one runtime is required in multi-image mode. Add a runtime below to offer a choice.
        </p>
      )}
      <div className="space-y-3">
        {images.map((r, i) => {
          const isEditing = editingIdx === i;
          const defaultBadge = r.is_default ? (
            <span className="text-[10px] uppercase tracking-wide border px-1.5 py-0.5 rounded bg-amber-900/30 text-amber-300 border-amber-700/40">default</span>
          ) : null;
          return (
            <div key={i} className="ks-card ks-form-card ks-row-card rounded-md overflow-hidden">
              <div className="p-3 flex items-center gap-3 flex-wrap">
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="text-sm font-semibold text-white truncate">{r.name || 'unnamed'}</span>
                    {defaultBadge}
                    <span className="text-[11px] text-gray-500 font-mono truncate max-w-xs ml-1">{r.image}</span>
                  </div>
                </div>
                <div className="flex items-center gap-1 shrink-0">
                  <button
                    type="button"
                    title={r.is_default ? 'Default runtime' : 'Make default runtime'}
                    aria-pressed={r.is_default}
                    onClick={() => onImageDefault(i)}
                    className={`p-2 rounded transition ${
                      r.is_default
                        ? 'text-amber-400 hover:bg-amber-500/10'
                        : 'text-gray-500 hover:bg-white/5 hover:text-amber-400'
                    }`}
                  >
                    <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" className="w-4 h-4"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2" /></svg>
                  </button>
                  <button
                    type="button"
                    onClick={() => onImageDelete(i)}
                    disabled={images.length <= 1}
                    title={images.length <= 1 ? 'At least one runtime is required' : 'Remove runtime'}
                    className="p-2 rounded hover:bg-white/5 text-red-400 hover:text-red-300 disabled:opacity-30 disabled:cursor-not-allowed disabled:hover:bg-transparent"
                    aria-label="Remove"
                  >
                    <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" className="w-4 h-4"><polyline points="3 6 5 6 21 6" /><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" /></svg>
                  </button>
                  <button type="button" onClick={() => setEditingIdx(isEditing ? null : i)} className="p-2 rounded hover:bg-white/5 text-gray-400 hover:text-white" aria-label="Options">
                    <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" className="w-4 h-4"><polyline points="6 9 12 15 18 9" /></svg>
                  </button>
                </div>
              </div>
              {isEditing && (
                <div className="px-3 pb-3 pt-1 ks-row-card-body space-y-2">
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                    <div>
                      <label className={labelCls}>Name</label>
                      <input
                        value={r.name}
                        onChange={(e) => onImageUpdate(i, { name: e.target.value })}
                        placeholder="e.g. Java 21"
                        className={glassFieldClass}
                      />
                    </div>
                    <div>
                      <label className={labelCls}>Image</label>
                      <input
                        value={r.image}
                        onChange={(e) => onImageUpdate(i, { image: e.target.value })}
                        placeholder="e.g. eclipse-temurin:21-jre or {{BASE_IMAGE}}"
                        className={monoCls}
                      />
                    </div>
                  </div>
                  <div>
                    <label className={labelCls}>Description (optional)</label>
                    <input
                      value={r.description}
                      onChange={(e) => onImageUpdate(i, { description: e.target.value })}
                      placeholder="Eclipse Temurin 21 JRE (LTS)"
                      className={glassFieldClass}
                    />
                  </div>
                </div>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
};