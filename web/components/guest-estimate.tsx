"use client";

import { FormEvent, useCallback, useEffect, useMemo, useState } from "react";
import { apiError, apiFetch, appURL } from "@/lib/api";
import { parseMoneyToCents, pricedItems } from "@/lib/money";
import type { Appointment, Attachment, GuestEstimate, ProjectCompletionClaim, ProjectMessage, PublicInviteTask } from "@/lib/types";

type EstimateLine = { id: number; label: string; amount: string };

export function GuestEstimateView({ token }: { token: string }) {
  const [task, setTask] = useState<PublicInviteTask | null>(null);
  const [loading, setLoading] = useState(true);
  const [unavailable, setUnavailable] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [scheduling, setScheduling] = useState(false);
  const [cancellingAppointmentID, setCancellingAppointmentID] = useState<string | null>(null);
  const [sendingMessage, setSendingMessage] = useState(false);
  const [messageError, setMessageError] = useState<string | null>(null);
  const [submittingCompletion, setSubmittingCompletion] = useState(false);
  const [startingWork, setStartingWork] = useState(false);
  const [savingWorkUpdate, setSavingWorkUpdate] = useState(false);
  const [submittingChangeOrder, setSubmittingChangeOrder] = useState(false);
  const [submittingWarranty, setSubmittingWarranty] = useState(false);
  const [uploadingCompletionEvidence, setUploadingCompletionEvidence] = useState(false);
  const [submitted, setSubmitted] = useState<GuestEstimate | null>(null);
  const [lines, setLines] = useState<EstimateLine[]>([{ id: 1, label: "Labor and materials", amount: "" }]);
  const [emailAvailable, setEmailAvailable] = useState(false);
  const [nextLineID, setNextLineID] = useState(2);

  const loadTask = useCallback(async (background = false) => {
    if (!background) {
      setLoading(true);
      setError(null);
    }
    try {
      const response = await apiFetch(`/api/v1/invites/${encodeURIComponent(token)}`);
      if (!response.ok) {
        if (response.status === 404 || response.status === 410) {
          setUnavailable(true);
          throw new Error(await apiError(response, "This private request is not available"));
        }
        throw new Error(await apiError(response, "Unable to refresh this private request"));
      }
      setTask((await response.json()) as PublicInviteTask);
      setUnavailable(false);
    } catch (err) {
      if (!background || unavailable) {
        setError(err instanceof Error ? err.message : "This private request is not available");
      }
    } finally {
      if (!background) setLoading(false);
    }
  }, [token, unavailable]);

  useEffect(() => {
    void loadTask();
    const refresh = () => {
      if (document.visibilityState === "visible") void loadTask(true);
    };
    const interval = window.setInterval(refresh, 15_000);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      window.clearInterval(interval);
      document.removeEventListener("visibilitychange", refresh);
    };
  }, [loadTask]);

  useEffect(() => {
    void apiFetch("/api/v1/meta")
      .then(async (response) => response.ok ? response.json() as Promise<{ email_delivery?: boolean }> : null)
      .then((meta) => setEmailAvailable(Boolean(meta?.email_delivery)))
      .catch(() => setEmailAvailable(false));
  }, []);

  const estimateTotal = useMemo(() => lines.reduce((total, line) => total + parseMoneyToCents(line.amount), 0), [lines]);

  async function startWork() {
    setStartingWork(true);
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/invites/${encodeURIComponent(token)}/project/start`, { method: "POST" });
      if (!response.ok) throw new Error(await apiError(response, "Unable to start this work"));
      const project = (await response.json()) as PublicInviteTask["project"];
      setTask((current) => current ? { ...current, project } : current);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to start this work");
    } finally {
      setStartingWork(false);
    }
  }

  async function submitWorkUpdate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!task?.project) return;
    const form = event.currentTarget;
    const formData = new FormData(form);
    const kind = task.project.status === "blocked" ? "resumed" : String(formData.get("kind") || "progress");
    const summary = String(formData.get("summary") || "").trim();
    if (!summary) {
      setError(kind === "blocked" ? "Explain what is blocking the work." : "Add a clear work update.");
      return;
    }
    setSavingWorkUpdate(true);
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/invites/${encodeURIComponent(token)}/project/work-updates`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ kind, summary }),
      });
      if (!response.ok) throw new Error(await apiError(response, "Unable to save this work update"));
      form.reset();
      await loadTask(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to save this work update");
    } finally {
      setSavingWorkUpdate(false);
    }
  }

  async function submitChangeOrder(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!task?.project) return;
    const form = event.currentTarget;
    const formData = new FormData(form);
    const { items: lineItems, error: priceError } = pricedItems([
      { label: "Additional labor", amount: formData.get("labor_amount") },
      { label: "Additional materials", amount: formData.get("materials_amount") },
      { label: String(formData.get("other_label") || ""), amount: formData.get("other_amount") },
    ]);
    if (priceError) {
      setError(priceError);
      return;
    }
    setSubmittingChangeOrder(true);
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/invites/${encodeURIComponent(token)}/project/change-orders`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          summary: formData.get("summary"),
          reason: formData.get("reason"),
          line_items: lineItems,
        }),
      });
      if (!response.ok) {
        if (response.status === 404 || response.status === 410) setUnavailable(true);
        throw new Error(await apiError(response, "Unable to send this change order"));
      }
      form.reset();
      await loadTask(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to send this change order");
    } finally {
      setSubmittingChangeOrder(false);
    }
  }

  async function submitWarranty(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!task?.project) return;
    const form = event.currentTarget;
    const formData = new FormData(form);
    const startsAt = datetimeLocalToISOString(formData.get("starts_at"));
    const rawExpiresAt = String(formData.get("expires_at") || "").trim();
    const expiresAt = rawExpiresAt ? datetimeLocalToISOString(rawExpiresAt) : null;
    if (!startsAt || (rawExpiresAt && !expiresAt)) {
      setError("Enter valid warranty dates.");
      return;
    }
    setSubmittingWarranty(true);
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/invites/${encodeURIComponent(token)}/project/warranties`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ title: formData.get("title"), terms: formData.get("terms"), starts_at: startsAt, expires_at: expiresAt }),
      });
      if (!response.ok) {
        if (response.status === 404 || response.status === 410) setUnavailable(true);
        throw new Error(await apiError(response, "Unable to record this warranty"));
      }
      form.reset();
      await loadTask(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to record this warranty");
    } finally {
      setSubmittingWarranty(false);
    }
  }

  function updateLine(id: number, field: "label" | "amount", value: string) {
    setLines((current) => current.map((line) => line.id === id ? { ...line, [field]: value } : line));
  }

  function addLine() {
    if (lines.length >= 12) return;
    setLines((current) => [...current, { id: nextLineID, label: "", amount: "" }]);
    setNextLineID((current) => current + 1);
  }

  function removeLine(id: number) {
    if (lines.length === 1) return;
    setLines((current) => current.filter((line) => line.id !== id));
  }

  async function submitEstimate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const formData = new FormData(form);
    const { items: lineItems, error: priceError } = pricedItems(lines);
    if (priceError || lineItems.length !== lines.length) {
      setError(priceError || "Add a description and an amount above zero for every estimate line.");
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/invites/${encodeURIComponent(token)}/estimates`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          contractor_name: formData.get("contractor_name"),
          business_name: formData.get("business_name"),
          email: formData.get("email"),
          summary: formData.get("summary"),
          available_timing: formData.get("available_timing"),
          notes: formData.get("notes"),
          line_items: lineItems,
        }),
      });
      if (!response.ok) {
        if (response.status === 404 || response.status === 410) setUnavailable(true);
        throw new Error(await apiError(response, "Unable to send this estimate"));
      }
      setSubmitted((await response.json()) as GuestEstimate);
      void loadTask(true);
      window.scrollTo({ top: 0, behavior: "smooth" });
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to send this estimate");
    } finally {
      setSubmitting(false);
    }
  }

  async function submitVisit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const formData = new FormData(form);
    const startsAt = datetimeLocalToISOString(formData.get("starts_at"));
    const endsAt = datetimeLocalToISOString(formData.get("ends_at"));
    if (!startsAt || !endsAt) {
      setError("Enter a valid arrival window.");
      return;
    }
    setScheduling(true);
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/invites/${encodeURIComponent(token)}/appointments`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          title: formData.get("title"),
          notes: formData.get("notes"),
          starts_at: startsAt,
          ends_at: endsAt,
        }),
      });
      if (!response.ok) {
        if (response.status === 404 || response.status === 410) setUnavailable(true);
        throw new Error(await apiError(response, "Unable to propose this visit"));
      }
      const appointment = (await response.json()) as Appointment;
      setTask((current) => current ? { ...current, appointments: [...(current.appointments || []), appointment] } : current);
      form.reset();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to propose this visit");
    } finally {
      setScheduling(false);
    }
  }

  async function cancelVisit(event: FormEvent<HTMLFormElement>, appointment: Appointment) {
    event.preventDefault();
    const form = event.currentTarget;
    const note = String(new FormData(form).get("note") || "").trim();
    setCancellingAppointmentID(appointment.id);
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/invites/${encodeURIComponent(token)}/appointments/${encodeURIComponent(appointment.id)}/cancel`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ note }),
      });
      if (!response.ok) {
        if (response.status === 404 || response.status === 410) setUnavailable(true);
        throw new Error(await apiError(response, "Unable to cancel this visit"));
      }
      const cancelledAppointment = (await response.json()) as Appointment;
      setTask((current) => current ? {
        ...current,
        project: appointment.status === "scheduled" && current.project
          ? { ...current.project, status: "approved" }
          : current.project,
        appointments: (current.appointments || []).map((item) => item.id === cancelledAppointment.id ? cancelledAppointment : item),
      } : current);
      form.reset();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to cancel this visit");
    } finally {
      setCancellingAppointmentID(null);
    }
  }

  async function submitCompletion(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const summary = String(new FormData(form).get("summary") || "").trim();
    if (!summary) {
      setError("Describe the work you completed before sending the handoff.");
      return;
    }
    setSubmittingCompletion(true);
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/invites/${encodeURIComponent(token)}/completion-claims`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ summary }),
      });
      if (!response.ok) {
        if (response.status === 404 || response.status === 410) setUnavailable(true);
        throw new Error(await apiError(response, "Unable to submit completed work"));
      }
      const claim = (await response.json()) as ProjectCompletionClaim;
      setTask((current) => current ? {
        ...current,
        project: current.project ? { ...current.project, status: "completion_review" } : current.project,
        completion_claims: [{ ...claim, evidence_count: claim.attachments?.length || 0, attachments: [] }, ...(current.completion_claims || [])],
      } : current);
      form.reset();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to submit completed work");
    } finally {
      setSubmittingCompletion(false);
    }
  }

  async function submitMessage(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const body = String(new FormData(form).get("body") || "").trim();
    if (!body) {
      setMessageError("Write a message before sending it.");
      return;
    }
    setSendingMessage(true);
    setMessageError(null);
    try {
      const response = await apiFetch(`/api/v1/invites/${encodeURIComponent(token)}/messages`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ body }),
      });
      if (!response.ok) {
        if (response.status === 404 || response.status === 410) setUnavailable(true);
        throw new Error(await apiError(response, "Unable to send this project message"));
      }
      const message = (await response.json()) as ProjectMessage;
      setTask((current) => current ? { ...current, messages: [...(current.messages || []), message] } : current);
      form.reset();
    } catch (err) {
      setMessageError(err instanceof Error ? err.message : "Unable to send this project message");
    } finally {
      setSendingMessage(false);
    }
  }

  async function uploadCompletionEvidence(event: FormEvent<HTMLFormElement>, claimID: string, currentCount: number) {
    event.preventDefault();
    const form = event.currentTarget;
    const input = form.elements.namedItem("evidence") as HTMLInputElement | null;
    const files = Array.from(input?.files || []);
    if (files.length === 0) {
      setError("Choose at least one photo or PDF.");
      return;
    }
    if (files.length > 5 - currentCount) {
      setError(`You can add ${Math.max(0, 5 - currentCount)} more file${5 - currentCount === 1 ? "" : "s"} to this handoff.`);
      return;
    }
    setUploadingCompletionEvidence(true);
    setError(null);
    const uploaded: Attachment[] = [];
    try {
      for (const file of files) {
        const payload = new FormData();
        payload.append("file", file);
        const response = await apiFetch(`/api/v1/invites/${encodeURIComponent(token)}/completion-claims/${encodeURIComponent(claimID)}/attachments`, {
          method: "POST",
          body: payload,
        });
        if (!response.ok) {
          if (response.status === 404 || response.status === 410) setUnavailable(true);
          throw new Error(await apiError(response, `Unable to upload ${file.name}`));
        }
        uploaded.push((await response.json()) as Attachment);
      }
      setTask((current) => current ? {
        ...current,
        completion_claims: (current.completion_claims || []).map((claim) => claim.id === claimID ? {
          ...claim,
          evidence_count: claim.evidence_count + uploaded.length,
          attachments: [...(claim.attachments || []), ...uploaded.map((attachment) => ({ ...attachment, content_path: attachment.content_path || "" }))],
        } : claim),
      } : current);
      form.reset();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to upload completion evidence");
    } finally {
      setUploadingCompletionEvidence(false);
    }
  }

  if (loading) return <GuestPageFrame><div className="guest-loading"><p className="kicker">Private request</p><h1>Opening the home record...</h1></div></GuestPageFrame>;

  if (unavailable || !task) {
    return <GuestPageFrame><section className="guest-unavailable"><p className="kicker">Link unavailable</p><h1>This repair invitation is closed.</h1><p>{error || "The link may have expired or been revoked."} Ask the homeowner to send a new private link if they still need your estimate.</p></section></GuestPageFrame>;
  }

  // The server knows about approvals that happened after this page sent the estimate.
  const response = task.response || submitted;
  if (response) {
    const approved = response.status === "approved";
    const rejected = response.status === "rejected";
    const pendingVisit = (task.appointments || []).find((appointment) => appointment.status === "proposed");
    const confirmedVisit = (task.appointments || []).find((appointment) => appointment.status === "scheduled");
    const cancelledVisit = (task.appointments || []).find((appointment) => appointment.status === "cancelled");
    const completionClaims = task.completion_claims || [];
    const workUpdates = task.work_updates || [];
    const changeOrders = task.change_orders || [];
    const warranties = task.warranties || [];
    const pendingChangeOrder = changeOrders.find((changeOrder) => changeOrder.status === "proposed");
    const pendingCompletion = completionClaims.find((claim) => claim.status === "submitted");
    const latestCompletion = completionClaims[0];
    const canStartWork = task.project && ["approved", "scheduled"].includes(task.project.status);
    const canSubmitCompletion = task.project?.status === "in_progress" && !pendingChangeOrder;
    const canProposeChangeOrder = task.project && ["approved", "scheduled", "in_progress", "blocked"].includes(task.project.status);
    return (
      <GuestPageFrame>
        <section className={`guest-success ${approved ? "guest-project-success" : ""}`}>
          <p className="kicker">{approved ? "Estimate accepted" : rejected ? "Estimate closed" : "Estimate delivered"}</p>
          <h1>{approved ? "The homeowner approved your estimate." : rejected ? "The homeowner selected another option." : "Your estimate is with the homeowner."}</h1>
          <p>{approved ? `MyCasaPro created the project for “${task.work_request.title}” using your approved scope and price.` : rejected ? (response.decision_note || "Your response remains documented, but no project was created from this estimate.") : `MyCasaPro recorded your ${formatMoney(response.total_amount_cents)} estimate for “${task.work_request.title}.” The homeowner can review your scope, pricing, and contact details now.`}</p>
          <dl>
            <div><dt>Submitted by</dt><dd>{response.business_name || response.contractor_name}</dd></div>
            <div><dt>Contact</dt><dd>{response.email}</dd></div>
            <div><dt>Estimate total</dt><dd>{formatMoney(response.total_amount_cents)}</dd></div>
            <div><dt>Status</dt><dd>{approved ? "Approved" : rejected ? "Not selected" : "Waiting for homeowner"}</dd></div>
          </dl>
          {approved ? (
            <div className="guest-project-grid">
              <section className="guest-project-card">
                <p className="kicker">Work site</p>
                <h2>{task.property.label || "Project address"}</h2>
                <p>{task.property.address_line_1}<br />{task.property.address_line_2 ? <>{task.property.address_line_2}<br /></> : null}{task.property.city}, {task.property.region} {task.property.postal_code}</p>
                {canStartWork ? <button className="primary-button guest-claim-button" type="button" onClick={() => void startWork()} disabled={startingWork}>{startingWork ? "Starting work..." : "Start approved work"}</button> : null}
                {task.project?.status === "in_progress" ? <p className="guest-reschedule-note">Work is in progress{task.project.started_at ? ` since ${formatDateTime(task.project.started_at)}` : ""}.</p> : null}
                {task.project?.status === "blocked" ? <p className="guest-reschedule-note">Work is blocked: {workUpdates.find((update) => update.kind === "blocked")?.summary || "a blocker needs attention"}</p> : null}
                {task.project && ["in_progress", "blocked"].includes(task.project.status) ? (
                  <form className="guest-visit-form" onSubmit={submitWorkUpdate}>
                    {task.project.status === "in_progress" ? <label className="field full-field"><span>Update type</span><select name="kind" defaultValue="progress"><option value="progress">Progress update</option><option value="blocked">Work is blocked</option></select></label> : null}
                    <label className="field full-field"><span>{task.project.status === "blocked" ? "Resolution" : "Work update"}</span><textarea name="summary" rows={3} maxLength={5000} placeholder={task.project.status === "blocked" ? "What resolved the blocker, and what happens next?" : "What changed, what was completed, or what is needed?"} required /></label>
                    <button className="secondary-button" type="submit" disabled={savingWorkUpdate}>{savingWorkUpdate ? "Saving..." : task.project.status === "blocked" ? "Resume work" : "Save update"}</button>
                  </form>
                ) : null}
                {workUpdates.length ? <div className="guest-message-feed">{workUpdates.slice(0, 3).map((update) => <article key={update.id}><header><strong>{update.kind === "blocked" ? "Blocker" : update.kind === "resumed" ? "Work resumed" : "Progress"}</strong><time>{formatDateTime(update.created_at)}</time></header><p>{update.summary}</p></article>)}</div> : null}
                {emailAvailable ? <><a className="primary-button guest-claim-button" href={`/contractor/claim#request=${encodeURIComponent(token)}`}>Manage this project in MyCasaPro</a>
                <p className="guest-fine-print">A contractor account adds invoices. We confirm it through {response.email}, and this private link stops working after you confirm. You can do everything on this page without an account.</p></> : null}
              </section>
              <section className="guest-project-card">
                <p className="kicker">Visit coordination</p>
                {pendingVisit ? (
                  <div className="guest-visit-status">
                    <h2>Waiting for confirmation</h2>
                    <p>{pendingVisit.title}</p>
                    <strong>{formatDateTime(pendingVisit.starts_at)} - {formatDateTime(pendingVisit.ends_at)}</strong>
                    {pendingVisit.notes ? <p>{pendingVisit.notes}</p> : null}
                    {error ? <div className="form-error" role="alert">{error}</div> : null}
                    <form className="guest-cancel-visit" onSubmit={(event) => void cancelVisit(event, pendingVisit)}>
                      <label className="field full-field"><span>Cancellation note <em>Optional</em></span><input name="note" placeholder="Why this time no longer works" /></label>
                      <button className="secondary-button" type="submit" disabled={cancellingAppointmentID === pendingVisit.id}>{cancellingAppointmentID === pendingVisit.id ? "Cancelling..." : "Cancel proposal"}</button>
                    </form>
                  </div>
                ) : confirmedVisit ? (
                  <div className="guest-visit-status">
                    <h2>Visit confirmed</h2>
                    <p>{confirmedVisit.title}</p>
                    <strong>{formatDateTime(confirmedVisit.starts_at)} - {formatDateTime(confirmedVisit.ends_at)}</strong>
                    {confirmedVisit.decision_note ? <p>{confirmedVisit.decision_note}</p> : null}
                    {error ? <div className="form-error" role="alert">{error}</div> : null}
                    <form className="guest-cancel-visit" onSubmit={(event) => void cancelVisit(event, confirmedVisit)}>
                      <label className="field full-field"><span>Cancellation note <em>Optional</em></span><input name="note" placeholder="Why the confirmed visit must change" /></label>
                      <button className="secondary-button" type="submit" disabled={cancellingAppointmentID === confirmedVisit.id}>{cancellingAppointmentID === confirmedVisit.id ? "Cancelling..." : "Cancel and reschedule"}</button>
                    </form>
                  </div>
                ) : (
                  <form className="guest-visit-form" onSubmit={submitVisit}>
                    {error ? <div className="form-error" role="alert">{error}</div> : null}
                    {cancelledVisit ? <p className="guest-reschedule-note">The previous visit was cancelled{cancelledVisit.cancellation_note ? `: ${cancelledVisit.cancellation_note}` : "."} Propose a new time below.</p> : null}
                    <label className="field full-field"><span>Visit purpose</span><input name="title" defaultValue={task.work_request.title} required /></label>
                    <div className="form-row two-columns">
                      <label className="field"><span>Arrival</span><input name="starts_at" type="datetime-local" required /></label>
                      <label className="field"><span>End</span><input name="ends_at" type="datetime-local" required /></label>
                    </div>
                    <label className="field full-field"><span>Arrival notes <em>Optional</em></span><textarea name="notes" rows={3} placeholder="Crew size, access needs, or materials arriving" /></label>
                    <button className="primary-button" type="submit" disabled={scheduling}>{scheduling ? "Sending proposal..." : "Propose visit"}</button>
                  </form>
                )}
              </section>
              <section className="guest-project-card">
                <p className="kicker">Scope changes</p>
                <h2>Approve added work before doing it</h2>
                {changeOrders.length ? (
                  <div className="guest-message-feed">
                    {changeOrders.map((changeOrder) => (
                      <article key={changeOrder.id}>
                        <header><strong>{changeOrder.summary}</strong><span>{humanize(changeOrder.status)}</span></header>
                        <p>{changeOrder.reason}</p>
                        {changeOrder.line_items.map((item) => <p key={item.id}>{item.label}: {formatMoney(item.amount_cents)}</p>)}
                        <p><strong>Added scope: {formatMoney(changeOrder.total_delta_cents)}</strong></p>
                        {changeOrder.decision_note ? <p>Homeowner note: {changeOrder.decision_note}</p> : null}
                      </article>
                    ))}
                  </div>
                ) : <p className="muted-copy">The approved estimate is still the full scope.</p>}
                {canProposeChangeOrder && !pendingChangeOrder ? (
                  <form className="guest-visit-form" onSubmit={submitChangeOrder}>
                    {error ? <div className="form-error" role="alert">{error}</div> : null}
                    <label className="field full-field"><span>Added work summary</span><input name="summary" maxLength={300} required /></label>
                    <label className="field full-field"><span>Why the scope changed</span><textarea name="reason" rows={4} maxLength={5000} required /></label>
                    <div className="form-row two-columns">
                      <label className="field"><span>Additional labor</span><input name="labor_amount" inputMode="decimal" placeholder="0.00" /></label>
                      <label className="field"><span>Additional materials</span><input name="materials_amount" inputMode="decimal" placeholder="0.00" /></label>
                    </div>
                    <div className="form-row two-columns">
                      <label className="field"><span>Other item</span><input name="other_label" /></label>
                      <label className="field"><span>Other amount</span><input name="other_amount" inputMode="decimal" placeholder="0.00" /></label>
                    </div>
                    <button className="primary-button" type="submit" disabled={submittingChangeOrder}>{submittingChangeOrder ? "Sending..." : "Send change order"}</button>
                  </form>
                ) : pendingChangeOrder ? <p className="guest-reschedule-note">The homeowner is reviewing this change order. Do not perform the added work until it is approved.</p> : null}
              </section>
              <section className="guest-project-card">
                <p className="kicker">Completion handoff</p>
                {pendingCompletion ? (
                  <div className="guest-visit-status">
                    <h2>Waiting for homeowner review</h2>
                    <p>{pendingCompletion.summary}</p>
                    <strong>Submitted {formatDateTime(pendingCompletion.created_at)}</strong>
                    {pendingCompletion.attachments?.length ? <div className="guest-evidence-list">{pendingCompletion.attachments.map((attachment) => <a key={attachment.id} href={`${appURL}${attachment.content_path}`} target="_blank" rel="noreferrer">{attachment.file_name} <small>{formatFileSize(attachment.size_bytes)}</small></a>)}</div> : null}
                    {pendingCompletion.evidence_count < 5 ? (
                      <form className="guest-evidence-upload" onSubmit={(event) => void uploadCompletionEvidence(event, pendingCompletion.id, pendingCompletion.evidence_count)}>
                        {error ? <div className="form-error" role="alert">{error}</div> : null}
                        <label className="field full-field"><span>Add completion evidence <em>Up to {5 - pendingCompletion.evidence_count} more</em></span><input name="evidence" type="file" accept="image/jpeg,image/png,image/webp,image/heic,application/pdf" multiple required /></label>
                        <button className="secondary-button" type="submit" disabled={uploadingCompletionEvidence}>{uploadingCompletionEvidence ? "Uploading..." : "Upload photos or PDFs"}</button>
                      </form>
                    ) : null}
                  </div>
                ) : latestCompletion?.status === "accepted" ? (
                  <div className="guest-visit-status">
                    <h2>Work accepted</h2>
                    <p>{latestCompletion.decision_note || "The homeowner accepted the completed work."}</p>
                    {latestCompletion.attachments?.length ? <div className="guest-evidence-list">{latestCompletion.attachments.map((attachment) => <a key={attachment.id} href={`${appURL}${attachment.content_path}`} target="_blank" rel="noreferrer">{attachment.file_name}</a>)}</div> : null}
                  </div>
                ) : canSubmitCompletion ? (
                  <form className="guest-visit-form" onSubmit={submitCompletion}>
                    {error ? <div className="form-error" role="alert">{error}</div> : null}
                    {latestCompletion?.status === "rejected" ? (
                      <p className="guest-reschedule-note">The homeowner requested follow-up{latestCompletion.decision_note ? `: ${latestCompletion.decision_note}` : "."} Complete that work, then submit a new handoff.</p>
                    ) : null}
                    <label className="field full-field">
                      <span>Completed work</span>
                      <textarea name="summary" rows={5} placeholder="Describe what was completed, tested, cleaned up, and any warranty details" required />
                    </label>
                    <button className="primary-button" type="submit" disabled={submittingCompletion}>
                      {submittingCompletion ? "Sending handoff..." : "Submit work for review"}
                    </button>
                    <p className="guest-fine-print">After sending the handoff, you can attach up to five private completion photos or PDFs for homeowner review.</p>
                  </form>
                ) : (
                  <div className="guest-visit-status">
                    <h2>Handoff not ready</h2>
                    <p>{pendingChangeOrder ? "The homeowner must resolve the pending change order before final completion can be submitted." : canStartWork ? "Mark the approved project as started before submitting completed work." : "The project must be in progress before completed work can be submitted."}</p>
                  </div>
                )}
              </section>
              <section className="guest-project-card guest-message-card">
                <p className="kicker">Warranty record</p>
                <h2>Keep coverage with the completed job</h2>
                {warranties.length ? (
                  <div className="guest-message-feed">
                    {warranties.map((warranty) => (
                      <article key={warranty.id}>
                        <header><strong>{warranty.title}</strong><time>{formatDateTime(warranty.created_at)}</time></header>
                        <p>{warranty.terms}</p>
                        <p>Starts {formatDateTime(warranty.starts_at)}{warranty.expires_at ? `, ends ${formatDateTime(warranty.expires_at)}` : ", no stated expiration"}</p>
                      </article>
                    ))}
                  </div>
                ) : <p className="muted-copy">No warranty coverage has been recorded.</p>}
                {task.project?.status === "completed" ? (
                  <form className="guest-visit-form" onSubmit={submitWarranty}>
                    {error ? <div className="form-error" role="alert">{error}</div> : null}
                    <label className="field full-field"><span>Warranty title</span><input name="title" maxLength={300} required /></label>
                    <label className="field full-field"><span>Coverage terms</span><textarea name="terms" rows={4} maxLength={5000} required /></label>
                    <div className="form-row two-columns">
                      <label className="field"><span>Coverage starts</span><input name="starts_at" type="datetime-local" required /></label>
                      <label className="field"><span>Coverage ends <em>Optional</em></span><input name="expires_at" type="datetime-local" /></label>
                    </div>
                    <button className="primary-button" type="submit" disabled={submittingWarranty}>{submittingWarranty ? "Recording..." : "Record warranty"}</button>
                  </form>
                ) : <p className="guest-fine-print">Warranty terms can be recorded after the homeowner accepts the completed work.</p>}
              </section>
              <section className="guest-project-card guest-message-card">
                <p className="kicker">Project messages</p>
                <h2>Keep decisions with the job</h2>
                {(task.messages || []).length ? (
                  <div className="guest-message-feed">
                    {(task.messages || []).map((message) => (
                      <article key={message.id} data-author={message.author_role === "homeowner" ? "homeowner" : "contractor"}>
                        <header><strong>{message.author_label || (message.author_role === "homeowner" ? "Homeowner" : "Contractor")}</strong><time>{formatDateTime(message.created_at)}</time></header>
                        <p>{message.body}</p>
                      </article>
                    ))}
                  </div>
                ) : <p className="muted-copy">No project messages yet.</p>}
                <form className="guest-message-form" onSubmit={submitMessage}>
                  {messageError ? <div className="form-error" role="alert">{messageError}</div> : null}
                  <label className="field full-field"><span>Message the homeowner</span><textarea name="body" rows={4} maxLength={5000} placeholder="Ask about access, materials, timing, or a project decision" required /></label>
                  <button className="primary-button" type="submit" disabled={sendingMessage}>{sendingMessage ? "Sending..." : "Send message"}</button>
                </form>
              </section>
            </div>
          ) : null}
          {!approved ? <p className="guest-fine-print">You do not need to create an account. Keep this private link for your records and status updates.</p> : null}
        </section>
      </GuestPageFrame>
    );
  }

  return (
    <GuestPageFrame>
      <main className="guest-estimate-layout">
        <section className="guest-task-column">
          <p className="kicker">Private estimate request</p>
          <h1>{task.work_request.title}</h1>
          <p className="guest-location">{task.property.city}, {task.property.region}</p>
          <div className="guest-task-meta"><span>{humanize(task.work_request.category)}</span><span>{task.work_request.area}</span><span data-urgency={task.work_request.urgency}>{humanize(task.work_request.urgency)} priority</span></div>
          <section className="guest-task-section"><h2>What the homeowner noticed</h2><p>{task.work_request.description}</p></section>
          {task.work_request.preferred_timing ? <section className="guest-task-section"><h2>Preferred timing</h2><p>{task.work_request.preferred_timing}</p></section> : null}
          <section className="guest-task-section">
            <h2>Photos and documents</h2>
            {task.work_request.withheld_file_count ? <p className="muted-copy">{task.work_request.withheld_file_count === 1 ? "1 file is" : `${task.work_request.withheld_file_count} files are`} shared only with the contractor the homeowner chooses.</p> : null}
            {task.work_request.attachments.length === 0 ? (task.work_request.withheld_file_count ? null : <p className="muted-copy">No files were included.</p>) : <div className="guest-attachments">{task.work_request.attachments.map((attachment) => <a key={attachment.id} href={`${appURL}${attachment.content_path}`} target="_blank" rel="noreferrer"><span>{attachment.content_type.startsWith("image/") ? "Photo" : "Document"}</span><strong>{attachment.file_name}</strong><small>{formatFileSize(attachment.size_bytes)}</small></a>)}</div>}
          </section>
          <p className="guest-privacy-note">For privacy, this page shows only the approximate location. The address appears here if the homeowner approves your estimate.</p>
        </section>

        <section className="guest-form-column">
          <div className="guest-form-heading"><p className="kicker">Your response</p><h2>Prepare an estimate</h2><p>Give the homeowner a clear scope and price they can review without phone tag.</p></div>
          <form className="guest-estimate-form" onSubmit={submitEstimate}>
            {error ? <div className="form-error" role="alert">{error}</div> : null}
            <div className="form-row two-columns"><label className="field"><span>Your name</span><input name="contractor_name" autoComplete="name" required /></label><label className="field"><span>Business name <em>Optional</em></span><input name="business_name" autoComplete="organization" /></label></div>
            <label className="field full-field"><span>Email</span><input name="email" type="email" autoComplete="email" required /><small>The homeowner will use this to follow up about your estimate.</small></label>
            <label className="field full-field"><span>Scope of work</span><textarea name="summary" rows={5} placeholder="Explain what you will repair, replace, or inspect." required /></label>
            <fieldset className="estimate-builder"><legend>Price breakdown</legend>{lines.map((line, index) => <div className={`estimate-builder-row${lines.length === 1 ? " is-single" : ""}`} key={line.id}><label><span>{index === 0 ? "Item" : `Item ${index + 1}`}</span><input value={line.label} onChange={(event) => updateLine(line.id, "label", event.target.value)} required /></label><label><span>Amount</span><span className="money-input"><b>$</b><input value={line.amount} onChange={(event) => updateLine(line.id, "amount", event.target.value)} inputMode="decimal" placeholder="0.00" required /></span></label>{lines.length > 1 ? <button type="button" onClick={() => removeLine(line.id)} aria-label={`Remove item ${index + 1}`}>×</button> : null}</div>)}<div className="estimate-builder-footer"><button type="button" onClick={addLine} disabled={lines.length >= 12}>+ Add line</button><p><span>Estimate total</span><strong>{Number.isNaN(estimateTotal) ? "Check amounts" : formatMoney(estimateTotal)}</strong></p></div></fieldset>
            <label className="field full-field"><span>Availability <em>Optional</em></span><input name="available_timing" placeholder="Tuesday afternoon or within 7 days" /></label>
            <label className="field full-field"><span>Notes or terms <em>Optional</em></span><textarea name="notes" rows={3} placeholder="Warranty, exclusions, payment terms, or questions." /></label>
            <div className="guest-submit"><p>By sending this estimate, you confirm the information is accurate and may be shared with the homeowner.</p><button className="primary-button" type="submit" disabled={submitting}>{submitting ? "Sending estimate..." : Number.isNaN(estimateTotal) || estimateTotal <= 0 ? "Send estimate" : `Send ${formatMoney(estimateTotal)} estimate`}</button></div>
          </form>
        </section>
      </main>
    </GuestPageFrame>
  );
}

function GuestPageFrame({ children }: { children: React.ReactNode }) {
  return <div className="guest-page"><header className="guest-header"><a className="auth-brand" href="/"><span className="brand-name">MyCasa</span><span className="brand-pro">Pro</span></a><p>Home repair, clearly documented</p></header>{children}</div>;
}

function humanize(value: string) {
  const clean = value.replaceAll("-", " ").replaceAll("_", " ").trim();
  if (!clean) return "";
  return clean[0].toUpperCase() + clean.slice(1);
}

function formatMoney(value: number) {
  return new Intl.NumberFormat(undefined, { style: "currency", currency: "USD" }).format(value / 100);
}

function formatFileSize(value: number) {
  if (value < 1024 * 1024) return `${Math.max(1, Math.round(value / 1024))} KB`;
  return `${(value / (1024 * 1024)).toFixed(1)} MB`;
}

function datetimeLocalToISOString(value: FormDataEntryValue | null) {
  const raw = typeof value === "string" ? value.trim() : "";
  if (!raw) return "";
  const parsed = new Date(raw);
  return Number.isNaN(parsed.getTime()) ? "" : parsed.toISOString();
}

function formatDateTime(value: string) {
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return value;
  return new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" }).format(parsed);
}
