"use client";

import { FormEvent, useMemo, useState } from "react";
import { apiError, apiFetch } from "@/lib/api";
import type { HomeAsset, HomeSpace } from "@/lib/types";

type AssetsPanelProps = {
  homeownerID: string;
  propertyID: string;
  propertyLabel: string;
  assets: HomeAsset[];
  spaces: HomeSpace[];
  onRefresh: () => Promise<void>;
};

const assetCategories = [
  { value: "heating-cooling", label: "Heating and cooling" },
  { value: "plumbing", label: "Plumbing and water" },
  { value: "electrical", label: "Electrical" },
  { value: "appliance", label: "Kitchen or laundry appliance" },
  { value: "roof-exterior", label: "Roof and exterior" },
  { value: "other", label: "Other system" },
];

export function AssetsPanel({
  homeownerID,
  propertyID,
  propertyLabel,
  assets,
  spaces,
  onRefresh,
}: AssetsPanelProps) {
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<HomeAsset | null>(null);
  const [saving, setSaving] = useState(false);
  const [deletingID, setDeletingID] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const spaceNameByID = useMemo(() => new Map(spaces.map((space) => [space.id, space.name])), [spaces]);
  const basePath = `/api/v1/homeowners/${homeownerID}/properties/${propertyID}/assets`;

  async function handleSubmit(event: FormEvent<HTMLFormElement>, targetID?: string) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    setSaving(true);
    setError(null);
    try {
      const response = await apiFetch(targetID ? `${basePath}/${targetID}` : basePath, {
        method: targetID ? "PATCH" : "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          name: data.get("name"),
          category: data.get("category"),
          space_id: data.get("space_id"),
          manufacturer: data.get("manufacturer"),
          model_number: data.get("model_number"),
          serial_number: data.get("serial_number"),
          installed_on: data.get("installed_on"),
          warranty_expires_on: data.get("warranty_expires_on"),
          notes: data.get("notes"),
        }),
      });
      if (!response.ok) throw new Error(await apiError(response, "Unable to save this system"));
      form.reset();
      setAdding(false);
      setEditing(null);
      await onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to save this system");
    } finally {
      setSaving(false);
    }
  }

  async function handleDelete(assetID: string) {
    setDeletingID(assetID);
    setError(null);
    try {
      const response = await apiFetch(`${basePath}/${assetID}`, { method: "DELETE" });
      if (!response.ok) throw new Error(await apiError(response, "Unable to remove this system"));
      if (editing?.id === assetID) setEditing(null);
      await onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to remove this system");
    } finally {
      setDeletingID(null);
    }
  }

  const activeDraft = editing;

  return (
    <div>
      <div className="passport-panel-head">
        <div>
          <h3>Systems and appliances</h3>
          <p>Model numbers, serial numbers, install dates, and warranty coverage for this home.</p>
        </div>
        {!adding && !editing ? (
          <button className="secondary-button" type="button" onClick={() => { setError(null); setAdding(true); }}>
            Add system
          </button>
        ) : null}
      </div>

      {error ? <div className="form-error" role="alert">{error}</div> : null}

      {adding || activeDraft ? (
        <form
          className="passport-inline-form stack-form"
          key={activeDraft?.id || "new-asset"}
          onSubmit={(event) => void handleSubmit(event, activeDraft?.id)}
        >
          <div className="form-row two-columns">
            <label className="field">
              <span>System or appliance name</span>
              <input name="name" defaultValue={activeDraft?.name || ""} placeholder="Heat pump, Tankless water heater, Induction range" maxLength={160} required />
            </label>
            <label className="field">
              <span>Category</span>
              <select name="category" defaultValue={activeDraft?.category || "heating-cooling"} required>
                {assetCategories.map((category) => (
                  <option key={category.value} value={category.value}>
                    {category.label}
                  </option>
                ))}
              </select>
            </label>
          </div>
          <div className="form-row three-columns">
            <label className="field">
              <span>Room or space <em>Optional</em></span>
              <select name="space_id" defaultValue={activeDraft?.space_id || ""}>
                <option value="">Not linked to a space</option>
                {spaces.map((space) => (
                  <option key={space.id} value={space.id}>
                    {space.name}
                  </option>
                ))}
              </select>
            </label>
            <label className="field">
              <span>Manufacturer <em>Optional</em></span>
              <input name="manufacturer" defaultValue={activeDraft?.manufacturer || ""} maxLength={120} />
            </label>
            <label className="field">
              <span>Model number <em>Optional</em></span>
              <input name="model_number" defaultValue={activeDraft?.model_number || ""} maxLength={120} />
            </label>
          </div>
          <div className="form-row three-columns">
            <label className="field">
              <span>Serial number <em>Optional</em></span>
              <input name="serial_number" defaultValue={activeDraft?.serial_number || ""} maxLength={120} />
            </label>
            <label className="field">
              <span>Installed on <em>Optional</em></span>
              <input name="installed_on" type="date" defaultValue={activeDraft?.installed_on || ""} />
            </label>
            <label className="field">
              <span>Warranty expires <em>Optional</em></span>
              <input name="warranty_expires_on" type="date" defaultValue={activeDraft?.warranty_expires_on || ""} />
            </label>
          </div>
          <label className="field full-field">
            <span>Notes <em>Optional</em></span>
            <textarea name="notes" rows={2} defaultValue={activeDraft?.notes || ""} maxLength={4000} placeholder="Filter size, breaker number, or service history notes" />
          </label>
          <div className="inline-actions">
            <button className="primary-button" type="submit" disabled={saving}>
              {saving ? "Saving..." : activeDraft ? "Update system" : "Save system"}
            </button>
            <button className="text-button" type="button" onClick={() => { setAdding(false); setEditing(null); setError(null); }}>
              Cancel
            </button>
          </div>
        </form>
      ) : null}

      {assets.length === 0 ? (
        <div className="compact-empty">
          <strong>No systems or appliances recorded</strong>
          <p>Record equipment and appliances so model numbers, serial numbers, and warranty dates are ready before a repair.</p>
        </div>
      ) : (
        <div className="passport-list">
          {assets.map((asset) => {
            const linkedSpace = asset.space_id ? spaceNameByID.get(asset.space_id) : undefined;
            return (
              <article className="passport-row" key={asset.id}>
                <div className="passport-row-main">
                  <strong>{asset.name}</strong>
                  <div className="passport-meta">
                    <span>{humanizeCategory(asset.category)}</span>
                    {linkedSpace ? <span>Space: {linkedSpace}</span> : null}
                    {asset.manufacturer ? <span>Make: {asset.manufacturer}</span> : null}
                    {asset.model_number ? <span>Model: {asset.model_number}</span> : null}
                    {asset.serial_number ? <span>Serial: {asset.serial_number}</span> : null}
                    {asset.installed_on ? <span>Installed {formatISODate(asset.installed_on)}</span> : null}
                    {asset.warranty_expires_on ? <span>Warranty through {formatISODate(asset.warranty_expires_on)}</span> : null}
                  </div>
                  {asset.notes ? <p className="passport-notes">{asset.notes}</p> : null}
                </div>
                <div className="passport-row-actions">
                  <button
                    className="secondary-button"
                    type="button"
                    onClick={() => {
                      setAdding(false);
                      setError(null);
                      setEditing(asset);
                    }}
                  >
                    Edit
                  </button>
                  <button
                    className="text-button danger-text"
                    type="button"
                    disabled={deletingID === asset.id}
                    onClick={() => void handleDelete(asset.id)}
                  >
                    {deletingID === asset.id ? "Removing..." : "Remove"}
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

function humanizeCategory(value: string) {
  const found = assetCategories.find((item) => item.value === value);
  return found ? found.label : value.replaceAll("-", " ");
}

function formatISODate(iso: string) {
  const parts = iso.split("-").map(Number);
  if (parts.length !== 3 || parts.some((part) => Number.isNaN(part))) {
    return iso;
  }
  const [year, month, day] = parts;
  return new Intl.DateTimeFormat(undefined, {
    month: "short",
    day: "numeric",
    year: "numeric",
  }).format(new Date(year, month - 1, day));
}
