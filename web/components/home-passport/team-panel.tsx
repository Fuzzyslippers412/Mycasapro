"use client";

import { FormEvent, useState } from "react";
import { apiError, apiFetch } from "@/lib/api";
import type { HomeTeamMember } from "@/lib/types";

type TeamPanelProps = {
  homeownerID: string;
  propertyID: string;
  propertyLabel: string;
  members: HomeTeamMember[];
  onRefresh: () => Promise<void>;
  onInviteMember?: (member: HomeTeamMember) => void;
};

export function TeamPanel({
  homeownerID,
  propertyID,
  propertyLabel,
  members,
  onRefresh,
  onInviteMember,
}: TeamPanelProps) {
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<HomeTeamMember | null>(null);
  const [saving, setSaving] = useState(false);
  const [deletingID, setDeletingID] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const basePath = `/api/v1/homeowners/${homeownerID}/properties/${propertyID}/team`;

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
          display_name: data.get("display_name"),
          trade: data.get("trade"),
          phone: data.get("phone"),
          email: data.get("email"),
          notes: data.get("notes"),
        }),
      });
      if (!response.ok) throw new Error(await apiError(response, "Unable to save this professional"));
      form.reset();
      setAdding(false);
      setEditing(null);
      await onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to save this professional");
    } finally {
      setSaving(false);
    }
  }

  async function handleDelete(memberID: string) {
    setDeletingID(memberID);
    setError(null);
    try {
      const response = await apiFetch(`${basePath}/${memberID}`, { method: "DELETE" });
      if (!response.ok) throw new Error(await apiError(response, "Unable to remove this professional"));
      if (editing?.id === memberID) setEditing(null);
      await onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to remove this professional");
    } finally {
      setDeletingID(null);
    }
  }

  const activeDraft = editing;

  return (
    <div>
      <div className="passport-panel-head">
        <div>
          <h3>Your Home Team</h3>
          <p>Save trusted professionals from completed jobs or add local trades you already work with.</p>
        </div>
        {!adding && !editing ? (
          <button className="secondary-button" type="button" onClick={() => { setError(null); setAdding(true); }}>
            Add professional
          </button>
        ) : null}
      </div>

      {error ? <div className="form-error" role="alert">{error}</div> : null}

      {adding || activeDraft ? (
        <form
          className="passport-inline-form stack-form"
          key={activeDraft?.id || "new-member"}
          onSubmit={(event) => void handleSubmit(event, activeDraft?.id)}
        >
          <div className="form-row two-columns">
            <label className="field">
              <span>Business or contractor name</span>
              <input name="display_name" defaultValue={activeDraft?.display_name || ""} maxLength={160} required />
            </label>
            <label className="field">
              <span>Trade <em>Optional</em></span>
              <input name="trade" defaultValue={activeDraft?.trade || ""} placeholder="Plumbing, Electrical, Handyman, HVAC" maxLength={120} />
            </label>
          </div>
          <div className="form-row two-columns">
            <label className="field">
              <span>Phone <em>Optional</em></span>
              <input name="phone" type="tel" defaultValue={activeDraft?.phone || ""} maxLength={40} />
            </label>
            <label className="field">
              <span>Email <em>Optional</em></span>
              <input name="email" type="email" defaultValue={activeDraft?.email || ""} maxLength={160} />
            </label>
          </div>
          <label className="field full-field">
            <span>Property notes <em>Optional</em></span>
            <textarea name="notes" rows={2} defaultValue={activeDraft?.notes || ""} maxLength={4000} placeholder="Past work, preferred arrival days, or contact notes" />
          </label>
          <div className="inline-actions">
            <button className="primary-button" type="submit" disabled={saving}>
              {saving ? "Saving..." : activeDraft ? "Update professional" : "Save professional"}
            </button>
            <button className="text-button" type="button" onClick={() => { setAdding(false); setEditing(null); setError(null); }}>
              Cancel
            </button>
          </div>
        </form>
      ) : null}

      {members.length === 0 ? (
        <div className="compact-empty">
          <strong>No professionals saved to this Home Team</strong>
          <p>Save a contractor in one tap from any completed job, or add your trusted pros directly.</p>
        </div>
      ) : (
        <div className="passport-list">
          {members.map((member) => (
            <article className="passport-row" key={member.id}>
              <div className="passport-row-main">
                <strong>{member.display_name}</strong>
                <div className="passport-meta">
                  {member.trade ? <span>{member.trade.replaceAll("-", " ")}</span> : null}
                  {member.phone ? <span>{member.phone}</span> : null}
                  {member.email ? <span>{member.email}</span> : null}
                </div>
                {member.notes ? <p className="passport-notes">{member.notes}</p> : null}
              </div>
              <div className="passport-row-actions">
                {onInviteMember ? (
                  <button className="secondary-button" type="button" onClick={() => onInviteMember(member)}>
                    Invite to repair
                  </button>
                ) : null}
                <button
                  className="secondary-button"
                  type="button"
                  onClick={() => {
                    setAdding(false);
                    setError(null);
                    setEditing(member);
                  }}
                >
                  Edit
                </button>
                <button
                  className="text-button danger-text"
                  type="button"
                  disabled={deletingID === member.id}
                  onClick={() => void handleDelete(member.id)}
                >
                  {deletingID === member.id ? "Removing..." : "Remove"}
                </button>
              </div>
            </article>
          ))}
        </div>
      )}
    </div>
  );
}
