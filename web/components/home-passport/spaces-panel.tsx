"use client";

import { FormEvent, useState } from "react";
import { apiError, apiFetch } from "@/lib/api";
import type { HomeSpace } from "@/lib/types";

type SpacesPanelProps = {
  homeownerID: string;
  propertyID: string;
  propertyLabel: string;
  spaces: HomeSpace[];
  onRefresh: () => Promise<void>;
};

export function SpacesPanel({
  homeownerID,
  propertyID,
  propertyLabel,
  spaces,
  onRefresh,
}: SpacesPanelProps) {
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<HomeSpace | null>(null);
  const [saving, setSaving] = useState(false);
  const [deletingID, setDeletingID] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const basePath = `/api/v1/homeowners/${homeownerID}/properties/${propertyID}/spaces`;

  async function handleCreate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const data = new FormData(form);
    setSaving(true);
    setError(null);
    try {
      const response = await apiFetch(basePath, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          name: data.get("name"),
          floor_or_zone: data.get("floor_or_zone"),
          notes: data.get("notes"),
        }),
      });
      if (!response.ok) throw new Error(await apiError(response, "Unable to save this space"));
      form.reset();
      setAdding(false);
      await onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to save this space");
    } finally {
      setSaving(false);
    }
  }

  async function handleUpdate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!editing) return;
    const form = event.currentTarget;
    const data = new FormData(form);
    setSaving(true);
    setError(null);
    try {
      const response = await apiFetch(`${basePath}/${editing.id}`, {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          name: data.get("name"),
          floor_or_zone: data.get("floor_or_zone"),
          notes: data.get("notes"),
        }),
      });
      if (!response.ok) throw new Error(await apiError(response, "Unable to update this space"));
      setEditing(null);
      await onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to update this space");
    } finally {
      setSaving(false);
    }
  }

  async function handleDelete(spaceID: string) {
    setDeletingID(spaceID);
    setError(null);
    try {
      const response = await apiFetch(`${basePath}/${spaceID}`, { method: "DELETE" });
      if (!response.ok) throw new Error(await apiError(response, "Unable to remove this space"));
      if (editing?.id === spaceID) setEditing(null);
      await onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to remove this space");
    } finally {
      setDeletingID(null);
    }
  }

  return (
    <div>
      <div className="passport-panel-head">
        <div>
          <h3>Rooms and outdoor areas</h3>
          <p>Recorded spaces also appear as quick room suggestions when reporting a repair.</p>
        </div>
        {!adding && !editing ? (
          <button className="secondary-button" type="button" onClick={() => { setError(null); setAdding(true); }}>
            Add space
          </button>
        ) : null}
      </div>

      {error ? <div className="form-error" role="alert">{error}</div> : null}

      {adding ? (
        <form className="passport-inline-form stack-form" onSubmit={(event) => void handleCreate(event)}>
          <div className="form-row two-columns">
            <label className="field">
              <span>Space name</span>
              <input name="name" placeholder="Kitchen, Primary bath, Garage, South deck" maxLength={120} required />
            </label>
            <label className="field">
              <span>Floor or zone <em>Optional</em></span>
              <input name="floor_or_zone" placeholder="First floor, Basement, Exterior" maxLength={120} />
            </label>
          </div>
          <label className="field full-field">
            <span>Notes <em>Optional</em></span>
            <textarea name="notes" rows={2} maxLength={2000} placeholder="Shutoff location, finish details, or access notes for your own reference" />
          </label>
          <div className="inline-actions">
            <button className="primary-button" type="submit" disabled={saving}>
              {saving ? "Saving..." : "Save space"}
            </button>
            <button className="text-button" type="button" onClick={() => { setAdding(false); setError(null); }}>
              Cancel
            </button>
          </div>
        </form>
      ) : null}

      {editing ? (
        <form className="passport-inline-form stack-form" key={editing.id} onSubmit={(event) => void handleUpdate(event)}>
          <div className="form-row two-columns">
            <label className="field">
              <span>Space name</span>
              <input name="name" defaultValue={editing.name} maxLength={120} required />
            </label>
            <label className="field">
              <span>Floor or zone <em>Optional</em></span>
              <input name="floor_or_zone" defaultValue={editing.floor_or_zone || ""} maxLength={120} />
            </label>
          </div>
          <label className="field full-field">
            <span>Notes <em>Optional</em></span>
            <textarea name="notes" rows={2} defaultValue={editing.notes || ""} maxLength={2000} />
          </label>
          <div className="inline-actions">
            <button className="primary-button" type="submit" disabled={saving}>
              {saving ? "Saving..." : "Update space"}
            </button>
            <button className="text-button" type="button" onClick={() => { setEditing(null); setError(null); }}>
              Cancel
            </button>
          </div>
        </form>
      ) : null}

      {spaces.length === 0 ? (
        <div className="compact-empty">
          <strong>No rooms or outdoor areas recorded</strong>
          <p>Add rooms, floors, or exterior zones so systems and repairs stay anchored to a real space.</p>
        </div>
      ) : (
        <div className="passport-list">
          {spaces.map((space) => (
            <article className="passport-row" key={space.id}>
              <div className="passport-row-main">
                <strong>{space.name}</strong>
                {space.floor_or_zone ? (
                  <div className="passport-meta">
                    <span>{space.floor_or_zone}</span>
                  </div>
                ) : null}
                {space.notes ? <p className="passport-notes">{space.notes}</p> : null}
              </div>
              <div className="passport-row-actions">
                <button
                  className="secondary-button"
                  type="button"
                  onClick={() => {
                    setAdding(false);
                    setError(null);
                    setEditing(space);
                  }}
                >
                  Edit
                </button>
                <button
                  className="text-button danger-text"
                  type="button"
                  disabled={deletingID === space.id}
                  onClick={() => void handleDelete(space.id)}
                >
                  {deletingID === space.id ? "Removing..." : "Remove"}
                </button>
              </div>
            </article>
          ))}
        </div>
      )}
    </div>
  );
}
