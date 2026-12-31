"use client";

import Link from "next/link";
import { FormEvent, KeyboardEvent, useCallback, useEffect, useRef, useState } from "react";
import { useAuth } from "@/components/auth-context";
import { EmptyState } from "@/components/empty-state";
import { Panel } from "@/components/panel";
import { FilesTab } from "@/components/workspace/files-tab";
import {
  approvedInvoiceSources,
  approvedScopeValue,
  datetimeLocalToISOString,
  isWorkspaceTabID,
  latestPendingEstimate,
  nextUpcomingAppointment,
  totalOutstandingBalance,
  totalPaidAmount,
  validateCompletionEvidence,
  WORKSPACE_TAB_IDS,
  WorkspaceRole,
  WorkspaceTabID,
} from "@/components/workspace/helpers";
import { OverviewTab } from "@/components/workspace/overview-tab";
import { PaymentsTab } from "@/components/workspace/payments-tab";
import { ScheduleTab } from "@/components/workspace/schedule-tab";
import { ScopeTab } from "@/components/workspace/scope-tab";
import { UpdatesTab } from "@/components/workspace/updates-tab";
import { apiError, apiFetch } from "@/lib/api";
import { parseMoneyToCents, pricedItems } from "@/lib/money";
import type { HomeTeamMember, PaymentAttempt, ProjectDetail } from "@/lib/types";

type Props = {
  role: WorkspaceRole;
  projectID: string;
};

