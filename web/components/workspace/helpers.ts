import type { Estimate, Invoice, ProjectDetail, ProjectMessage } from "@/lib/types";

export type WorkspaceRole = "homeowner" | "contractor";
export type WorkspaceTabID = "overview" | "scope" | "schedule" | "updates" | "files" | "payments";

export const WORKSPACE_TAB_IDS: WorkspaceTabID[] = [
  "overview",
  "scope",
  "schedule",
  "updates",
  "files",
  "payments",
];

export function isWorkspaceTabID(value: string): value is WorkspaceTabID {
  return (WORKSPACE_TAB_IDS as string[]).includes(value);
}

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

export function validateCompletionEvidence(files: File[], existingCount = 0, requireSelection = false) {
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

export function datetimeLocalToISOString(value: FormDataEntryValue | null) {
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

export function formatMoney(cents: number) {
  return new Intl.NumberFormat("en-US", {
    style: "currency",
    currency: "USD",
  }).format(cents / 100);
}

export function formatTimestamp(value?: string) {
  if (!value) {
    return "";
  }
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }
  return new Intl.DateTimeFormat(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
  }).format(date);
}

export function capitalizeLabel(value: string) {
  const clean = value.replaceAll("-", " ").replaceAll("_", " ").trim();
  if (!clean) return "";
  return clean[0].toUpperCase() + clean.slice(1);
}

export function formatFileSize(bytes: number) {
  if (bytes < 1024 * 1024) {
    return `${Math.max(1, Math.round(bytes / 1024))} KB`;
  }
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

export function latestPendingEstimate(estimates: Estimate[]) {
  return estimates.find((estimate) => estimate.status === "sent") || null;
}

export function nextUpcomingAppointment(project: ProjectDetail) {
  const now = Date.now();
  const upcoming = project.appointments
    .filter((appointment) => appointment.status === "scheduled" && new Date(appointment.ends_at).getTime() >= now)
    .sort((a, b) => new Date(a.starts_at).getTime() - new Date(b.starts_at).getTime());
  return upcoming[0] || null;
}

export function totalOutstandingBalance(invoices: Invoice[]) {
  return invoices.reduce((sum, invoice) => sum + invoice.outstanding_amount_cents, 0);
}

export function totalPaidAmount(invoices: Invoice[]) {
  return invoices.reduce((sum, invoice) => sum + invoice.amount_paid_cents, 0);
}

export function approvedScopeValue(project: ProjectDetail) {
  const approvedEstimate = project.estimates.find((estimate) => estimate.status === "approved");
  const approvedChanges = (project.change_orders || [])
    .filter((changeOrder) => changeOrder.status === "approved")
    .reduce((sum, changeOrder) => sum + changeOrder.total_delta_cents, 0);
  return (approvedEstimate?.total_amount_cents || 0) + approvedChanges;
}

export type ApprovedInvoiceSource = {
  type: "estimate" | "change_order";
  id: string;
  label: string;
  approvedCents: number;
  remainingCents: number;
};

export function approvedInvoiceSources(project: ProjectDetail): ApprovedInvoiceSource[] {
  const used = new Map<string, number>();
  for (const invoice of project.invoices) {
    for (const allocation of invoice.allocations || []) {
      const key = `${allocation.source_type}:${allocation.source_id}`;
      used.set(key, (used.get(key) || 0) + allocation.amount_cents);
    }
  }
  const sources: Array<Omit<ApprovedInvoiceSource, "remainingCents">> = project.estimates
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

export function authorLabel(message: ProjectMessage) {
  if (message.author_label) {
    return message.author_label;
  }
  if (message.author_role === "homeowner") {
    return "Homeowner";
  }
  return "Contractor";
}
