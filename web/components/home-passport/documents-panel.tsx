"use client";

import { FormEvent, useMemo, useState } from "react";
import { apiError, apiFetch, appURL } from "@/lib/api";
import type { HomeAsset, HomeDocument } from "@/lib/types";

type DocumentsPanelProps = {
  homeownerID: string;
  propertyID: string;
  propertyLabel: string;
  documents: HomeDocument[];
  assets: HomeAsset[];
  onRefresh: () => Promise<void>;
};

const documentTypes = [
  { value: "manual", label: "Owner manual" },
  { value: "warranty", label: "Warranty certificate" },
  { value: "receipt", label: "Purchase receipt" },
  { value: "permit", label: "Permit or approval" },
  { value: "inspection", label: "Inspection report" },
  { value: "other", label: "Other document" },
];

export function DocumentsPanel({
  homeownerID,
  propertyID,
  propertyLabel,
  documents,
  assets,
  onRefresh,
}: DocumentsPanelProps) {
  const [adding, setAdding] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [deletingID, setDeletingID] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const assetNameByID = useMemo(() => new Map(assets.map((asset) => [asset.id, asset.name])), [assets]);
  const basePath = `/api/v1/homeowners/${homeownerID}/properties/${propertyID}/documents`;

  async function handleUpload(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    const file = data.get("file");
    if (!(file instanceof File) || file.size === 0) {
      setError("Choose a PDF or photo up to 10 MB.");
      return;
    }
    if (file.size > 10 * 1024 * 1024) {
      setError("Documents must be 10 MB or smaller.");
      return;
    }
    setUploading(true);
    setError(null);
    try {
      const response = await apiFetch(basePath, {
        method: "POST",
        body: data,
      });
      if (!response.ok) throw new Error(await apiError(response, "Unable to upload this document"));
      form.reset();
      setAdding(false);
      await onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to upload this document");
    } finally {
      setUploading(false);
    }
  }

  async function handleDelete(documentID: string) {
    setDeletingID(documentID);
    setError(null);
    try {
      const response = await apiFetch(`${basePath}/${documentID}`, { method: "DELETE" });
      if (!response.ok) throw new Error(await apiError(response, "Unable to remove this document"));
      await onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to remove this document");
    } finally {
      setDeletingID(null);
    }
  }

  return (
    <div>
      <div className="passport-panel-head">
        <div>
          <h3>Manuals and documents</h3>
          <p>Private files for this property. Contractors and guests cannot access these files.</p>
        </div>
        {!adding ? (
          <button className="secondary-button" type="button" onClick={() => { setError(null); setAdding(true); }}>
            Upload document
          </button>
        ) : null}
      </div>

      {error ? <div className="form-error" role="alert">{error}</div> : null}

      {adding ? (
        <form className="passport-inline-form stack-form" onSubmit={(event) => void handleUpload(event)}>
          <div className="form-row two-columns">
            <label className="field">
              <span>Document title</span>
              <input name="title" placeholder="Heat pump manual, Roof permit, Dishdrawer warranty" maxLength={180} required />
            </label>
            <label className="field">
              <span>Document type</span>
              <select name="doc_type" defaultValue="manual" required>
                {documentTypes.map((type) => (
                  <option key={type.value} value={type.value}>
                    {type.label}
                  </option>
                ))}
              </select>
            </label>
          </div>
          <div className="form-row two-columns">
            <label className="field">
              <span>Linked system or appliance <em>Optional</em></span>
              <select name="asset_id" defaultValue="">
                <option value="">General property document</option>
                {assets.map((asset) => (
                  <option key={asset.id} value={asset.id}>
                    {asset.name}
                  </option>
                ))}
              </select>
            </label>
            <label className="field file-picker">
              <span>File (PDF or photo, up to 10 MB)</span>
              <input name="file" type="file" accept="application/pdf,image/jpeg,image/png,image/webp,image/heic" required />
            </label>
          </div>
          <div className="inline-actions">
            <button className="primary-button" type="submit" disabled={uploading}>
              {uploading ? "Uploading..." : "Save document"}
            </button>
            <button className="text-button" type="button" onClick={() => { setAdding(false); setError(null); }}>
              Cancel
            </button>
          </div>
        </form>
      ) : null}

      {documents.length === 0 ? (
        <div className="compact-empty">
          <strong>No manuals or documents uploaded</strong>
          <p>Store appliance manuals, warranty certificates, permits, and inspection PDFs privately here.</p>
        </div>
      ) : (
        <div className="passport-list">
          {documents.map((doc) => {
            const linkedAsset = doc.asset_id ? assetNameByID.get(doc.asset_id) : undefined;
            const downloadHref = doc.content_path ? `${appURL}${doc.content_path}` : `${appURL}${basePath}/${doc.id}/file`;
            return (
              <article className="passport-row" key={doc.id}>
                <div className="passport-row-main">
                  <strong>{doc.title}</strong>
                  <div className="passport-meta">
                    <span>{humanizeDocType(doc.doc_type)}</span>
                    {linkedAsset ? <span>Linked to {linkedAsset}</span> : null}
                    <span>{doc.file_name}</span>
                    <span>{formatFileSize(doc.size_bytes)}</span>
                  </div>
                </div>
                <div className="passport-row-actions">
                  <a className="secondary-button" href={downloadHref} target="_blank" rel="noreferrer">
                    Open file
                  </a>
                  <button
                    className="text-button danger-text"
                    type="button"
                    disabled={deletingID === doc.id}
                    onClick={() => void handleDelete(doc.id)}
                  >
                    {deletingID === doc.id ? "Removing..." : "Remove"}
                  </button>
                </div>
              </article>
            );
          })}
        </div>
      )}
    </div>
  );
}

function humanizeDocType(docType: string) {
  const found = documentTypes.find((item) => item.value === docType);
  return found ? found.label : docType;
}

function formatFileSize(value: number) {
  if (value < 1024 * 1024) return `${Math.max(1, Math.round(value / 1024))} KB`;
  return `${(value / (1024 * 1024)).toFixed(1)} MB`;
}
