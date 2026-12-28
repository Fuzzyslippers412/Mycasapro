"use client";

import Link from "next/link";
import { FormEvent, useCallback, useEffect, useState } from "react";
import { useAuth } from "@/components/auth-context";
import { EmptyState } from "@/components/empty-state";
import { Panel } from "@/components/panel";
import { apiFetch, appURL } from "@/lib/api";
import type { Estimate, Invoice, PaymentAttempt, ProjectDetail, ProjectMessage } from "@/lib/types";

type Props = {
  role: "homeowner" | "contractor";
  projectID: string;
};

const maxCompletionEvidenceFiles = 5;
const maxCompletionEvidenceBytes = 10 * 1024 * 1024;
const allowedCompletionEvidenceTypes = new Set([
  "image/jpeg",
  "image/png",
  "image/webp",
  "image/heic",
  "image/heif",
  "application/pdf",
]);
const allowedCompletionEvidenceExtensions = new Set(["jpg", "jpeg", "png", "webp", "heic", "heif", "pdf"]);

function validateCompletionEvidence(files: File[], existingCount = 0, requireSelection = false) {
  if (requireSelection && files.length === 0) {
    return "Choose at least one photo or document to upload.";
  }
  if (existingCount + files.length > maxCompletionEvidenceFiles) {
    return `A completion handoff can contain up to ${maxCompletionEvidenceFiles} files.`;
  }
  const invalidFile = files.find((file) => {
    const extension = file.name.split(".").pop()?.toLowerCase() || "";
    const allowedType = allowedCompletionEvidenceTypes.has(file.type.toLowerCase());
    return file.size > maxCompletionEvidenceBytes || (!allowedType && !allowedCompletionEvidenceExtensions.has(extension));
  });
  if (invalidFile) {
    return `${invalidFile.name} must be a JPEG, PNG, WebP, HEIC, or PDF no larger than 10 MB.`;
  }
  return null;
}

function moneyInputToCents(value: FormDataEntryValue | null) {
  const raw = typeof value === "string" ? value.trim() : "";
  if (raw === "") {
    return 0;
  }

  const parsed = Number(raw);
  if (!Number.isFinite(parsed) || parsed < 0) {
    return Number.NaN;
  }

  return Math.round(parsed * 100);
}

function datetimeLocalToISOString(value: FormDataEntryValue | null) {
  const raw = typeof value === "string" ? value.trim() : "";
  if (raw === "") {
    return "";
  }

  const parsed = new Date(raw);
  if (Number.isNaN(parsed.getTime())) {
    return "";
  }

  return parsed.toISOString();
}

function formatMoney(cents: number) {
  return new Intl.NumberFormat("en-US", {
    style: "currency",
    currency: "USD",
  }).format(cents / 100);
}

function formatTimestamp(value?: string) {
  if (!value) {
    return "";
  }
  return new Date(value).toLocaleString();
}

function latestPendingEstimate(estimates: Estimate[]) {
  return estimates.find((estimate) => estimate.status === "sent") || null;
}

function nextUpcomingAppointment(project: ProjectDetail) {
  const now = Date.now();
  const upcoming = project.appointments.filter(
    (appointment) => appointment.status === "scheduled" && new Date(appointment.ends_at).getTime() >= now,
  ).sort(
    (a, b) => new Date(a.starts_at).getTime() - new Date(b.starts_at).getTime(),
  );
  return upcoming[0] || null;
}

function totalOutstandingBalance(invoices: Invoice[]) {
  return invoices.reduce((sum, invoice) => sum + invoice.outstanding_amount_cents, 0);
}

function totalPaidAmount(invoices: Invoice[]) {
  return invoices.reduce((sum, invoice) => sum + invoice.amount_paid_cents, 0);
}

function approvedScopeValue(project: ProjectDetail) {
  const approvedEstimate = project.estimates.find((estimate) => estimate.status === "approved");
  const approvedChanges = (project.change_orders || [])
    .filter((changeOrder) => changeOrder.status === "approved")
    .reduce((sum, changeOrder) => sum + changeOrder.total_delta_cents, 0);
  return (approvedEstimate?.total_amount_cents || 0) + approvedChanges;
}

function approvedInvoiceSources(project: ProjectDetail) {
  const used = new Map<string, number>();
  for (const invoice of project.invoices) {
    for (const allocation of invoice.allocations || []) {
      const key = `${allocation.source_type}:${allocation.source_id}`;
      used.set(key, (used.get(key) || 0) + allocation.amount_cents);
    }
  }
  const sources: Array<{
    type: "estimate" | "change_order";
    id: string;
    label: string;
    approvedCents: number;
  }> = project.estimates
    .filter((estimate) => estimate.status === "approved")
    .map((estimate) => ({
      type: "estimate" as const,
      id: estimate.id,
      label: estimate.summary,
      approvedCents: estimate.total_amount_cents,
    }));
  for (const changeOrder of project.change_orders || []) {
    if (changeOrder.status === "approved") {
      sources.push({
        type: "change_order",
        id: changeOrder.id,
        label: changeOrder.summary,
        approvedCents: changeOrder.total_delta_cents,
      });
    }
  }
  return sources.map((source) => ({
    ...source,
    remainingCents: Math.max(0, source.approvedCents - (used.get(`${source.type}:${source.id}`) || 0)),
  }));
}

function authorLabel(message: ProjectMessage) {
  if (message.author_label) {
    return message.author_label;
  }
  if (message.author_role === "homeowner") {
    return "Homeowner";
  }
  return "Contractor";
}