export function ProjectWorkspaceView({ role, projectID }: Props) {
  const { user } = useAuth();
  const [activeTab, setActiveTab] = useState<WorkspaceTabID>("overview");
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
  const [paymentNotice, setPaymentNotice] = useState<string | null>(null);
  const [decisioningEstimateID, setDecisioningEstimateID] = useState<string | null>(null);
  const [decisioningChangeOrderID, setDecisioningChangeOrderID] = useState<string | null>(null);
  const [changeOrderDecisionNotes, setChangeOrderDecisionNotes] = useState<Record<string, string>>({});
  const [decisioningAppointmentID, setDecisioningAppointmentID] = useState<string | null>(null);
  const [cancellingAppointmentID, setCancellingAppointmentID] = useState<string | null>(null);
  const [appointmentDecisionNotes, setAppointmentDecisionNotes] = useState<Record<string, string>>({});
  const [savedToHomeTeam, setSavedToHomeTeam] = useState(false);
  const [savingHomeTeam, setSavingHomeTeam] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);
  const actionErrorRef = useRef<HTMLDivElement>(null);
  const tabRefs = useRef<Partial<Record<WorkspaceTabID, HTMLButtonElement | null>>>({});

  useEffect(() => {
    const syncFromHash = () => {
      const candidate = window.location.hash.replace(/^#/, "");
      if (isWorkspaceTabID(candidate)) {
        setActiveTab(candidate);
      }
    };
    syncFromHash();
    window.addEventListener("hashchange", syncFromHash);
    return () => window.removeEventListener("hashchange", syncFromHash);
  }, []);

  const selectTab = useCallback((nextTab: WorkspaceTabID) => {
    setActiveTab(nextTab);
    setActionError(null);
    if (typeof window !== "undefined") {
      window.history.replaceState(null, "", `${window.location.pathname}${window.location.search}#${nextTab}`);
    }
    tabRefs.current[nextTab]?.scrollIntoView({ inline: "center", block: "nearest" });
  }, []);

  useEffect(() => {
    if (actionError) actionErrorRef.current?.scrollIntoView({ block: "center" });
  }, [actionError]);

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
      const response = await apiFetch(endpoint, { headers: { Accept: "application/json" } });
      if (!response.ok) {
        const payload = (await response.json().catch(() => null)) as { message?: string } | null;
        throw new Error(payload?.message || `project request failed with ${response.status}`);
      }
      const loaded = (await response.json()) as ProjectDetail;
      setProject(loaded);
      if (role === "homeowner" && loaded.item.project.contractor_org_id) {
        const teamRes = await apiFetch(`/api/v1/homeowners/${viewerID}/properties/${loaded.item.property.id}/team`);
        if (teamRes.ok) {
          const teamData = (await teamRes.json()) as { team_members: HomeTeamMember[] };
          setSavedToHomeTeam(
            teamData.team_members.some((member) => member.contractor_org_id === loaded.item.project.contractor_org_id),
          );
        }
      }
    } catch (err) {
      if (!background) setLoadError(err instanceof Error ? err.message : "Unable to load project");
    } finally {
      if (!background) setLoading(false);
    }
  }, [endpoint, role, viewerID]);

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
    const paymentReturn = new URLSearchParams(window.location.search).get("payment");
    if (paymentReturn === "return") {
      setPaymentNotice("Payment submitted. MyCasaPro is waiting for the signed provider confirmation before changing the invoice balance.");
      selectTab("payments");
      void loadProject(true);
      window.history.replaceState(null, "", `${window.location.pathname}#payments`);
    } else if (paymentReturn === "cancelled") {
      setPaymentNotice("Online payment was canceled. The invoice balance was not changed.");
      selectTab("payments");
      window.history.replaceState(null, "", `${window.location.pathname}#payments`);
    }
  }, [loadProject, role, selectTab]);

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
    if (!project) return;
    const form = event.currentTarget;
    const formData = new FormData(form);
    const depositCents = parseMoneyToCents(formData.get("deposit_amount"));
    const { items: lineItems, error: priceError } = pricedItems([
      { label: "Labor", amount: formData.get("labor_amount") },
      { label: "Materials", amount: formData.get("materials_amount") },
      { label: String(formData.get("additional_label") || ""), amount: formData.get("additional_amount") },
    ]);
    if (priceError || Number.isNaN(depositCents)) {
      setActionError(priceError || "The deposit is not a clear amount. Use a format like 1,200 or 1200.50.");
      return;
    }
    setSavingEstimate(true);
    setActionError(null);
    try {
      const response = await apiFetch(`/api/v1/contractors/${user.id}/projects/${project.item.project.id}/estimates`, {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/json" },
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
    if (!project) return;
    setDecisioningEstimateID(estimateID);
    setActionError(null);
    try {
      const response = await apiFetch(
        `/api/v1/homeowners/${user.id}/projects/${project.item.project.id}/estimates/${estimateID}/${decision}`,
        { method: "POST", headers: { Accept: "application/json" } },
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
    const { items: lineItems, error: priceError } = pricedItems([
      { label: "Additional labor", amount: formData.get("change_labor_amount") },
      { label: "Additional materials", amount: formData.get("change_materials_amount") },
      { label: String(formData.get("change_additional_label") || ""), amount: formData.get("change_additional_amount") },
    ]);
    if (priceError) {
      setActionError(priceError);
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
    if (!project) return;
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
      const response = await apiFetch(`/api/v1/contractors/${user.id}/projects/${project.item.project.id}/appointments`, {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/json" },
        body: JSON.stringify({
          title: formData.get("title"),
          notes: formData.get("notes"),
          starts_at: startsAt,
          ends_at: endsAt,
        }),
      });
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
    if (!project) return;
    setDecisioningAppointmentID(appointmentID);
    setActionError(null);
    try {
      const response = await apiFetch(
        `/api/v1/homeowners/${user.id}/projects/${project.item.project.id}/appointments/${appointmentID}/${decision}`,
        {
          method: "POST",
          headers: { "Content-Type": "application/json", Accept: "application/json" },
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
    if (!project) return;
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
    if (!project) return;
    const form = event.currentTarget;
    const formData = new FormData(form);
    const dueAt = datetimeLocalToISOString(formData.get("due_at"));
    const allocations = approvedInvoiceSources(project)
      .map((source) => ({
        source_type: source.type,
        source_id: source.id,
        amount_cents: parseMoneyToCents(formData.get(`allocation:${source.type}:${source.id}`)),
      }))
      .filter((allocation) => allocation.amount_cents !== 0);
    if (allocations.some((allocation) => Number.isNaN(allocation.amount_cents))) {
      setActionError("An invoice amount is not clear. Use a format like 1,200 or 1200.50.");
      return;
    }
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
        headers: { "Content-Type": "application/json", Accept: "application/json" },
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
    if (!project) return;
    const form = event.currentTarget;
    const formData = new FormData(form);
    const amountCents = parseMoneyToCents(formData.get("amount"));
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
          headers: { "Content-Type": "application/json", Accept: "application/json" },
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
    if (!project) return;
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
      const messageEndpoint =
        role === "homeowner"
          ? `/api/v1/homeowners/${user.id}/projects/${project.item.project.id}/messages`
          : `/api/v1/contractors/${user.id}/projects/${project.item.project.id}/messages`;
      const response = await apiFetch(messageEndpoint, {
        method: "POST",
        headers: { "Content-Type": "application/json", Accept: "application/json" },
        body: JSON.stringify({ body, visibility }),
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

  async function handleCreateCompletionClaim(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!project) return;
    const form = event.currentTarget;
    const formData = new FormData(form);
    const summary = String(formData.get("summary") || "").trim();
    const evidence = formData.getAll("evidence").filter((value): value is File => value instanceof File && value.size > 0);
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
    if (!project) return;
    const form = event.currentTarget;
    const files = new FormData(form).getAll("evidence").filter((value): value is File => value instanceof File && value.size > 0);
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

  async function handleCompletionClaimDecision(claimID: string, decision: "accept" | "reject") {
    if (!project) return;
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

  async function handleSaveProToHomeTeam() {
    if (!project || role !== "homeowner" || !project.item.project.contractor_org_id) return;
    setSavingHomeTeam(true);
    setActionError(null);
    try {
      const response = await apiFetch(`/api/v1/homeowners/${user.id}/properties/${project.item.property.id}/team`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          contractor_org_id: project.item.project.contractor_org_id,
          last_project_id: project.item.project.id,
          display_name: project.item.contractor_name || "Project contractor",
          trade: project.item.work_request?.category || "",
          email: project.item.contractor_email || "",
          notes: `Completed ${project.item.project.title}`,
        }),
      });
      if (!response.ok) throw new Error(await apiError(response, "Unable to save professional to Home Team"));
      setSavedToHomeTeam(true);
    } catch (err) {
      setActionError(err instanceof Error ? err.message : "Unable to save professional to Home Team");
    } finally {
      setSavingHomeTeam(false);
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
    const fallbackHref = role === "homeowner" ? "/homeowner" : "/contractor";
    return (
      <Panel title="Project unavailable" description="The shared workspace could not be loaded right now.">
        <EmptyState
          title="Project not ready"
          body={loadError || "This project could not be found for the current viewer."}
          cta="Go back and refresh the dashboard"
          ctaHref={fallbackHref}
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
  const pendingChangeOrder = changeOrders.find((changeOrder) => changeOrder.status === "proposed") || null;
  const invoiceSources = approvedInvoiceSources(project);
  const remainingApprovedScope = Math.max(
    0,
    approvedScopeValue(project) - project.invoices.reduce((sum, invoice) => sum + invoice.amount_cents, 0),
  );
  const canSendEstimate = ["draft", "approved", "scheduled"].includes(project.item.project.status);
  const canStartWork =
    role === "contractor" &&
    project.estimates.some((estimate) => estimate.status === "approved") &&
    ["approved", "scheduled"].includes(project.item.project.status);
  const canSubmitCompletion = project.item.project.status === "in_progress" && !pendingChangeOrder;
  const canProposeChangeOrder =
    role === "contractor" && ["approved", "scheduled", "in_progress", "blocked"].includes(project.item.project.status);

  const totalFiles =
    (project.item.work_request?.attachments?.length || 0) +
    completionClaims.reduce((sum, claim) => sum + (claim.attachments?.length || 0), 0);

  const tabs: Array<{ id: WorkspaceTabID; label: string; count?: number }> = [
    { id: "overview", label: "Overview" },
    { id: "scope", label: "Scope", count: project.estimates.length + changeOrders.length },
    { id: "schedule", label: "Schedule", count: project.appointments.length },
    { id: "updates", label: "Updates", count: workUpdates.length + project.messages.length },
    { id: "files", label: "Files", count: totalFiles },
    { id: "payments", label: "Payments", count: project.invoices.length },
  ];

  function handleTabKeyDown(event: KeyboardEvent<HTMLButtonElement>, currentIndex: number) {
    let nextIndex = -1;
    if (event.key === "ArrowRight") nextIndex = (currentIndex + 1) % WORKSPACE_TAB_IDS.length;
    else if (event.key === "ArrowLeft") nextIndex = (currentIndex - 1 + WORKSPACE_TAB_IDS.length) % WORKSPACE_TAB_IDS.length;
    else if (event.key === "Home") nextIndex = 0;
    else if (event.key === "End") nextIndex = WORKSPACE_TAB_IDS.length - 1;
    if (nextIndex >= 0) {
      event.preventDefault();
      const targetTab = WORKSPACE_TAB_IDS[nextIndex];
      selectTab(targetTab);
      tabRefs.current[targetTab]?.focus();
    }
  }

  return (
    <div className="dashboard-stack">
      {actionError ? <div className="error-banner" role="alert" ref={actionErrorRef}>{actionError}</div> : null}
      {paymentNotice ? (
        <div className="form-notice" role="status">
          <span>{paymentNotice}</span>
          <button type="button" onClick={() => setPaymentNotice(null)}>Dismiss</button>
        </div>
      ) : null}

      <Panel
        title={project.item.project.title}
        description={`${project.item.property.label}, ${project.item.property.city}, ${project.item.property.region}`}
      >
        <div className="project-header-row">
          <span className={`status-pill status-${project.item.project.status}`}>
            {project.item.project.status.replaceAll("_", " ")}
          </span>
          <div className="inline-actions">
            {canStartWork ? (
              <button className="button button-primary" type="button" onClick={() => void handleStartWork()} disabled={startingWork}>
                {startingWork ? "Starting..." : "Start work"}
              </button>
            ) : null}
            <Link className="button button-secondary" href={backHref}>Back to dashboard</Link>
          </div>
        </div>
      </Panel>

      <div className="workspace-tabs-rail" role="tablist" aria-label="Project sections">
        {tabs.map((tab, index) => {
          const selected = activeTab === tab.id;
          return (
            <button
              key={tab.id}
              ref={(element) => { tabRefs.current[tab.id] = element; }}
              role="tab"
              id={`workspace-tab-${tab.id}`}
              aria-selected={selected}
              aria-controls={`workspace-panel-${tab.id}`}
              tabIndex={selected ? 0 : -1}
              className="workspace-tab"
              type="button"
              onClick={() => selectTab(tab.id)}
              onKeyDown={(event) => handleTabKeyDown(event, index)}
            >
              <span>{tab.label}</span>
              {typeof tab.count === "number" ? <span className="tab-count">{tab.count}</span> : null}
            </button>
          );
        })}
      </div>

      <div
        role="tabpanel"
        id={`workspace-panel-${activeTab}`}
        aria-labelledby={`workspace-tab-${activeTab}`}
      >
        {activeTab === "overview" ? (
          <OverviewTab
            role={role}
            userID={user.id}
            project={project}
            pendingEstimate={pendingEstimate}
            upcomingAppointment={upcomingAppointment}
            outstandingBalance={outstandingBalance}
            paidToDate={paidToDate}
            canStartWork={canStartWork}
            canSubmitCompletion={canSubmitCompletion}
            savingCompletionClaim={savingCompletionClaim}
            uploadingCompletionClaimID={uploadingCompletionClaimID}
            decisioningCompletionClaimID={decisioningCompletionClaimID}
            completionDecisionNotes={completionDecisionNotes}
            onCompletionNoteChange={(claimID, value) => setCompletionDecisionNotes((current) => ({ ...current, [claimID]: value }))}
            onCreateCompletionClaim={(event) => void handleCreateCompletionClaim(event)}
            onUploadCompletionEvidence={(event, claimID) => void handleUploadCompletionEvidence(event, claimID)}
            onCompletionClaimDecision={(claimID, decision) => void handleCompletionClaimDecision(claimID, decision)}
            savingWarranty={savingWarranty}
            onCreateWarranty={(event) => void handleCreateWarranty(event)}
            onSelectTab={selectTab}
            homeTeamAction={
              role === "homeowner" && project.item.project.status === "completed" && project.item.project.contractor_org_id ? (
                <div className="inline-actions">
                  {savedToHomeTeam ? (
                    <span className="status-pill status-approved">Saved to Home Team</span>
                  ) : (
                    <button
                      className="button button-secondary"
                      type="button"
                      disabled={savingHomeTeam}
                      onClick={() => void handleSaveProToHomeTeam()}
                    >
                      {savingHomeTeam ? "Saving..." : "Save pro to Home Team"}
                    </button>
                  )}
                </div>
              ) : null
            }
          />
        ) : null}

        {activeTab === "scope" ? (
          <ScopeTab
            role={role}
            project={project}
            pendingEstimate={pendingEstimate}
            canSendEstimate={canSendEstimate}
            canProposeChangeOrder={canProposeChangeOrder}
            savingEstimate={savingEstimate}
            decisioningEstimateID={decisioningEstimateID}
            savingChangeOrder={savingChangeOrder}
            decisioningChangeOrderID={decisioningChangeOrderID}
            changeOrderDecisionNotes={changeOrderDecisionNotes}
            onChangeOrderNoteChange={(id, value) => setChangeOrderDecisionNotes((current) => ({ ...current, [id]: value }))}
            onCreateEstimate={(event) => void handleCreateEstimate(event)}
            onEstimateDecision={(estimateID, decision) => void handleEstimateDecision(estimateID, decision)}
            onCreateChangeOrder={(event) => void handleCreateChangeOrder(event)}
            onChangeOrderDecision={(changeOrderID, decision) => void handleChangeOrderDecision(changeOrderID, decision)}
          />
        ) : null}

        {activeTab === "schedule" ? (
          <ScheduleTab
            role={role}
            project={project}
            upcomingAppointment={upcomingAppointment}
            savingAppointment={savingAppointment}
            decisioningAppointmentID={decisioningAppointmentID}
            cancellingAppointmentID={cancellingAppointmentID}
            appointmentDecisionNotes={appointmentDecisionNotes}
            onAppointmentNoteChange={(id, value) => setAppointmentDecisionNotes((current) => ({ ...current, [id]: value }))}
            onCreateAppointment={(event) => void handleCreateAppointment(event)}
            onAppointmentDecision={(appointmentID, decision) => void handleAppointmentDecision(appointmentID, decision)}
            onCancelAppointment={(appointmentID) => void handleCancelAppointment(appointmentID)}
          />
        ) : null}

        {activeTab === "updates" ? (
          <UpdatesTab
            role={role}
            project={project}
            savingWorkUpdate={savingWorkUpdate}
            savingMessage={savingMessage}
            onCreateWorkUpdate={(event) => void handleCreateWorkUpdate(event)}
            onCreateMessage={(event) => void handleCreateMessage(event)}
          />
        ) : null}

        {activeTab === "files" ? (
          <FilesTab
            role={role}
            userID={user.id}
            project={project}
            uploadingCompletionClaimID={uploadingCompletionClaimID}
            onUploadCompletionEvidence={(event, claimID) => void handleUploadCompletionEvidence(event, claimID)}
          />
        ) : null}

        {activeTab === "payments" ? (
          <PaymentsTab
            role={role}
            project={project}
            outstandingBalance={outstandingBalance}
            remainingApprovedScope={remainingApprovedScope}
            invoiceSources={invoiceSources}
            savingInvoice={savingInvoice}
            payingInvoiceID={payingInvoiceID}
            payingOnlineInvoiceID={payingOnlineInvoiceID}
            onCreateInvoice={(event) => void handleCreateInvoice(event)}
            onRecordInvoicePayment={(event, invoiceID) => void handleRecordInvoicePayment(event, invoiceID)}
            onOnlineInvoicePayment={(invoiceID) => void handleOnlineInvoicePayment(invoiceID)}
          />
        ) : null}
      </div>
    </div>
  );
}