export function ProjectWorkspaceView({ role, projectID }: Props) {
  const { user } = useAuth();
  const [project, setProject] = useState<ProjectDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [savingEstimate, setSavingEstimate] = useState(false);
  const [savingChangeOrder, setSavingChangeOrder] = useState(false);
  const [savingAppointment, setSavingAppointment] = useState(false);
  const [savingInvoice, setSavingInvoice] = useState(false);
  const [savingMessage, setSavingMessage] = useState(false);
  const [savingCompletionClaim, setSavingCompletionClaim] = useState(false);
  const [savingWarranty, setSavingWarranty] = useState(false);
  const [startingWork, setStartingWork] = useState(false);
  const [savingWorkUpdate, setSavingWorkUpdate] = useState(false);
  const [decisioningCompletionClaimID, setDecisioningCompletionClaimID] = useState<string | null>(null);
  const [uploadingCompletionClaimID, setUploadingCompletionClaimID] = useState<string | null>(null);
  const [completionDecisionNotes, setCompletionDecisionNotes] = useState<Record<string, string>>({});
  const [payingInvoiceID, setPayingInvoiceID] = useState<string | null>(null);
  const [payingOnlineInvoiceID, setPayingOnlineInvoiceID] = useState<string | null>(null);
  const [providerPaymentsEnabled, setProviderPaymentsEnabled] = useState(false);
  const [paymentNotice, setPaymentNotice] = useState<string | null>(null);
  const [decisioningEstimateID, setDecisioningEstimateID] = useState<string | null>(null);
  const [decisioningChangeOrderID, setDecisioningChangeOrderID] = useState<string | null>(null);
  const [changeOrderDecisionNotes, setChangeOrderDecisionNotes] = useState<Record<string, string>>({});
  const [decisioningAppointmentID, setDecisioningAppointmentID] = useState<string | null>(null);
  const [cancellingAppointmentID, setCancellingAppointmentID] = useState<string | null>(null);
  const [appointmentDecisionNotes, setAppointmentDecisionNotes] = useState<Record<string, string>>({});
  const [loadError, setLoadError] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);

  const viewerID = user.id;
  const endpoint =
    role === "homeowner"
      ? `/api/v1/homeowners/${viewerID}/projects/${projectID}`
      : `/api/v1/contractors/${viewerID}/projects/${projectID}`;

  const loadProject = useCallback(async (background = false) => {
    if (!background) {
      setLoading(true);
      setLoadError(null);
    }
    try {
      const response = await apiFetch(endpoint, {
        headers: {
          Accept: "application/json",
        },
      });
      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as { message?: string } | null;
        throw new Error(payload?.message || `project request failed with ${response.status}`);
      }
      setProject((await response.json()) as ProjectDetail);
    } catch (err) {
      if (!background) setLoadError(err instanceof Error ? err.message : "Unable to load project");
    } finally {
      if (!background) setLoading(false);
    }
  }, [endpoint]);

  useEffect(() => {
    void loadProject();
    const refresh = () => {
      if (document.visibilityState === "visible") void loadProject(true);
    };
    const interval = window.setInterval(refresh, 15_000);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      window.clearInterval(interval);
      document.removeEventListener("visibilitychange", refresh);
    };
  }, [loadProject]);

  useEffect(() => {
    if (role !== "homeowner") return;
    void apiFetch("/api/v1/meta")
      .then(async (response) => response.ok ? response.json() as Promise<{ provider_payments?: boolean }> : null)
      .then((meta) => setProviderPaymentsEnabled(Boolean(meta?.provider_payments)))
      .catch(() => setProviderPaymentsEnabled(false));
  }, [role]);

  useEffect(() => {
    if (role !== "homeowner") return;
    const paymentReturn = new URLSearchParams(window.location.search).get("payment");
    if (paymentReturn === "return") {
      setPaymentNotice("Payment submitted. MyCasaPro is waiting for the signed provider confirmation before changing the invoice balance.");
      void loadProject(true);
      window.history.replaceState(null, "", window.location.pathname);
    } else if (paymentReturn === "cancelled") {
      setPaymentNotice("Online payment was canceled. The invoice balance was not changed.");
      window.history.replaceState(null, "", window.location.pathname);
    }
  }, [loadProject, role]);

  async function handleStartWork() {
    if (!project || role !== "contractor") return;
    setStartingWork(true);
    setActionError(null);
    try {
      const response = await apiFetch(`/api/v1/contractors/${user.id}/projects/${project.item.project.id}/start`, { method: "POST" });
      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as { message?: string } | null;
        throw new Error(payload?.message || `project start failed with ${response.status}`);
      }
      await loadProject(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Unable to start this work");
    } finally {
      setStartingWork(false);
    }
  }

  async function handleCreateWorkUpdate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!project || role !== "contractor") return;
    const form = event.currentTarget;
    const formData = new FormData(form);
    const kind = project.item.project.status === "blocked" ? "resumed" : String(formData.get("kind") || "progress");
    const summary = String(formData.get("summary") || "").trim();
    if (!summary) {
      setActionError(kind === "blocked" ? "Explain what is blocking the work." : "Add a clear work update.");
      return;
    }
    setSavingWorkUpdate(true);
    setActionError(null);
    try {
      const response = await apiFetch(`/api/v1/contractors/${user.id}/projects/${project.item.project.id}/work-updates`, {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/json" },
        body: JSON.stringify({ kind, summary }),
      });
      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as { message?: string } | null;
        throw new Error(payload?.message || `work update failed with ${response.status}`);
      }
      form.reset();
      await loadProject(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Unable to save this work update");
    } finally {
      setSavingWorkUpdate(false);
    }
  }

  async function handleCreateEstimate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!project) {
      return;
    }

    const form = event.currentTarget;
    const formData = new FormData(form);
    const laborCents = moneyInputToCents(formData.get("labor_amount"));
    const materialsCents = moneyInputToCents(formData.get("materials_amount"));
    const additionalCents = moneyInputToCents(formData.get("additional_amount"));
    const depositCents = moneyInputToCents(formData.get("deposit_amount"));
    const additionalLabel = String(formData.get("additional_label") || "").trim();

    if ([laborCents, materialsCents, additionalCents, depositCents].some((value) => Number.isNaN(value))) {
      setActionError("Money fields must contain valid positive numbers.");
      return;
    }

    if (additionalLabel && additionalCents <= 0) {
      setActionError("If you add an extra line item label, give it a dollar amount too.");
      return;
    }

    const lineItems = [
      laborCents > 0 ? { label: "Labor", amount_cents: laborCents } : null,
      materialsCents > 0 ? { label: "Materials", amount_cents: materialsCents } : null,
      additionalLabel && additionalCents > 0 ? { label: additionalLabel, amount_cents: additionalCents } : null,
    ].filter((item): item is { label: string; amount_cents: number } => item !== null);

    if (lineItems.length === 0) {
      setActionError("Add at least one priced line item before sending the estimate.");
      return;
    }

    setSavingEstimate(true);
    setActionError(null);
    try {
      const response = await apiFetch(`/api/v1/contractors/${user.id}/projects/${project.item.project.id}/estimates`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Accept: "application/json",
        },
        body: JSON.stringify({
          summary: formData.get("summary"),
          notes: formData.get("notes"),
          deposit_amount_cents: depositCents,
          line_items: lineItems,
        }),
      });
      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as { message?: string } | null;
        throw new Error(payload?.message || `estimate create failed with ${response.status}`);
      }
      form.reset();
      await loadProject(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Unable to send estimate");
    } finally {
      setSavingEstimate(false);
    }
  }

  async function handleEstimateDecision(estimateID: string, decision: "approve" | "reject") {
    if (!project) {
      return;
    }

    setDecisioningEstimateID(estimateID);
    setActionError(null);
    try {
      const response = await apiFetch(
        `/api/v1/homeowners/${user.id}/projects/${project.item.project.id}/estimates/${estimateID}/${decision}`,
        {
          method: "POST",
          headers: {
            Accept: "application/json",
          },
        },
      );
      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as { message?: string } | null;
        throw new Error(payload?.message || `estimate ${decision} failed with ${response.status}`);
      }
      await loadProject(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Unable to update estimate");
    } finally {
      setDecisioningEstimateID(null);
    }
  }

  async function handleCreateChangeOrder(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!project || role !== "contractor") return;
    const form = event.currentTarget;
    const formData = new FormData(form);
    const laborCents = moneyInputToCents(formData.get("change_labor_amount"));
    const materialsCents = moneyInputToCents(formData.get("change_materials_amount"));
    const additionalCents = moneyInputToCents(formData.get("change_additional_amount"));
    const additionalLabel = String(formData.get("change_additional_label") || "").trim();
    if ([laborCents, materialsCents, additionalCents].some((value) => Number.isNaN(value))) {
      setActionError("Change-order amounts must be valid positive numbers.");
      return;
    }
    if (additionalLabel && additionalCents <= 0) {
      setActionError("Give the additional change-order item a dollar amount.");
      return;
    }
    const lineItems = [
      laborCents > 0 ? { label: "Additional labor", amount_cents: laborCents } : null,
      materialsCents > 0 ? { label: "Additional materials", amount_cents: materialsCents } : null,
      additionalLabel && additionalCents > 0 ? { label: additionalLabel, amount_cents: additionalCents } : null,
    ].filter((item): item is { label: string; amount_cents: number } => item !== null);
    if (!lineItems.length) {
      setActionError("Add at least one priced item to the change order.");
      return;
    }
    setSavingChangeOrder(true);
    setActionError(null);
    try {
      const response = await apiFetch(`/api/v1/contractors/${user.id}/projects/${project.item.project.id}/change-orders`, {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/json" },
        body: JSON.stringify({
          summary: formData.get("change_summary"),
          reason: formData.get("change_reason"),
          line_items: lineItems,
        }),
      });
      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as { message?: string } | null;
        throw new Error(payload?.message || `change order failed with ${response.status}`);
      }
      form.reset();
      await loadProject(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Unable to send the change order");
    } finally {
      setSavingChangeOrder(false);
    }
  }

  async function handleChangeOrderDecision(changeOrderID: string, decision: "approve" | "reject") {
    if (!project || role !== "homeowner") return;
    const note = (changeOrderDecisionNotes[changeOrderID] || "").trim();
    if (decision === "reject" && !note) {
      setActionError("Explain why the added work is being declined.");
      return;
    }
    setDecisioningChangeOrderID(changeOrderID);
    setActionError(null);
    try {
      const response = await apiFetch(
        `/api/v1/homeowners/${user.id}/projects/${project.item.project.id}/change-orders/${changeOrderID}/${decision}`,
        {
          method: "POST",
          headers: { "Content-Type": "application/json", Accept: "application/json" },
          body: JSON.stringify({ note }),
        },
      );
      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as { message?: string } | null;
        throw new Error(payload?.message || `change order ${decision} failed with ${response.status}`);
      }
      setChangeOrderDecisionNotes((current) => {
        const next = { ...current };
        delete next[changeOrderID];
        return next;
      });
      await loadProject(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Unable to decide this change order");
    } finally {
      setDecisioningChangeOrderID(null);
    }
  }

  async function handleCreateAppointment(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!project) {
      return;
    }

    const form = event.currentTarget;
    const formData = new FormData(form);
    const startsAt = datetimeLocalToISOString(formData.get("starts_at"));
    const endsAt = datetimeLocalToISOString(formData.get("ends_at"));

    if (!startsAt || !endsAt) {
      setActionError("Enter a valid visit start and end time.");
      return;
    }

    setSavingAppointment(true);
    setActionError(null);
    try {
      const response = await apiFetch(
        `/api/v1/contractors/${user.id}/projects/${project.item.project.id}/appointments`,
        {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            Accept: "application/json",
          },
          body: JSON.stringify({
            title: formData.get("title"),
            notes: formData.get("notes"),
            starts_at: startsAt,
            ends_at: endsAt,
          }),
        },
      );
      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as { message?: string } | null;
        throw new Error(payload?.message || `appointment create failed with ${response.status}`);
      }
      form.reset();
      await loadProject(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Unable to schedule visit");
    } finally {
      setSavingAppointment(false);
    }
  }

  async function handleAppointmentDecision(appointmentID: string, decision: "approve" | "decline") {
    if (!project) {
      return;
    }

    setDecisioningAppointmentID(appointmentID);
    setActionError(null);
    try {
      const response = await apiFetch(
        `/api/v1/homeowners/${user.id}/projects/${project.item.project.id}/appointments/${appointmentID}/${decision}`,
        {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            Accept: "application/json",
          },
          body: JSON.stringify({ note: appointmentDecisionNotes[appointmentID] || "" }),
        },
      );
      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as { message?: string } | null;
        throw new Error(payload?.message || `visit ${decision} failed with ${response.status}`);
      }
      setAppointmentDecisionNotes((current) => {
        const next = { ...current };
        delete next[appointmentID];
        return next;
      });
      await loadProject(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Unable to update visit proposal");
    } finally {
      setDecisioningAppointmentID(null);
    }
  }

  async function handleCancelAppointment(appointmentID: string) {
    if (!project) {
      return;
    }
    setCancellingAppointmentID(appointmentID);
    setActionError(null);
    const actorPath = role === "homeowner" ? "homeowners" : "contractors";
    try {
      const response = await apiFetch(
        `/api/v1/${actorPath}/${user.id}/projects/${project.item.project.id}/appointments/${appointmentID}/cancel`,
        {
          method: "POST",
          headers: { "Content-Type": "application/json", Accept: "application/json" },
          body: JSON.stringify({ note: appointmentDecisionNotes[appointmentID] || "" }),
        },
      );
      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as { message?: string } | null;
        throw new Error(payload?.message || `visit cancellation failed with ${response.status}`);
      }
      setAppointmentDecisionNotes((current) => {
        const next = { ...current };
        delete next[appointmentID];
        return next;
      });
      await loadProject(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Unable to cancel visit");
    } finally {
      setCancellingAppointmentID(null);
    }
  }

  async function handleCreateInvoice(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!project) {
      return;
    }

    const form = event.currentTarget;
    const formData = new FormData(form);
    const dueAt = datetimeLocalToISOString(formData.get("due_at"));
		const allocations = approvedInvoiceSources(project).map((source) => ({
			source_type: source.type,
			source_id: source.id,
			amount_cents: moneyInputToCents(formData.get(`allocation:${source.type}:${source.id}`)),
		})).filter((allocation) => allocation.amount_cents > 0);
		const amountCents = allocations.reduce((sum, allocation) => sum + allocation.amount_cents, 0);

		if (allocations.length === 0 || amountCents <= 0) {
			setActionError("Allocate at least part of the invoice to approved scope.");
      return;
    }
    if (!dueAt) {
      setActionError("Choose a valid invoice due date.");
      return;
    }

    setSavingInvoice(true);
    setActionError(null);
    try {
      const response = await apiFetch(`/api/v1/contractors/${user.id}/projects/${project.item.project.id}/invoices`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Accept: "application/json",
        },
        body: JSON.stringify({
          summary: formData.get("summary"),
          notes: formData.get("notes"),
          amount_cents: amountCents,
          due_at: dueAt,
					allocations,
        }),
      });
      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as { message?: string } | null;
        throw new Error(payload?.message || `invoice create failed with ${response.status}`);
      }
      form.reset();
      await loadProject(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Unable to create invoice");
    } finally {
      setSavingInvoice(false);
    }
  }

  async function handleRecordInvoicePayment(event: FormEvent<HTMLFormElement>, invoiceID: string) {
    event.preventDefault();
    if (!project) {
      return;
    }

    const form = event.currentTarget;
    const formData = new FormData(form);
    const amountCents = moneyInputToCents(formData.get("amount"));

    if (Number.isNaN(amountCents) || amountCents <= 0) {
      setActionError("Payment amount must be a valid positive number.");
      return;
    }

    setPayingInvoiceID(invoiceID);
    setActionError(null);
    try {
      const response = await apiFetch(
        `/api/v1/homeowners/${user.id}/projects/${project.item.project.id}/invoices/${invoiceID}/payments`,
        {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
            Accept: "application/json",
          },
          body: JSON.stringify({
            amount_cents: amountCents,
						method: formData.get("method"),
						reference: formData.get("reference"),
            note: formData.get("note"),
          }),
        },
      );
      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as { message?: string } | null;
        throw new Error(payload?.message || `payment failed with ${response.status}`);
      }
      form.reset();
      await loadProject(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Unable to record payment");
    } finally {
      setPayingInvoiceID(null);
    }
  }

  async function handleOnlineInvoicePayment(invoiceID: string) {
    if (!project) return;
    setPayingOnlineInvoiceID(invoiceID);
    setActionError(null);
    setPaymentNotice(null);
    try {
      const response = await apiFetch(
        `/api/v1/homeowners/${user.id}/projects/${project.item.project.id}/invoices/${invoiceID}/checkout`,
        { method: "POST" },
      );
      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as { message?: string } | null;
        throw new Error(payload?.message || `checkout failed with ${response.status}`);
      }
      const attempt = (await response.json()) as PaymentAttempt;
      if (!attempt.checkout_url) throw new Error("The payment provider did not return a checkout link.");
      const checkoutURL = new URL(attempt.checkout_url);
      if (checkoutURL.protocol !== "https:") throw new Error("The payment provider returned an unsafe checkout link.");
      window.location.assign(checkoutURL.toString());
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Unable to start online payment");
      setPayingOnlineInvoiceID(null);
    }
  }

  async function handleCreateMessage(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!project) {
      return;
    }

    const form = event.currentTarget;
    const formData = new FormData(form);
    const body = String(formData.get("body") || "").trim();
    const visibility = role === "contractor" ? String(formData.get("visibility") || "shared") : "shared";

    if (!body) {
      setActionError("Message body is required.");
      return;
    }

    setSavingMessage(true);
    setActionError(null);
    try {
      const endpoint =
        role === "homeowner"
          ? `/api/v1/homeowners/${user.id}/projects/${project.item.project.id}/messages`
          : `/api/v1/contractors/${user.id}/projects/${project.item.project.id}/messages`;

      const response = await apiFetch(endpoint, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          Accept: "application/json",
        },
        body: JSON.stringify({
          body,
          visibility,
        }),
      });
      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as { message?: string } | null;
        throw new Error(payload?.message || `message create failed with ${response.status}`);
      }
      form.reset();
      await loadProject(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Unable to send message");
    } finally {
      setSavingMessage(false);
    }
  }

  async function handleCreateCompletionClaim(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!project) {
      return;
    }
    const form = event.currentTarget;
    const formData = new FormData(form);
    const summary = String(formData.get("summary") || "").trim();
    const evidence = formData
      .getAll("evidence")
      .filter((value): value is File => value instanceof File && value.size > 0);
    if (!summary) {
      setActionError("Describe the completed work before submitting it for review.");
      return;
    }
    const evidenceError = validateCompletionEvidence(evidence);
    if (evidenceError) {
      setActionError(evidenceError);
      return;
    }
    setSavingCompletionClaim(true);
    setActionError(null);
    try {
      const response = await apiFetch(
        `/api/v1/contractors/${user.id}/projects/${project.item.project.id}/completion-claims`,
        {
          method: "POST",
          headers: { "Content-Type": "application/json", Accept: "application/json" },
          body: JSON.stringify({ summary }),
        },
      );
      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as { message?: string } | null;
        throw new Error(payload?.message || `completion submission failed with ${response.status}`);
      }
      const claim = (await response.json()) as { id: string };
      for (const file of evidence) {
        await uploadCompletionEvidence(project.item.project.id, claim.id, file);
      }
      form.reset();
      await loadProject(true);
    } catch (err) {
      await loadProject(true);
      setActionError(err instanceof Error ? err.message : "Unable to submit work for review");
    } finally {
      setSavingCompletionClaim(false);
    }
  }

  async function handleUploadCompletionEvidence(event: FormEvent<HTMLFormElement>, claimID: string) {
    event.preventDefault();
    if (!project) {
      return;
    }
    const form = event.currentTarget;
    const files = new FormData(form)
      .getAll("evidence")
      .filter((value): value is File => value instanceof File && value.size > 0);
    const currentClaim = project.completion_claims.find((claim) => claim.id === claimID);
    const evidenceError = validateCompletionEvidence(files, currentClaim?.attachments?.length || 0, true);
    if (evidenceError) {
      setActionError(evidenceError);
      return;
    }
    setUploadingCompletionClaimID(claimID);
    setActionError(null);
    try {
      for (const file of files) {
        await uploadCompletionEvidence(project.item.project.id, claimID, file);
      }
      form.reset();
      await loadProject(true);
    } catch (err) {
      await loadProject(true);
      setActionError(err instanceof Error ? err.message : "Unable to upload completion evidence");
    } finally {
      setUploadingCompletionClaimID(null);
    }
  }

  async function uploadCompletionEvidence(activeProjectID: string, claimID: string, file: File) {
    const body = new FormData();
    body.append("file", file);
    const response = await apiFetch(
      `/api/v1/contractors/${user.id}/projects/${activeProjectID}/completion-claims/${claimID}/attachments`,
      { method: "POST", body },
    );
    if (!response.ok) {
      const payload = (await response.json().catch(() => null)) as { message?: string } | null;
      throw new Error(payload?.message || `evidence upload failed with ${response.status}`);
    }
  }

  async function handleCompletionClaimDecision(claimID: string, decision: "accept" | "reject") {
	  if (!project) {
	    return;
	  }
	  const note = (completionDecisionNotes[claimID] || "").trim();
	  if (decision === "reject" && !note) {
	    setActionError("Add a note explaining what still needs attention.");
	    return;
	  }
	  setDecisioningCompletionClaimID(claimID);
	  setActionError(null);
	  try {
	    const response = await apiFetch(
	      `/api/v1/homeowners/${user.id}/projects/${project.item.project.id}/completion-claims/${claimID}/${decision}`,
	      {
	        method: "POST",
	        headers: { "Content-Type": "application/json", Accept: "application/json" },
	        body: JSON.stringify({ note }),
	      },
	    );
	    if (!response.ok) {
	      const payload = (await response.json().catch(() => null)) as { message?: string } | null;
	      throw new Error(payload?.message || `completion ${decision} failed with ${response.status}`);
	    }
	    setCompletionDecisionNotes((current) => {
	      const next = { ...current };
	      delete next[claimID];
	      return next;
	    });
	    await loadProject(true);
	  } catch (err) {
	    setActionError(err instanceof Error ? err.message : "Unable to review completed work");
	  } finally {
	    setDecisioningCompletionClaimID(null);
	  }
  }

  async function handleCreateWarranty(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!project || role !== "contractor") return;
    const form = event.currentTarget;
    const formData = new FormData(form);
    const startsAt = datetimeLocalToISOString(formData.get("warranty_starts_at"));
    const rawExpiresAt = String(formData.get("warranty_expires_at") || "").trim();
    const expiresAt = rawExpiresAt ? datetimeLocalToISOString(rawExpiresAt) : null;
    if (!startsAt || (rawExpiresAt && !expiresAt)) {
      setActionError("Enter valid warranty dates.");
      return;
    }
    setSavingWarranty(true);
    setActionError(null);
    try {
      const response = await apiFetch(`/api/v1/contractors/${user.id}/projects/${project.item.project.id}/warranties`, {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/json" },
        body: JSON.stringify({
          title: formData.get("warranty_title"),
          terms: formData.get("warranty_terms"),
          starts_at: startsAt,
          expires_at: expiresAt,
        }),
      });
      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as { message?: string } | null;
        throw new Error(payload?.message || `warranty creation failed with ${response.status}`);
      }
      form.reset();
      await loadProject(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Unable to issue this warranty");
    } finally {
      setSavingWarranty(false);
    }
  }

  if (loading) {
    return (
      <Panel title="Loading project" description="Pulling the latest workspace state from the backend.">
        <p className="metric-caption">Just a moment...</p>
      </Panel>
    );
  }

  if (loadError || !project) {
    return (
      <Panel title="Project unavailable" description="The shared workspace could not be loaded right now.">
        <EmptyState
          title="Project not ready"
          body={loadError || "This project could not be found for the current viewer."}
          cta="Go back and refresh the dashboard"
        />
      </Panel>
    );
  }

  const backHref = role === "homeowner" ? "/homeowner" : "/contractor";
  const pendingEstimate = latestPendingEstimate(project.estimates);
  const upcomingAppointment = nextUpcomingAppointment(project);
  const outstandingBalance = totalOutstandingBalance(project.invoices);
  const paidToDate = totalPaidAmount(project.invoices);
	const completionClaims = project.completion_claims || [];
	const workUpdates = project.work_updates || [];
	const changeOrders = project.change_orders || [];
	const warranties = project.warranties || [];
	const pendingChangeOrder = changeOrders.find((changeOrder) => changeOrder.status === "proposed") || null;
	const pendingCompletionClaim = completionClaims.find((claim) => claim.status === "submitted") || null;
	const invoiceSources = approvedInvoiceSources(project);
	const remainingApprovedScope = Math.max(0, approvedScopeValue(project) - project.invoices.reduce((sum, invoice) => sum + invoice.amount_cents, 0));
	const canStartWork = role === "contractor" && ["approved", "scheduled"].includes(project.item.project.status);
	const canSubmitCompletion = project.item.project.status === "in_progress" && !pendingChangeOrder;
	const canProposeChangeOrder = role === "contractor" && ["approved", "scheduled", "in_progress", "blocked"].includes(project.item.project.status);

  return (
    <div className="dashboard-stack">
      {actionError ? <div className="error-banner">Action issue: {actionError}</div> : null}
      {paymentNotice ? <div className="form-notice" role="status"><span>{paymentNotice}</span><button type="button" onClick={() => setPaymentNotice(null)}>Dismiss</button></div> : null}

      <Panel
        title={project.item.project.title}
        description={`${project.item.property.label} · ${project.item.property.city}, ${project.item.property.region}`}
      >
        <div className="project-header-row">
          <span className={`status-pill status-${project.item.project.status}`}>{project.item.project.status}</span>
          <div className="inline-actions">
            {canStartWork ? <button className="button button-primary" type="button" onClick={() => void handleStartWork()} disabled={startingWork}>{startingWork ? "Starting..." : "Start work"}</button> : null}
            <Link className="button button-secondary" href={backHref}>Back to dashboard</Link>
          </div>
        </div>
      </Panel>

      <section className="stats-grid project-stats-grid">
		<Panel title="Approved scope" description="The approved estimate plus every approved change order.">
		  <p className="metric-value">
			{project.estimates.some((estimate) => estimate.status === "approved") ? formatMoney(approvedScopeValue(project)) : "--"}
		  </p>
		  <p className="metric-caption">
			{changeOrders.filter((changeOrder) => changeOrder.status === "approved").length
			  ? `${changeOrders.filter((changeOrder) => changeOrder.status === "approved").length} approved scope change(s)`
			  : "No approved scope changes."}
		  </p>
		</Panel>

        <Panel title="Next visit" description="The next homeowner-confirmed time someone is expected on site.">
          <p className="metric-value">{upcomingAppointment ? formatTimestamp(upcomingAppointment.starts_at) : "--"}</p>
          <p className="metric-caption">
            {upcomingAppointment ? upcomingAppointment.title : "No appointment scheduled yet."}
          </p>
        </Panel>

        <Panel title="Outstanding balance" description="What is still open and waiting to be paid.">
          <p className="metric-value">{formatMoney(outstandingBalance)}</p>
          <p className="metric-caption">
            {outstandingBalance > 0
              ? `${project.invoices.filter((invoice) => invoice.outstanding_amount_cents > 0).length} invoice(s) still open`
              : "All invoices are fully paid."}
          </p>
        </Panel>

        <Panel title="Paid to date" description="Everything already recorded against this project.">
          <p className="metric-value">{formatMoney(paidToDate)}</p>
          <p className="metric-caption">
            {project.invoices.length > 0 ? `${project.invoices.length} invoice(s) issued so far` : "No billing activity yet."}
          </p>
        </Panel>
		  </section>

		  <section className="feature-grid two-up">
        <Panel title="Work status" description="Contractor progress and blockers stay visible to everyone on the job.">
          {project.item.project.status === "blocked" ? (
            <div className="card-list">
              <article className="mini-card">
                <div className="mini-card-topline"><h3>Work is blocked</h3><span className="status-pill status-blocked">Attention needed</span></div>
                <p>{workUpdates.find((update) => update.kind === "blocked")?.summary || "The contractor reported a blocker."}</p>
              </article>
            </div>
          ) : project.item.project.status === "in_progress" ? (
            <div className="card-list"><article className="mini-card"><h3>Work is in progress</h3><p>{project.item.project.started_at ? `Started ${formatTimestamp(project.item.project.started_at)}.` : "The contractor has started the approved scope."}</p></article></div>
          ) : (
            <EmptyState title="No active work yet" body="Progress updates become available after the contractor starts the approved work." />
          )}
        </Panel>

        {role === "contractor" && ["in_progress", "blocked"].includes(project.item.project.status) ? (
          <Panel title={project.item.project.status === "blocked" ? "Resume work" : "Post a work update"} description={project.item.project.status === "blocked" ? "Explain what changed so the homeowner knows the blocker is resolved." : "Record real progress or flag a blocker before it becomes a surprise."}>
            <form className="stack-form" onSubmit={handleCreateWorkUpdate}>
              {project.item.project.status === "in_progress" ? (
                <label>
                  Update type
                  <select name="kind" defaultValue="progress">
                    <option value="progress">Progress update</option>
                    <option value="blocked">Work is blocked</option>
                  </select>
                </label>
              ) : null}
              <textarea name="summary" rows={4} maxLength={5000} placeholder={project.item.project.status === "blocked" ? "What resolved the blocker, and what happens next?" : "What changed, what was completed, or what is needed?"} required />
              <button className="button button-primary" type="submit" disabled={savingWorkUpdate}>{savingWorkUpdate ? "Saving..." : project.item.project.status === "blocked" ? "Resume work" : "Save update"}</button>
            </form>
          </Panel>
        ) : (
          <Panel title="Latest field updates" description="A running record between visits and final completion.">
            {workUpdates.length ? (
              <div className="card-list">
                {workUpdates.slice(0, 4).map((update) => <article className="mini-card" key={update.id}><div className="mini-card-topline"><h3>{update.kind === "blocked" ? "Blocker reported" : update.kind === "resumed" ? "Work resumed" : "Progress update"}</h3><span className={`status-pill status-${update.kind}`}>{update.kind}</span></div><p>{update.summary}</p><p className="metric-caption">{formatTimestamp(update.created_at)}</p></article>)}
              </div>
            ) : <EmptyState title="No field updates yet" body="Contractor updates will appear here after work starts." />}
          </Panel>
        )}
      </section>

      <section className="feature-grid two-up">
        <Panel title="Scope origin" description="How this project started.">
          {project.item.work_request ? (
            <div className="card-list">
              <article className="mini-card">
                <h3>{project.item.work_request.title}</h3>
                <p>
                  {project.item.work_request.category} · {project.item.work_request.area} · {project.item.work_request.urgency}
                </p>
                <p>{project.item.work_request.description}</p>
                {project.item.work_request.preferred_timing ? (
                  <p>Preferred timing: {project.item.work_request.preferred_timing}</p>
                ) : null}
                {project.item.work_request.attachments?.length ? (
                  <div className="job-evidence" aria-label="Repair attachments">
                    <strong>Photos and documents</strong>
                    <div className="attachment-links">
                      {project.item.work_request.attachments.map((attachment) => (
                        <a key={attachment.id} href={`${appURL}/api/v1/${role === "homeowner" ? "homeowners" : "contractors"}/${user.id}/work-requests/${project.item.work_request!.id}/attachments/${attachment.id}`} target="_blank" rel="noreferrer">
                          {attachment.content_type.startsWith("image/") ? "Photo" : "PDF"}: {attachment.file_name}
                        </a>
                      ))}
                    </div>
                  </div>
                ) : null}
              </article>
            </div>
          ) : (
            <EmptyState
              title="No linked request"
              body="This project does not currently have the original homeowner request attached."
            />
          )}
        </Panel>

        <Panel title="Property context" description="The home and address this work belongs to.">
          <div className="card-list">
            <article className="mini-card">
              <h3>{project.item.property.label}</h3>
              <p>
                {project.item.property.address_line_1}
                <br />
                {project.item.property.city}, {project.item.property.region} {project.item.property.postal_code}
              </p>
            </article>
          </div>
        </Panel>
      </section>

      <section className="feature-grid two-up">
        <Panel
          title="Estimate workspace"
          description="Shared pricing, deposit terms, and approval history stay attached to the job."
        >
          {project.estimates.length === 0 ? (
            <EmptyState
              title="No estimate yet"
              body={
                role === "contractor"
                  ? "Send the first structured estimate so the homeowner can approve work without calls or side-texts."
                  : "Once the contractor sends pricing, it will show up here with line items and approval controls."
              }
            />
          ) : (
            <div className="card-list">
              {project.estimates.map((estimate) => (
                <article className="mini-card" key={estimate.id}>
                  <div className="mini-card-topline">
                    <h3>{estimate.summary}</h3>
                    <span className={`status-pill status-${estimate.status}`}>{estimate.status}</span>
                  </div>
                  <p>
                    Total {formatMoney(estimate.total_amount_cents)}
                    {estimate.deposit_amount_cents > 0 ? ` · Deposit ${formatMoney(estimate.deposit_amount_cents)}` : ""}
                  </p>
                  <ul className="estimate-line-list">
                    {estimate.line_items.map((item) => (
                      <li key={item.id}>
                        <span>{item.label}</span>
                        <strong>{formatMoney(item.amount_cents)}</strong>
                      </li>
                    ))}
                  </ul>
                  {estimate.notes ? <p>{estimate.notes}</p> : null}
                  <p>
                    Sent {formatTimestamp(estimate.sent_at || estimate.created_at)}
                    {estimate.decided_at ? ` · Decision ${formatTimestamp(estimate.decided_at)}` : ""}
                  </p>
                  {role === "homeowner" && estimate.status === "sent" ? (
                    <div className="inline-actions">
                      <button
                        className="button button-primary"
                        type="button"
                        disabled={decisioningEstimateID === estimate.id}
                        onClick={() => void handleEstimateDecision(estimate.id, "approve")}
                      >
                        {decisioningEstimateID === estimate.id ? "Saving..." : "Approve estimate"}
                      </button>
                      <button
                        className="button button-secondary"
                        type="button"
                        disabled={decisioningEstimateID === estimate.id}
                        onClick={() => void handleEstimateDecision(estimate.id, "reject")}
                      >
                        Decline estimate
                      </button>
                    </div>
                  ) : null}
                </article>
              ))}
            </div>
          )}
        </Panel>

        {role === "contractor" ? (
          <Panel title="Send estimate" description="Give the homeowner a clean, structured price they can act on immediately.">
            <form className="stack-form" onSubmit={handleCreateEstimate}>
              <input name="summary" placeholder="Estimate summary" required />
              <div className="compact-grid">
                <input name="labor_amount" type="number" min="0" step="0.01" placeholder="Labor ($)" />
                <input name="materials_amount" type="number" min="0" step="0.01" placeholder="Materials ($)" />
              </div>
              <div className="compact-grid">
                <input name="additional_label" placeholder="Optional extra item label" />
                <input name="additional_amount" type="number" min="0" step="0.01" placeholder="Optional extra ($)" />
              </div>
              <input name="deposit_amount" type="number" min="0" step="0.01" placeholder="Deposit requested ($)" />
              <textarea name="notes" rows={5} placeholder="Scope notes, exclusions, or schedule assumptions" />
              <button className="button button-primary" type="submit" disabled={savingEstimate}>
                {savingEstimate ? "Sending estimate..." : "Send estimate"}
              </button>
            </form>
          </Panel>
        ) : (
          <Panel
            title="Homeowner next step"
            description="This panel keeps the decision simple when pricing lands."
          >
            {pendingEstimate ? (
              <div className="card-list">
                <article className="mini-card">
                  <h3>Review the latest estimate</h3>
                  <p>
                    {pendingEstimate.summary} is waiting for your decision at{" "}
                    {formatMoney(pendingEstimate.total_amount_cents)}.
                  </p>
                  <p>
                    Approval keeps the project moving. Declining it sends the contractor back for a revision without
                    losing the full project history.
                  </p>
                </article>
              </div>
            ) : (
              <EmptyState
                title="No decision pending"
                body="Once the contractor sends or revises pricing, you will be able to approve or decline it here."
              />
            )}
          </Panel>
        )}
      </section>

      <section className="feature-grid two-up">
        <Panel title="Change orders" description="Added work is priced and approved here before it becomes part of the job.">
          {changeOrders.length ? (
            <div className="card-list">
              {changeOrders.map((changeOrder) => (
                <article className="mini-card" key={changeOrder.id}>
                  <div className="mini-card-topline">
                    <h3>{changeOrder.summary}</h3>
                    <span className={`status-pill status-${changeOrder.status}`}>{changeOrder.status}</span>
                  </div>
                  <p>{changeOrder.reason}</p>
                  <ul className="estimate-line-list">
                    {changeOrder.line_items.map((item) => (
                      <li key={item.id}><span>{item.label}</span><strong>{formatMoney(item.amount_cents)}</strong></li>
                    ))}
                    <li><span>Added scope total</span><strong>{formatMoney(changeOrder.total_delta_cents)}</strong></li>
                  </ul>
                  <p className="metric-caption">
                    Proposed {formatTimestamp(changeOrder.created_at)}
                    {changeOrder.decided_at ? ` · Decided ${formatTimestamp(changeOrder.decided_at)}` : ""}
                  </p>
                  {changeOrder.decision_note ? <p>Homeowner note: {changeOrder.decision_note}</p> : null}
                  {role === "homeowner" && changeOrder.status === "proposed" ? (
                    <div className="appointment-decision">
                      <label>
                        Decision note
                        <input
                          value={changeOrderDecisionNotes[changeOrder.id] || ""}
                          onChange={(event) => setChangeOrderDecisionNotes((current) => ({ ...current, [changeOrder.id]: event.target.value }))}
                          placeholder="Optional when approving; required when declining"
                        />
                      </label>
                      <div className="inline-actions">
                        <button className="button button-primary" type="button" disabled={decisioningChangeOrderID === changeOrder.id} onClick={() => void handleChangeOrderDecision(changeOrder.id, "approve")}>
                          {decisioningChangeOrderID === changeOrder.id ? "Saving..." : "Approve added work"}
                        </button>
                        <button className="button button-secondary" type="button" disabled={decisioningChangeOrderID === changeOrder.id} onClick={() => void handleChangeOrderDecision(changeOrder.id, "reject")}>
                          Decline change
                        </button>
                      </div>
                    </div>
                  ) : null}
                </article>
              ))}
            </div>
          ) : (
            <EmptyState title="Original scope unchanged" body="If the job changes, the contractor must document and price the added work here before continuing." />
          )}
        </Panel>

        {role === "contractor" ? (
          <Panel title="Propose added work" description="Explain why the scope changed and price only the work that was not in the approved estimate.">
            {!canProposeChangeOrder ? (
              <EmptyState title="Change order unavailable" body="An approved active project is required before added work can be proposed." />
            ) : pendingChangeOrder ? (
              <EmptyState title="Decision pending" body="The homeowner must approve or decline the current change order before another can be sent." />
            ) : (
              <form className="stack-form" onSubmit={handleCreateChangeOrder}>
                <input name="change_summary" placeholder="Added work summary" maxLength={300} required />
                <textarea name="change_reason" rows={4} maxLength={5000} placeholder="What changed, why it was not part of the original scope, and what happens if it is declined" required />
                <div className="compact-grid">
                  <input name="change_labor_amount" type="number" min="0" step="0.01" placeholder="Additional labor ($)" />
                  <input name="change_materials_amount" type="number" min="0" step="0.01" placeholder="Additional materials ($)" />
                </div>
                <div className="compact-grid">
                  <input name="change_additional_label" placeholder="Optional added item" />
                  <input name="change_additional_amount" type="number" min="0" step="0.01" placeholder="Optional amount ($)" />
                </div>
                <button className="button button-primary" type="submit" disabled={savingChangeOrder}>
                  {savingChangeOrder ? "Sending change order..." : "Send change order"}
                </button>
              </form>
            )}
          </Panel>
        ) : (
          <Panel title="Scope control" description="No added work becomes part of the approved price until you decide here.">
            {pendingChangeOrder ? (
              <div className="card-list"><article className="mini-card"><h3>Your decision is needed</h3><p>{pendingChangeOrder.summary} adds {formatMoney(pendingChangeOrder.total_delta_cents)} to the approved scope.</p></article></div>
            ) : (
              <EmptyState title="No change waiting" body="The approved scope remains the source of truth." />
            )}
          </Panel>
        )}
      </section>

      <section className="feature-grid two-up">
        <Panel title="Visits and schedule" description="Everyone can see when the next on-site touchpoint is happening.">
          {project.appointments.length === 0 ? (
            <EmptyState
              title="No visits scheduled yet"
              body="Once the contractor locks in a walkthrough or repair visit, it will appear here with the full time window."
            />
          ) : (
            <div className="card-list">
              {project.appointments.map((appointment) => (
                <article className="mini-card" key={appointment.id}>
                  <div className="mini-card-topline">
                    <h3>{appointment.title}</h3>
                    <span className={`status-pill status-${appointment.status}`}>{appointment.status}</span>
                  </div>
                  <p>
                    {formatTimestamp(appointment.starts_at)} - {formatTimestamp(appointment.ends_at)}
                  </p>
                  {appointment.notes ? <p>{appointment.notes}</p> : null}
                  {appointment.decision_note ? <p>Decision note: {appointment.decision_note}</p> : null}
                  {appointment.cancellation_note ? <p>Cancellation note: {appointment.cancellation_note}</p> : null}
                  {role === "homeowner" && appointment.status === "proposed" ? (
                    <div className="appointment-decision">
                      <label>
                        Optional note
                        <input
                          value={appointmentDecisionNotes[appointment.id] || ""}
                          onChange={(event) =>
                            setAppointmentDecisionNotes((current) => ({
                              ...current,
                              [appointment.id]: event.target.value,
                            }))
                          }
                          placeholder="Access note or a better time"
                        />
                      </label>
                      <div className="inline-actions">
                        <button
                          className="button button-primary"
                          type="button"
                          disabled={decisioningAppointmentID === appointment.id}
                          onClick={() => void handleAppointmentDecision(appointment.id, "approve")}
                        >
                          {decisioningAppointmentID === appointment.id ? "Saving..." : "Confirm visit"}
                        </button>
                        <button
                          className="button button-secondary"
                          type="button"
                          disabled={decisioningAppointmentID === appointment.id}
                          onClick={() => void handleAppointmentDecision(appointment.id, "decline")}
                        >
                          Request another time
                        </button>
                      </div>
                    </div>
                  ) : null}
                  {(appointment.status === "scheduled" || (role === "contractor" && appointment.status === "proposed")) ? (
                    <div className="appointment-decision">
                      <label>
                        Cancellation note <span className="sr-only">for {appointment.title}</span>
                        <input
                          value={appointmentDecisionNotes[appointment.id] || ""}
                          onChange={(event) =>
                            setAppointmentDecisionNotes((current) => ({ ...current, [appointment.id]: event.target.value }))
                          }
                          placeholder="Reason or next step (optional)"
                        />
                      </label>
                      <div className="inline-actions">
                        <button
                          className="button button-secondary"
                          type="button"
                          disabled={cancellingAppointmentID === appointment.id}
                          onClick={() => void handleCancelAppointment(appointment.id)}
                        >
                          {cancellingAppointmentID === appointment.id
                            ? "Cancelling..."
                            : appointment.status === "proposed"
                              ? "Withdraw proposal"
                              : "Cancel visit"}
                        </button>
                      </div>
                    </div>
                  ) : null}
                </article>
              ))}
            </div>
          )}
        </Panel>

        {role === "contractor" ? (
          <Panel title="Propose site visit" description="Offer a concrete time. It becomes scheduled after the homeowner confirms it.">
            <form className="stack-form" onSubmit={handleCreateAppointment}>
              <input name="title" placeholder="Visit title" required />
              <div className="compact-grid">
                <input name="starts_at" type="datetime-local" required />
                <input name="ends_at" type="datetime-local" required />
              </div>
              <textarea name="notes" rows={4} placeholder="Arrival notes, access details, or prep instructions" />
              <button className="button button-primary" type="submit" disabled={savingAppointment}>
                {savingAppointment ? "Sending proposal..." : "Propose visit"}
              </button>
            </form>
          </Panel>
        ) : (
          <Panel title="Homeowner view" description="The visit plan stays anchored to the project instead of text messages.">
            {upcomingAppointment ? (
              <div className="card-list">
                <article className="mini-card">
                  <h3>Next scheduled touchpoint</h3>
                  <p>
                    {upcomingAppointment.title} is confirmed for {formatTimestamp(upcomingAppointment.starts_at)}.
                  </p>
                  <p>Need to reschedule? Keep the conversation on this project so the history stays clear for both sides.</p>
                </article>
              </div>
            ) : (
              <EmptyState
                title="Waiting on a scheduled visit"
                body="After you approve scope, the contractor can propose a time for you to confirm here."
              />
            )}
          </Panel>
        )}
      </section>

      <section className="feature-grid two-up">
		<Panel title="Completion review" description="The contractor submits finished work here. The homeowner decides whether the project is complete.">
		  {completionClaims.length === 0 ? (
		    <EmptyState
		      title="No completion claim yet"
		      body={role === "contractor" ? "When the agreed work is done, submit a clear handoff for homeowner review." : "The contractor has not submitted this work for final review yet."}
		    />
		  ) : (
		    <div className="card-list">
		      {completionClaims.map((claim) => (
		        <article className="mini-card" key={claim.id}>
		          <div className="mini-card-topline">
		            <h3>Work completion handoff</h3>
		            <span className={`status-pill status-${claim.status}`}>{claim.status}</span>
		          </div>
		          <p>{claim.summary}</p>
		          <p className="metric-caption">Submitted {formatTimestamp(claim.created_at)}</p>
		          {claim.attachments?.length ? (
		            <div className="job-evidence">
		              <strong>Completion evidence</strong>
		              <div className="attachment-links">
		                {claim.attachments.map((attachment) => (
		                  <a
		                    key={attachment.id}
		                    href={`${appURL}/api/v1/${role === "homeowner" ? "homeowners" : "contractors"}/${user.id}/projects/${project.item.project.id}/completion-claims/${claim.id}/attachments/${attachment.id}`}
		                    target="_blank"
		                    rel="noreferrer"
		                  >
		                    {attachment.content_type.startsWith("image/") ? "Photo" : "PDF"}: {attachment.file_name}
		                  </a>
		                ))}
		              </div>
		            </div>
		          ) : <p className="metric-caption">No photo or document evidence attached.</p>}
		          {claim.decision_note ? <p>Homeowner note: {claim.decision_note}</p> : null}
		          {role === "contractor" && claim.status === "submitted" && (claim.attachments?.length || 0) < 5 ? (
		            <form className="stack-form compact-form" onSubmit={(event) => void handleUploadCompletionEvidence(event, claim.id)}>
		              <label>
		                Add evidence
		                <input name="evidence" type="file" accept="image/jpeg,image/png,image/webp,image/heic,image/heif,application/pdf" multiple required />
		              </label>
		              <button className="button button-secondary" type="submit" disabled={uploadingCompletionClaimID === claim.id}>
		                {uploadingCompletionClaimID === claim.id ? "Uploading..." : "Upload evidence"}
		              </button>
		            </form>
		          ) : null}
		          {role === "homeowner" && claim.status === "submitted" ? (
		            <div className="appointment-decision">
		              <label>
		                Review note
		                <input
		                  value={completionDecisionNotes[claim.id] || ""}
		                  onChange={(event) => setCompletionDecisionNotes((current) => ({ ...current, [claim.id]: event.target.value }))}
		                  placeholder="Optional when accepting; required when requesting follow-up"
		                />
		              </label>
		              <div className="inline-actions">
		                <button className="button button-primary" type="button" disabled={decisioningCompletionClaimID === claim.id} onClick={() => void handleCompletionClaimDecision(claim.id, "accept")}>
		                  {decisioningCompletionClaimID === claim.id ? "Saving..." : "Accept completed work"}
		                </button>
		                <button className="button button-secondary" type="button" disabled={decisioningCompletionClaimID === claim.id} onClick={() => void handleCompletionClaimDecision(claim.id, "reject")}>
		                  Request follow-up
		                </button>
		              </div>
		            </div>
		          ) : null}
		        </article>
		      ))}
		    </div>
		  )}
		</Panel>

		{role === "contractor" ? (
		  <Panel title="Submit finished work" description="Start the approved job, then tell the homeowner exactly what was completed and place it into review.">
		    {pendingCompletionClaim ? (
		      <EmptyState title="Homeowner review pending" body="The completion handoff is submitted. Wait for acceptance or a follow-up request before submitting again." />
		    ) : canSubmitCompletion ? (
		      <form className="stack-form" onSubmit={handleCreateCompletionClaim}>
		        <textarea name="summary" rows={6} placeholder="Describe completed work, tests performed, cleanup, and any warranty or follow-up details" required />
		        <label>
		          Photos or documents <span className="metric-caption">Optional, up to five files</span>
		          <input name="evidence" type="file" accept="image/jpeg,image/png,image/webp,image/heic,image/heif,application/pdf" multiple />
		        </label>
		        <button className="button button-primary" type="submit" disabled={savingCompletionClaim}>
		          {savingCompletionClaim ? "Submitting..." : "Submit work for review"}
		        </button>
		      </form>
		    ) : (
		      <EmptyState title="Completion handoff unavailable" body={pendingChangeOrder ? "Resolve the pending change order before submitting finished work." : canStartWork ? "Mark the project as started before submitting finished work." : "Approve the scope or resolve the current review before submitting another completion handoff."} />
		    )}
		  </Panel>
		) : (
		  <Panel title="Final sign-off" description="Only you can close the work. A rejection returns the project to active follow-up without erasing history.">
		    {pendingCompletionClaim ? (
		      <div className="card-list"><article className="mini-card"><h3>Your review is needed</h3><p>Compare the handoff with the agreed scope, then accept it or leave a specific follow-up note.</p></article></div>
		    ) : project.item.project.status === "completed" ? (
		      <div className="card-list"><article className="mini-card"><h3>Project completed</h3><p>The final handoff is accepted and preserved in the project timeline.</p></article></div>
		    ) : (
		      <EmptyState title="Nothing waiting for review" body="The contractor can submit the work here when the agreed scope is finished." />
		    )}
		  </Panel>
		)}
		  </section>

		  <section className="feature-grid two-up">
		    <Panel title="Warranty record" description="Coverage begins after accepted work and stays attached to the home record.">
		      {warranties.length ? (
		        <div className="card-list">
		          {warranties.map((warranty) => (
		            <article className="mini-card" key={warranty.id}>
		              <div className="mini-card-topline"><h3>{warranty.title}</h3><span className="status-pill status-approved">Recorded</span></div>
		              <p>{warranty.terms}</p>
		              <p className="metric-caption">Coverage starts {formatTimestamp(warranty.starts_at)}{warranty.expires_at ? ` · Ends ${formatTimestamp(warranty.expires_at)}` : " · No stated expiration"}</p>
		            </article>
		          ))}
		        </div>
		      ) : <EmptyState title="No warranty recorded" body="After the homeowner accepts the work, the contractor can record labor, material, or manufacturer coverage here." />}
		    </Panel>

		    {role === "contractor" ? (
		      <Panel title="Issue warranty" description="Record clear coverage terms while the finished work and evidence are still fresh.">
		        {project.item.project.status === "completed" ? (
		          <form className="stack-form" onSubmit={handleCreateWarranty}>
		            <input name="warranty_title" placeholder="Warranty title" maxLength={300} required />
		            <textarea name="warranty_terms" rows={5} maxLength={5000} placeholder="What is covered, exclusions, and how the homeowner requests service" required />
		            <div className="compact-grid">
		              <label>Coverage starts<input name="warranty_starts_at" type="datetime-local" required /></label>
		              <label>Coverage ends <span className="metric-caption">Optional</span><input name="warranty_expires_at" type="datetime-local" /></label>
		            </div>
		            <button className="button button-primary" type="submit" disabled={savingWarranty}>{savingWarranty ? "Recording warranty..." : "Record warranty"}</button>
		          </form>
		        ) : <EmptyState title="Completion required" body="The homeowner must accept the completed work before warranty coverage can be issued." />}
		      </Panel>
		    ) : (
		      <Panel title="Coverage clarity" description="The contractor's stated coverage remains visible with the completed project.">
		        {warranties.length ? <div className="card-list"><article className="mini-card"><h3>{warranties.length} coverage record{warranties.length === 1 ? "" : "s"}</h3><p>Use these terms when requesting service related to this completed work.</p></article></div> : <EmptyState title="Waiting on coverage details" body="Ask the contractor to record any promised labor or material warranty after acceptance." />}
		      </Panel>
		    )}
		  </section>

		  <section className="feature-grid two-up">
	        <Panel title="Invoices and payments" description="A readable money trail for every bill, deposit, and payment.">
          {project.invoices.length === 0 ? (
            <EmptyState
              title="No invoices yet"
              body={
                role === "contractor"
                  ? "Create the first invoice once scope is approved or a deposit is needed."
                  : "Invoices will show up here with due dates, balances, and payment history."
              }
            />
          ) : (
            <div className="card-list">
              {project.invoices.map((invoice) => (
                <article className="mini-card" key={invoice.id}>
                  <div className="mini-card-topline">
                    <h3>{invoice.summary}</h3>
                    <span className={`status-pill status-${invoice.status}`}>{invoice.status.replaceAll("_", " ")}</span>
                  </div>
                  <div className="invoice-amount-row">
                    <div>
                      <p className="ledger-label">Invoice total</p>
                      <p className="ledger-value">{formatMoney(invoice.amount_cents)}</p>
                    </div>
                    <div>
                      <p className="ledger-label">Outstanding</p>
                      <p className="ledger-value">{formatMoney(invoice.outstanding_amount_cents)}</p>
                    </div>
                  </div>
                  <p>Due {formatTimestamp(invoice.due_at)}</p>
                  {invoice.notes ? <p>{invoice.notes}</p> : null}
							{(invoice.allocations || []).length > 0 ? (
								<div className="payment-list">
									{invoice.allocations.map((allocation) => (
										<article className="payment-item" key={allocation.id}>
											<div className="payment-item-topline"><strong>{allocation.source_label}</strong><span>{formatMoney(allocation.amount_cents)}</span></div>
											<p className="metric-caption">{allocation.source_type === "legacy" ? "Recorded before scope allocation tracking" : `Approved ${allocation.source_type === "estimate" ? "estimate" : "change order"}`}</p>
										</article>
									))}
								</div>
							) : null}
                  {invoice.payments.length > 0 ? (
                    <div className="payment-list">
                      {invoice.payments.map((payment) => (
                        <article className="payment-item" key={payment.id}>
                          <div className="payment-item-topline">
                            <strong>{formatMoney(payment.amount_cents)}</strong>
                            <span>{formatTimestamp(payment.paid_at)}</span>
                          </div>
										<p className="metric-caption">{payment.source === "stripe" ? "Provider verified" : `Recorded ${payment.method.replaceAll("_", " ")}`}{payment.reference ? ` · Ref ${payment.reference}` : ""}</p>
                          {payment.note ? <p>{payment.note}</p> : null}
                        </article>
                      ))}
                    </div>
                  ) : (
                    <p className="metric-caption">No payments recorded yet.</p>
                  )}

                  {role === "homeowner" && invoice.outstanding_amount_cents > 0 ? (
                    <div className="invoice-payment-actions">
                      {providerPaymentsEnabled ? (
                        <div className="online-payment-action">
                          <button className="button button-primary" type="button" disabled={payingOnlineInvoiceID === invoice.id} onClick={() => void handleOnlineInvoicePayment(invoice.id)}>
                            {payingOnlineInvoiceID === invoice.id ? "Opening secure checkout..." : `Pay ${formatMoney(invoice.outstanding_amount_cents)} securely online`}
                          </button>
                          <p className="metric-caption">Checkout collects the exact open balance. The invoice changes only after the signed provider confirmation arrives.</p>
                        </div>
                      ) : null}
                      <details className="external-payment-entry">
                        <summary>Record a payment made elsewhere</summary>
                    <form className="stack-form compact-form" onSubmit={(event) => void handleRecordInvoicePayment(event, invoice.id)}>
                      <div className="compact-grid">
                        <input
                          name="amount"
                          type="number"
                          min="0"
                          step="0.01"
                          defaultValue={(invoice.outstanding_amount_cents / 100).toFixed(2)}
                          required
                        />
										<select name="method" defaultValue="bank_transfer" aria-label="Payment method" required>
											<option value="bank_transfer">Bank transfer</option>
											<option value="card">Card paid outside MyCasaPro</option>
											<option value="check">Check</option>
											<option value="cash">Cash</option>
											<option value="other">Other</option>
										</select>
                      </div>
										<input name="reference" maxLength={200} placeholder="Receipt, check, or transfer reference (optional)" />
										<input name="note" maxLength={2000} placeholder="Payment note (optional)" />
                      <button className="button button-secondary" type="submit" disabled={payingInvoiceID === invoice.id}>
										{payingInvoiceID === invoice.id ? "Recording payment..." : "Record external payment"}
                      </button>
										<p className="metric-caption">This records money paid outside MyCasaPro. It does not move funds.</p>
                    </form>
                      </details>
                    </div>
                  ) : null}
                </article>
              ))}
            </div>
          )}
        </Panel>

        {role === "contractor" ? (
          <Panel title="Create invoice" description="Every billed dollar must map to scope the homeowner already approved.">
					{remainingApprovedScope > 0 ? (
						<form className="stack-form" onSubmit={handleCreateInvoice}>
							<input name="summary" placeholder="Invoice summary" required />
							<input name="due_at" type="datetime-local" required />
							<div className="card-list">
								{invoiceSources.filter((source) => source.remainingCents > 0).map((source) => (
									<label className="mini-card" key={`${source.type}:${source.id}`}>
										<strong>{source.label}</strong>
										<span className="metric-caption">{formatMoney(source.remainingCents)} remains from this approved {source.type === "estimate" ? "estimate" : "change order"}</span>
										<input name={`allocation:${source.type}:${source.id}`} type="number" min="0" max={(Math.min(source.remainingCents, remainingApprovedScope) / 100).toFixed(2)} step="0.01" placeholder="Amount to bill ($)" />
									</label>
								))}
							</div>
							<textarea name="notes" rows={4} placeholder="Invoice notes or payment instructions" />
							<button className="button button-primary" type="submit" disabled={savingInvoice}>
								{savingInvoice ? "Sending invoice..." : "Send scope-linked invoice"}
							</button>
						</form>
					) : <EmptyState title="Approved scope fully invoiced" body="A new invoice requires newly approved scope or a homeowner-approved change order." />}
          </Panel>
        ) : (
          <Panel title="Payment clarity" description="Homeowners always see what is due, what is paid, and what changed.">
            {project.invoices.some((invoice) => invoice.outstanding_amount_cents > 0) ? (
              <div className="card-list">
                <article className="mini-card">
                  <h3>Open balance on the project</h3>
                  <p>{formatMoney(outstandingBalance)} is still open across your current invoices.</p>
                  <p>Recording payment here updates the shared record immediately for both homeowner and contractor.</p>
                </article>
              </div>
            ) : (
              <EmptyState
                title="No money due right now"
                body="When the contractor sends a bill, this panel turns into a simple payment cockpit instead of a back-and-forth text thread."
              />
            )}
          </Panel>
        )}
      </section>

      <section className="feature-grid two-up">
        <Panel title="Project conversation" description="Keep every decision, update, and access note attached to the job.">
          {project.messages.length === 0 ? (
            <EmptyState
              title="No messages yet"
              body={
                role === "contractor"
                  ? "Start the thread with arrival expectations, questions, or an internal prep note for your team."
                  : "Ask clarifying questions or confirm access details here so nothing gets lost in text messages."
              }
            />
          ) : (
            <div className="message-feed">
              {project.messages.map((message) => (
                <article
                  className={`message-card ${message.author_role === "homeowner" ? "message-homeowner" : "message-contractor"} ${
                    message.visibility === "internal" ? "message-internal" : ""
                  }`}
                  key={message.id}
                >
                  <div className="message-meta">
                    <div className="message-meta-left">
                      <strong>{authorLabel(message)}</strong>
                      <span className={`message-visibility message-visibility-${message.visibility}`}>
                        {message.visibility === "internal" ? "Internal note" : "Shared"}
                      </span>
                    </div>
                    <span>{formatTimestamp(message.created_at)}</span>
                  </div>
                  <p>{message.body}</p>
                </article>
              ))}
            </div>
          )}
        </Panel>

        <Panel
          title={role === "contractor" ? "Send update or note" : "Send message"}
          description={
            role === "contractor"
              ? "Shared updates stay visible to the homeowner. Internal notes stay on the contractor side only."
              : "Use this thread for access, questions, confirmations, and anything tied to the repair."
          }
        >
          <form className="stack-form" onSubmit={handleCreateMessage}>
            {role === "contractor" ? (
              <select name="visibility" defaultValue="shared">
                <option value="shared">Shared with homeowner</option>
                <option value="internal">Internal contractor note</option>
              </select>
            ) : null}
            <textarea name="body" rows={5} placeholder="Write a project update or question" required />
            <button className="button button-primary" type="submit" disabled={savingMessage}>
              {savingMessage ? "Sending..." : role === "contractor" ? "Post update" : "Send message"}
            </button>
          </form>
        </Panel>
      </section>

      <Panel title="Shared timeline" description="A durable record of how this job moved from request to active project.">
        {project.timeline.length === 0 ? (
          <EmptyState
            title="Timeline is empty"
            body="Timeline events will appear here as the estimate, schedule, updates, and payments are added."
          />
        ) : (
          <div className="timeline-list">
            {project.timeline.map((event) => (
              <article className="timeline-item" key={event.id}>
                <p className="eyebrow">{event.event_type.replaceAll("_", " ")}</p>
                <h3>{event.title}</h3>
                <p>{event.description}</p>
                <p className="timeline-time">{new Date(event.created_at).toLocaleString()}</p>
              </article>
            ))}
          </div>
        )}
      </Panel>
    </div>
  );
}
