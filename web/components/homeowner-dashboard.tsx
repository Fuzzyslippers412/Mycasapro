"use client";

import Link from "next/link";
import { FormEvent, ReactNode, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useAuth } from "@/components/auth-context";
import { Dialog } from "@/components/dialog";
import { HomePassportSection } from "@/components/home-passport/home-passport-section";
import { SiteShell } from "@/components/site-shell";
import { TenkiangConnection } from "@/components/tenkiang-connection";
import { apiError, apiFetch, appURL } from "@/lib/api";
import type {
  GuestEstimate,
  HomePassport,
  HomeSpace,
  HomeTeamMember,
  HomeownerDashboard,
  OpportunityInterest,
  ProjectWorkspaceItem,
  Property,
  WorkRequest,
  WorkRequestInvite,
} from "@/lib/types";

const maxAttachmentBytes = 10 * 1024 * 1024;
const allowedAttachmentTypes = new Set(["image/jpeg", "image/png", "image/webp", "image/heic", "image/heif", "application/pdf"]);
const allowedAttachmentExtensions = new Set(["jpg", "jpeg", "png", "webp", "heic", "heif", "pdf"]);

function emptyDashboard(homeownerID: string): HomeownerDashboard {
  return {
    homeowner_user_id: homeownerID,
    summary: {
      property_count: 0,
      open_repair_count: 0,
      pending_approval_count: 0,
      scheduled_visit_count: 0,
      active_project_count: 0,
      completed_project_count: 0,
      outstanding_invoice_count: 0,
      outstanding_amount_cents: 0,
      requests_by_status: {},
    },
    properties: [],
    work_requests: [],
    active_projects: [],
    project_history: [],
    upcoming_visits: [],
    open_invoices: [],
    pending_approvals: [],
  };
}

function emptyPassport(property: Property): HomePassport {
  return {
    property,
    spaces: [],
    assets: [],
    documents: [],
    team_members: [],
  };
}

export function HomeownerDashboardView() {
  const { user } = useAuth();
  const [dashboard, setDashboard] = useState<HomeownerDashboard>(() => emptyDashboard(user.id));
  const [selectedPropertyID, setSelectedPropertyID] = useState<string>("");
  const [passport, setPassport] = useState<HomePassport | null>(null);
  const [loadingPassport, setLoadingPassport] = useState(false);
  const [savingTeamProjectID, setSavingTeamProjectID] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [savingProperty, setSavingProperty] = useState(false);
  const [addPropertyOpen, setAddPropertyOpen] = useState(false);
  const [savingRequest, setSavingRequest] = useState(false);
  const [requestOpen, setRequestOpen] = useState(false);
  const [requestPropertyID, setRequestPropertyID] = useState<string>("");
  const [requestArea, setRequestArea] = useState<string>("");
  const [requestPropertySpaces, setRequestPropertySpaces] = useState<HomeSpace[]>([]);
  const [pendingInvitePro, setPendingInvitePro] = useState<HomeTeamMember | null>(null);
  const [inviteRecipientName, setInviteRecipientName] = useState<string>("");
  const [inviteRecipientPhone, setInviteRecipientPhone] = useState<string>("");
  const [inviteRecipientEmail, setInviteRecipientEmail] = useState<string>("");
  const [sharingRequest, setSharingRequest] = useState<WorkRequest | null>(null);
  const [shareResult, setShareResult] = useState<{ invite: WorkRequestInvite; share_url: string } | null>(null);
  const [invites, setInvites] = useState<WorkRequestInvite[]>([]);
  const [loadingInvites, setLoadingInvites] = useState(false);
  const [creatingInvite, setCreatingInvite] = useState(false);
  const [emailDeliveryAvailable, setEmailDeliveryAvailable] = useState(false);
  const [openRequestsAvailable, setOpenRequestsAvailable] = useState(false);
  const [familyAIEnabled, setFamilyAIEnabled] = useState(false);
  const [copiedInvite, setCopiedInvite] = useState(false);
  const [textRecipientPhone, setTextRecipientPhone] = useState("");
  const [estimateRequest, setEstimateRequest] = useState<WorkRequest | null>(null);
  const [guestEstimates, setGuestEstimates] = useState<GuestEstimate[]>([]);
  const [loadingEstimates, setLoadingEstimates] = useState(false);
  const [decidingGuestEstimateID, setDecidingGuestEstimateID] = useState<string | null>(null);
  const [interestRequest, setInterestRequest] = useState<WorkRequest | null>(null);
  const [opportunityInterests, setOpportunityInterests] = useState<OpportunityInterest[]>([]);
  const [loadingInterests, setLoadingInterests] = useState(false);
  const [updatingVisibilityID, setUpdatingVisibilityID] = useState<string | null>(null);
  const [awardingInterestID, setAwardingInterestID] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const propertyStorageKey = `mycasapro:selected-property:${user.id}`;

  useEffect(() => {
    try {
      const saved = window.localStorage.getItem(propertyStorageKey);
      if (saved) setSelectedPropertyID(saved);
    } catch {
      // Ignore storage availability errors.
    }
  }, [propertyStorageKey]);

  const selectProperty = useCallback((propertyID: string) => {
    setSelectedPropertyID(propertyID);
    try {
      window.localStorage.setItem(propertyStorageKey, propertyID);
    } catch {
      // Ignore storage availability errors.
    }
  }, [propertyStorageKey]);

  const loadDashboard = useCallback(async (background = false) => {
    if (!background) {
      setLoading(true);
      setError(null);
    }
    try {
      const response = await apiFetch(`/api/v1/homeowners/${user.id}/dashboard`);
      if (!response.ok) throw new Error(await apiError(response, "Unable to load your home"));
      setDashboard((await response.json()) as HomeownerDashboard);
    } catch (err) {
      if (!background) setError(err instanceof Error ? err.message : "Unable to load your home");
    } finally {
      if (!background) setLoading(false);
    }
  }, [user.id]);

  const currentProperty = useMemo(() => {
    if (dashboard.properties.length === 0) return undefined;
    return dashboard.properties.find((property) => property.id === selectedPropertyID) || dashboard.properties[0];
  }, [dashboard.properties, selectedPropertyID]);

  const latestPropertyIDRef = useRef<string | undefined>(currentProperty?.id);
  latestPropertyIDRef.current = currentProperty?.id;

  const loadPassport = useCallback(async () => {
    const activeID = latestPropertyIDRef.current;
    if (!activeID) {
      setPassport(null);
      return;
    }
    setLoadingPassport(true);
    try {
      const response = await apiFetch(`/api/v1/homeowners/${user.id}/properties/${activeID}/passport`);
      if (!response.ok) return;
      const data = (await response.json()) as HomePassport;
      if (latestPropertyIDRef.current === activeID) {
        setPassport(data);
      }
    } catch {
      // Keep last known or empty passport state.
    } finally {
      if (latestPropertyIDRef.current === activeID) {
        setLoadingPassport(false);
      }
    }
  }, [user.id]);

  useEffect(() => {
    void loadPassport();
  }, [currentProperty?.id, loadPassport]);

  useEffect(() => {
    void loadDashboard();
    void loadCapabilities();
    const refresh = () => {
      if (document.visibilityState === "visible") {
        void loadDashboard(true);
      }
    };
    const interval = window.setInterval(refresh, 15_000);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      window.clearInterval(interval);
      document.removeEventListener("visibilitychange", refresh);
    };
  }, [loadDashboard]);

  async function loadCapabilities() {
    try {
      const response = await apiFetch("/api/v1/meta");
      if (!response.ok) return;
      const payload = (await response.json()) as { email_delivery?: boolean; open_requests?: boolean; family_ai_enabled?: boolean };
      setOpenRequestsAvailable(Boolean(payload.open_requests));
      setEmailDeliveryAvailable(Boolean(payload.email_delivery));
      setFamilyAIEnabled(Boolean(payload.family_ai_enabled));
    } catch {
      setEmailDeliveryAvailable(false);
      setFamilyAIEnabled(false);
    }
  }

  const activePassport = useMemo(() => {
    if (!currentProperty) return null;
    if (passport && passport.property.id === currentProperty.id) return passport;
    return emptyPassport(currentProperty);
  }, [currentProperty, passport]);

  useEffect(() => {
    if (!requestOpen) return;
    if (!requestPropertyID && currentProperty) {
      setRequestPropertyID(currentProperty.id);
      return;
    }
    if (activePassport && requestPropertyID === activePassport.property.id) {
      setRequestPropertySpaces(activePassport.spaces);
      return;
    }
    if (!requestPropertyID) return;
    let active = true;
    void apiFetch(`/api/v1/homeowners/${user.id}/properties/${requestPropertyID}/spaces`)
      .then(async (res) => (res.ok ? ((await res.json()) as { spaces: HomeSpace[] }) : { spaces: [] }))
      .then((payload) => {
        if (active) setRequestPropertySpaces(payload.spaces);
      })
      .catch(() => {
        if (active) setRequestPropertySpaces([]);
      });
    return () => {
      active = false;
    };
  }, [activePassport, currentProperty, requestOpen, requestPropertyID, user.id]);

  const propertyByID = useMemo(
    () => new Map(dashboard.properties.map((property) => [property.id, property])),
    [dashboard.properties],
  );
  const invitationDeliveryPending = invites.some((invite) => invite.delivery_status === "queued" || invite.delivery_status === "processing");

  useEffect(() => {
    if (!sharingRequest || !invitationDeliveryPending) return;
    const requestID = sharingRequest.id;
    const interval = window.setInterval(async () => {
      try {
        const response = await apiFetch(`/api/v1/homeowners/${user.id}/work-requests/${requestID}/invites`);
        if (!response.ok) return;
        const payload = (await response.json()) as { invites: WorkRequestInvite[] };
        setInvites(payload.invites);
        setShareResult((current) => {
          if (!current) return current;
          const refreshed = payload.invites.find((invite) => invite.id === current.invite.id);
          return refreshed ? { ...current, invite: refreshed } : current;
        });
      } catch {
        // Ignore transient refresh failures.
      }
    }, 4000);
    return () => window.clearInterval(interval);
  }, [invitationDeliveryPending, sharingRequest, user.id]);

  async function handleCreateProperty(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const formData = new FormData(form);
    const hadProperties = dashboard.properties.length > 0;
    setSavingProperty(true);
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/homeowners/${user.id}/properties`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          label: formData.get("label"),
          address_line_1: formData.get("address_line_1"),
          address_line_2: formData.get("address_line_2"),
          city: formData.get("city"),
          region: formData.get("region"),
          postal_code: formData.get("postal_code"),
          country_code: formData.get("country_code"),
        }),
      });
      if (!response.ok) throw new Error(await apiError(response, "Unable to save this property"));
      const created = (await response.json()) as Property;
      form.reset();
      selectProperty(created.id);
      setPassport(emptyPassport(created));
      setAddPropertyOpen(false);
      await loadDashboard(true);
      if (hadProperties) {
        setNotice(`Switched to ${created.label}. Records for each home remain separate.`);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to save this property");
    } finally {
      setSavingProperty(false);
    }
  }

  function openRequest(prefillMember?: HomeTeamMember) {
    setError(null);
    setRequestPropertyID(currentProperty?.id || "");
    setRequestArea("");
    setPendingInvitePro(prefillMember || null);
    setRequestOpen(true);
  }

  async function handleCreateWorkRequest(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const formData = new FormData(form);
    const targetPropertyID = String(formData.get("property_id") || "");
    const attachments = formData.getAll("attachments").filter((value): value is File => value instanceof File && value.size > 0);
    if (attachments.length > 5) {
      setError("Choose no more than five photos or documents.");
      return;
    }
    const invalidAttachment = attachments.find((file) => file.size > maxAttachmentBytes || !isAllowedAttachment(file));
    if (invalidAttachment) {
      setError(`${invalidAttachment.name} must be a JPEG, PNG, WebP, HEIC, or PDF no larger than 10 MB.`);
      return;
    }
    setSavingRequest(true);
    setError(null);
    setNotice(null);
    const followUpMember = pendingInvitePro;
    try {
      const response = await apiFetch(`/api/v1/homeowners/${user.id}/work-requests`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          property_id: targetPropertyID,
          title: formData.get("title"),
          category: formData.get("category"),
          area: requestArea || formData.get("area"),
          urgency: formData.get("urgency"),
          description: formData.get("description"),
          preferred_timing: formData.get("preferred_timing"),
          visibility: formData.get("visibility") || "private",
        }),
      });
      if (!response.ok) throw new Error(await apiError(response, "Unable to report this issue"));
      const workRequest = (await response.json()) as WorkRequest;
      for (const file of attachments) {
        const uploadBody = new FormData();
        uploadBody.append("file", file);
        const uploadResponse = await apiFetch(`/api/v1/homeowners/${user.id}/work-requests/${workRequest.id}/attachments`, {
          method: "POST",
          body: uploadBody,
        });
        if (!uploadResponse.ok) {
          throw new AttachmentUploadError(await apiError(uploadResponse, `Unable to attach ${file.name}`));
        }
      }
      form.reset();
      setRequestArea("");
      setPendingInvitePro(null);
      if (targetPropertyID) selectProperty(targetPropertyID);
      setRequestOpen(false);
      await loadDashboard(true);
      if (followUpMember) {
        await openShareRequest(workRequest, followUpMember);
      }
    } catch (err) {
      if (err instanceof AttachmentUploadError) {
        form.reset();
        setRequestArea("");
        setPendingInvitePro(null);
        setRequestOpen(false);
        await loadDashboard(true);
        setNotice(`The repair request was saved, but a file could not be attached. ${err.message}`);
      } else {
        setError(err instanceof Error ? err.message : "Unable to report this issue");
      }
    } finally {
      setSavingRequest(false);
    }
  }

  function applyHomeTeamRecipient(member: HomeTeamMember) {
    setInviteRecipientName(member.display_name);
    setInviteRecipientPhone(member.phone || "");
    setInviteRecipientEmail(member.email || "");
  }

  async function openShareRequest(request: WorkRequest, prefillMember?: HomeTeamMember) {
    setSharingRequest(request);
    setShareResult(null);
    setCopiedInvite(false);
    setTextRecipientPhone(prefillMember?.phone || "");
    setInviteRecipientName(prefillMember?.display_name || "");
    setInviteRecipientPhone(prefillMember?.phone || "");
    setInviteRecipientEmail(prefillMember?.email || "");
    setInvites([]);
    setLoadingInvites(true);
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/homeowners/${user.id}/work-requests/${request.id}/invites`);
      if (!response.ok) throw new Error(await apiError(response, "Unable to load share links"));
      const payload = (await response.json()) as { invites: WorkRequestInvite[] };
      setInvites(payload.invites);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to load share links");
    } finally {
      setLoadingInvites(false);
    }
  }

  function handleInviteFromHomeTeam(member: HomeTeamMember) {
    const activePropertyID = currentProperty?.id || "";
    const openForProperty = dashboard.work_requests.filter(
      (req) => req.property_id === activePropertyID && req.status !== "converted" && req.status !== "declined",
    );
    if (openForProperty.length > 0) {
      void openShareRequest(openForProperty[0], member);
    } else {
      openRequest(member);
    }
  }

  async function saveCompletedProToHomeTeam(item: ProjectWorkspaceItem) {
    setSavingTeamProjectID(item.project.id);
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/homeowners/${user.id}/properties/${item.property.id}/team`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          contractor_org_id: item.project.contractor_org_id,
          last_project_id: item.project.id,
          display_name: item.contractor_name || "Project contractor",
          trade: item.work_request?.category || "",
          email: item.contractor_email || "",
          notes: `Completed ${item.project.title}`,
        }),
      });
      if (!response.ok) throw new Error(await apiError(response, "Unable to save professional to Home Team"));
      await loadPassport();
      setNotice(`Saved ${item.contractor_name || "contractor"} to the Home Team for ${item.property.label}.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to save professional to Home Team");
    } finally {
      setSavingTeamProjectID(null);
    }
  }

  async function createInvite(recipient?: { name: string; email: string }) {
    if (!sharingRequest) return null;
    setCreatingInvite(true);
    setCopiedInvite(false);
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/homeowners/${user.id}/work-requests/${sharingRequest.id}/invites`, {
        method: "POST",
        headers: recipient ? { "Content-Type": "application/json" } : undefined,
        body: recipient ? JSON.stringify({ recipient_name: recipient.name, recipient_email: recipient.email }) : undefined,
      });
      if (!response.ok) throw new Error(await apiError(response, "Unable to create a share link"));
      const result = (await response.json()) as { invite: WorkRequestInvite; share_url: string };
      setShareResult(result);
      setInvites((current) => [result.invite, ...current]);
      return result;
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to create the invitation");
      return null;
    } finally {
      setCreatingInvite(false);
    }
  }

  async function sendInviteEmail(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const result = await createInvite({
      name: inviteRecipientName.trim(),
      email: inviteRecipientEmail.trim(),
    });
    if (result) {
      setInviteRecipientEmail("");
    }
  }

  async function sendInviteText(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const phone = inviteRecipientPhone.trim();
    const name = inviteRecipientName.trim();
    if (phone.replace(/\D/g, "").length < 7) {
      setError("Enter a valid mobile number before creating the text invitation.");
      return;
    }
    const result = await createInvite({ name, email: "" });
    if (!result) return;

    setTextRecipientPhone(phone);
    window.location.href = shareViaTextURL(result.share_url, phone, name);
  }

  async function copyShareLink() {
    if (!shareResult) return;
    try {
      await navigator.clipboard.writeText(shareResult.share_url);
      setCopiedInvite(true);
    } catch {
      setCopiedInvite(false);
    }
  }

  async function revokeInvite(inviteID: string) {
    if (!sharingRequest) return;
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/homeowners/${user.id}/work-requests/${sharingRequest.id}/invites/${inviteID}/revoke`, { method: "POST" });
      if (!response.ok) throw new Error(await apiError(response, "Unable to revoke this link"));
      const revoked = (await response.json()) as WorkRequestInvite;
      setInvites((current) => current.map((invite) => (invite.id === revoked.id ? revoked : invite)));
      if (shareResult?.invite.id === revoked.id) setShareResult(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to revoke this link");
    }
  }

  async function openGuestEstimates(request: WorkRequest) {
    setEstimateRequest(request);
    setGuestEstimates([]);
    setLoadingEstimates(true);
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/homeowners/${user.id}/work-requests/${request.id}/guest-estimates`);
      if (!response.ok) throw new Error(await apiError(response, "Unable to load estimates"));
      const payload = (await response.json()) as { estimates: GuestEstimate[] };
      setGuestEstimates(payload.estimates);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to load estimates");
    } finally {
      setLoadingEstimates(false);
    }
  }

  async function decideGuestEstimate(estimate: GuestEstimate, decision: "approve" | "reject") {
    if (!estimateRequest) return;
    setDecidingGuestEstimateID(estimate.id);
    setError(null);
    setNotice(null);
    try {
      const response = await apiFetch(`/api/v1/homeowners/${user.id}/work-requests/${estimateRequest.id}/guest-estimates/${estimate.id}/${decision}`, {
        method: "POST",
      });
      if (!response.ok) throw new Error(await apiError(response, "Unable to update this estimate"));
      const result = (await response.json()) as { estimate: GuestEstimate; project?: { id: string } };
      setGuestEstimates((current) =>
        current.map((item) => {
          if (item.id === result.estimate.id) return result.estimate;
          if (decision === "approve" && item.status === "submitted") return { ...item, status: "rejected" as const };
          return item;
        }),
      );
      if (decision === "approve" && result.project) {
        setNotice(`Job awarded to ${estimate.business_name || estimate.contractor_name}. The approved scope is now in the project workspace.`);
        setEstimateRequest(null);
      } else {
        setNotice(`Estimate from ${estimate.business_name || estimate.contractor_name} declined.`);
      }
      await loadDashboard(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to update this estimate");
    } finally {
      setDecidingGuestEstimateID(null);
    }
  }

  async function publishToMarketplace(request: WorkRequest) {
    setUpdatingVisibilityID(request.id);
    setError(null);
    setNotice(null);
    try {
      const response = await apiFetch(`/api/v1/homeowners/${user.id}/work-requests/${request.id}/visibility`, {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ visibility: "qualified_marketplace" }),
      });
      if (!response.ok) throw new Error(await apiError(response, "Unable to publish this request"));
      await loadDashboard(true);
      setNotice("The request is now visible to contractor accounts on this installation. MyCasaPro has not checked their credentials. Your address and files remain private until you award the job.");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to publish this request");
    } finally {
      setUpdatingVisibilityID(null);
    }
  }

  async function openOpportunityInterests(request: WorkRequest) {
    setInterestRequest(request);
    setOpportunityInterests([]);
    setLoadingInterests(true);
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/homeowners/${user.id}/work-requests/${request.id}/interests`);
      if (!response.ok) throw new Error(await apiError(response, "Unable to load contractor interest"));
      const payload = (await response.json()) as { interests: OpportunityInterest[] };
      setOpportunityInterests(payload.interests);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to load contractor interest");
    } finally {
      setLoadingInterests(false);
    }
  }

  async function awardOpportunity(interest: OpportunityInterest) {
    if (!interestRequest) return;
    setAwardingInterestID(interest.id);
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/homeowners/${user.id}/work-requests/${interestRequest.id}/awards`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ interest_id: interest.id }),
      });
      if (!response.ok) throw new Error(await apiError(response, "Unable to award this request"));
      setInterestRequest(null);
      setOpportunityInterests([]);
      await loadDashboard(true);
      setNotice(`${interest.organization_name} now has the job. The address, files, and project workspace are available only to that company.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to award this request");
    } finally {
      setAwardingInterestID(null);
    }
  }

  const hasProperties = dashboard.properties.length > 0;
  useEffect(() => {
    if (loading || !hasProperties) return;
    const scrollToHash = () => {
      const targetID = window.location.hash.replace(/^#/, "");
      if (!targetID) return;
      if (targetID === "overview") {
        window.scrollTo({ top: 0 });
        return;
      }
      document.getElementById(targetID)?.scrollIntoView({ block: "start" });
    };
    const frame = window.requestAnimationFrame(scrollToHash);
    window.addEventListener("hashchange", scrollToHash);
    return () => {
      window.cancelAnimationFrame(frame);
      window.removeEventListener("hashchange", scrollToHash);
    };
  }, [hasProperties, loading]);

  if (loading) {
    return (
      <SiteShell role="homeowner" title={`Welcome, ${firstName(user.display_name)}`} description="Loading your home record...">
        <DashboardSkeleton />
      </SiteShell>
    );
  }

  if (dashboard.properties.length === 0) {
    return (
      <SiteShell role="homeowner" onboarding title={`Welcome, ${firstName(user.display_name)}`} description="Set up the first real record for your home.">
        <section className="onboarding-layout">
          <div className="onboarding-intro">
            <p className="kicker">Your first home</p>
            <h2>Add your home</h2>
            <p>This address becomes its own private record for repairs, visits, documents, and the people you trust to care for it.</p>
            <ul className="plain-check-list">
              <li>Nothing is shared until you choose to request work.</li>
              <li>Every future repair stays with this home.</li>
              <li>You can add another property at any time.</li>
            </ul>
          </div>
          <PropertyForm onSubmit={handleCreateProperty} saving={savingProperty} error={error} />
        </section>
        {familyAIEnabled ? <TenkiangConnection /> : null}
      </SiteShell>
    );
  }

  const activePropertyID = currentProperty?.id || "";
  const propertyRequests = dashboard.work_requests.filter((request) => request.property_id === activePropertyID);
  const visiblePropertyRequests = propertyRequests.filter((request) => request.status !== "converted");
  const openPropertyRequests = propertyRequests.filter((request) => request.status !== "converted" && request.status !== "declined");
  const propertyActiveProjects = dashboard.active_projects.filter((item) => item.project.property_id === activePropertyID);
  const propertyHistory = dashboard.project_history.filter((item) => item.project.property_id === activePropertyID);
  const propertyCompletedCount = propertyHistory.filter((item) => item.project.status === "completed" || item.project.status === "closed").length;
  const propertyVisits = (dashboard.upcoming_visits || []).filter((visit) => visit.property_id === activePropertyID);
  const propertyOpenInvoices = (dashboard.open_invoices || []).filter((invoice) => invoice.property_id === activePropertyID);
  const propertyApprovals = (dashboard.pending_approvals || []).filter((approval) => approval.property_id === activePropertyID);
  const propertyOpenRepairCount = propertyActiveProjects.length + openPropertyRequests.length;
  const propertyOutstandingCents = propertyOpenInvoices.reduce((sum, invoice) => sum + invoice.outstanding_amount_cents, 0);
  const savedOrgIDs = new Set(
    (activePassport?.team_members || [])
      .map((member) => member.contractor_org_id)
      .filter((id): id is string => Boolean(id)),
  );

  const dialogOpen = requestOpen || addPropertyOpen || Boolean(sharingRequest || estimateRequest || interestRequest);
  const attentionCount = propertyApprovals.length + propertyOpenInvoices.length;
  const nextVisit = propertyVisits[0];
  const firstOpenInvoice = propertyOpenInvoices[0];
  const firstApproval = propertyApprovals[0];
  const firstQuotedRequest = firstApproval?.work_request_id
    ? propertyRequests.find((request) => request.id === firstApproval.work_request_id)
    : undefined;
  const firstApprovalHref = firstApproval?.project_id
    ? `/homeowner/projects/${firstApproval.project_id}${firstApproval.kind === "appointment" ? "#schedule" : firstApproval.kind === "completion" ? "#overview" : "#scope"}`
    : undefined;

  return (
    <SiteShell
      role="homeowner"
      title={currentProperty?.label || `Welcome back, ${firstName(user.display_name)}`}
      description={currentProperty ? formatAddress(currentProperty) : undefined}
      action={<button className="primary-button" type="button" onClick={() => openRequest()}>Report an issue</button>}
    >
      <div className="property-switcher-bar" aria-label="Property selection">
        <div className="property-switcher-controls">
          {dashboard.properties.length > 1 ? (
            <label className="property-switcher-label">
              <span>Active home</span>
              <select
                aria-label="Active home"
                value={activePropertyID}
                onChange={(event) => selectProperty(event.target.value)}
              >
                {dashboard.properties.map((property) => (
                  <option key={property.id} value={property.id}>
                    {property.label}
                  </option>
                ))}
              </select>
            </label>
          ) : null}
          <span className="property-switcher-meta">
            {dashboard.properties.length === 1 ? "1 property in your register" : `${dashboard.properties.length} properties in your register`}
          </span>
        </div>
        <button
          className="secondary-button"
          type="button"
          onClick={() => {
            setError(null);
            setAddPropertyOpen(true);
          }}
        >
          Add property
        </button>
      </div>

      {error && !dialogOpen ? <div className="form-error page-error" role="alert">{error}<button type="button" onClick={() => void loadDashboard()}>Try again</button></div> : null}
      {notice ? <div className="form-notice page-error" role="status"><span>{notice}</span><button type="button" onClick={() => setNotice(null)}>Dismiss</button></div> : null}

      <section className="dashboard-layout" id="overview">
        <div className="dashboard-primary">
          <section className="section-card attention-card">
            <div className="section-heading-row">
              <div><p className="kicker">Priority</p><h2>Needs your attention</h2></div>
              {attentionCount > 0 ? <span className="count-badge">{attentionCount}</span> : null}
            </div>
            {attentionCount === 0 ? (
              <div className="clear-state"><span className="clear-state-icon">✓</span><div><strong>You’re all caught up</strong><p>No project decisions or invoices need attention right now.</p></div></div>
            ) : (
              <div className="action-list">
                {propertyApprovals.length > 0 ? (
                  <ActionRow
                    tone="warning"
                    title={`${propertyApprovals.length} project decision${propertyApprovals.length === 1 ? "" : "s"} waiting`}
                    detail={firstApproval ? `Next: ${firstApproval.title}. Review pending estimates, visit proposals, or completion handoffs.` : "Review pending estimates, visit proposals, or completion handoffs."}
                    href={firstApprovalHref}
                    onClick={!firstApprovalHref && firstQuotedRequest ? () => void openGuestEstimates(firstQuotedRequest) : undefined}
                  />
                ) : null}
                {propertyOpenInvoices.length > 0 ? (
                  <ActionRow
                    tone="urgent"
                    title={`${formatMoney(propertyOutstandingCents)} across ${propertyOpenInvoices.length} open invoice${propertyOpenInvoices.length === 1 ? "" : "s"}`}
                    detail={firstOpenInvoice ? `${firstOpenInvoice.summary} for ${firstOpenInvoice.project_title} is due ${formatShortDate(firstOpenInvoice.due_at)}.` : "Open the related project to review the payment record."}
                    href={firstOpenInvoice ? `/homeowner/projects/${firstOpenInvoice.project_id}#payments` : undefined}
                  />
                ) : null}
              </div>
            )}
          </section>

          <section className="section-card" id="repairs">
            <div className="section-heading-row">
              <div><p className="kicker">Work in motion</p><h2>Active repairs</h2></div>
              <span className="section-count">{propertyOpenRepairCount} open</span>
            </div>
            {propertyActiveProjects.length === 0 && visiblePropertyRequests.length === 0 ? (
              <CompactEmpty title="No repairs reported" body="When something needs attention at this property, report it here and the full record starts immediately." action={<button className="secondary-button" type="button" onClick={() => openRequest()}>Report the first issue</button>} />
            ) : (
              <div className="repair-list">
                {propertyActiveProjects.map((item) => (
                  <Link className="repair-row" href={`/homeowner/projects/${item.project.id}`} key={item.project.id}>
                    <span className="repair-copy"><strong>{item.project.title}</strong><small>{item.contractor_name || "Assigned contractor"}</small></span>
                    <StatusBadge status={item.project.status} />
                    <span className="row-arrow">→</span>
                  </Link>
                ))}
                {visiblePropertyRequests.map((request) => (
                  <RepairRequestRow
                    key={request.id}
                    request={request}
                    property={propertyByID.get(request.property_id)}
                    homeownerID={user.id}
                    onShare={() => void openShareRequest(request)}
                    onViewEstimates={() => void openGuestEstimates(request)}
                    onPublish={openRequestsAvailable ? () => void publishToMarketplace(request) : undefined}
                    onViewInterests={() => void openOpportunityInterests(request)}
                    publishing={updatingVisibilityID === request.id}
                  />
                ))}
              </div>
            )}
          </section>

          {propertyHistory.length > 0 ? (
            <section className="section-card" id="history">
              <div className="section-heading-row">
                <div><p className="kicker">Completed repairs</p><h2>Completed work</h2></div>
                <span className="section-count">{propertyCompletedCount}</span>
              </div>
              <div className="repair-list">
                {propertyHistory.map((item) => {
                  const alreadyInTeam = Boolean(item.project.contractor_org_id && savedOrgIDs.has(item.project.contractor_org_id));
                  return (
                    <article className="repair-row" key={item.project.id}>
                      <Link className="repair-copy" href={`/homeowner/projects/${item.project.id}`}>
                        <strong>{item.project.title}</strong>
                        <small>{item.contractor_name || "Completed project record"}</small>
                      </Link>
                      <StatusBadge status={item.project.status} />
                      <span className="repair-row-actions">
                        {item.project.status === "completed" && item.project.contractor_org_id ? (
                          alreadyInTeam ? (
                            <span className="status-badge status-approved">In Home Team</span>
                          ) : (
                            <button
                              type="button"
                              disabled={savingTeamProjectID === item.project.id}
                              onClick={() => void saveCompletedProToHomeTeam(item)}
                            >
                              {savingTeamProjectID === item.project.id ? "Saving..." : "Save pro to Home Team"}
                            </button>
                          )
                        ) : null}
                        <Link className="text-button" href={`/homeowner/projects/${item.project.id}`}>
                          Open
                        </Link>
                      </span>
                    </article>
                  );
                })}
              </div>
            </section>
          ) : null}
        </div>

        <aside className="dashboard-secondary">
          <section className="section-card compact-section" id="calendar">
            <p className="kicker">Schedule</p>
            <h2>Next at your home</h2>
            {nextVisit ? (
              <div className="sidebar-detail-stack">
                <div>
                  <strong>{nextVisit.title}</strong>
                  <p>{formatDateTime(nextVisit.starts_at)} to {formatTimeOnly(nextVisit.ends_at)}</p>
                  <p>
                    Project: {nextVisit.project_title}
                    {propertyVisits.length > 1 ? ` (+${propertyVisits.length - 1} more scheduled)` : ""}
                  </p>
                </div>
                <Link className="sidebar-detail-link" href={`/homeowner/projects/${nextVisit.project_id}#schedule`}>
                  Open visit schedule <span aria-hidden="true">→</span>
                </Link>
              </div>
            ) : (
              <CompactEmpty title="Nothing scheduled" body="Confirmed contractor visits for this home will appear here." />
            )}
          </section>

          <section className="section-card compact-section" id="payments">
            <p className="kicker">Money</p>
            <h2>Payment status</h2>
            {firstOpenInvoice ? (
              <>
                <div className="summary-number">
                  <strong>{formatMoney(propertyOutstandingCents)}</strong>
                  <span>{propertyOpenInvoices.length} open invoice{propertyOpenInvoices.length === 1 ? "" : "s"}</span>
                </div>
                <div className="sidebar-detail-stack">
                  <p>
                    {firstOpenInvoice.summary} for {firstOpenInvoice.project_title}, due {formatShortDate(firstOpenInvoice.due_at)}.
                  </p>
                  <Link className="sidebar-detail-link" href={`/homeowner/projects/${firstOpenInvoice.project_id}#payments`}>
                    Review invoice and pay <span aria-hidden="true">→</span>
                  </Link>
                </div>
              </>
            ) : (
              <div className="clear-inline"><span>✓</span><p>No outstanding invoices</p></div>
            )}
          </section>

          <section className="section-card home-card">
            <p className="kicker">Home register</p>
            <h2>Record totals</h2>
            <dl className="home-facts">
              <div><dt>Open repairs</dt><dd>{propertyOpenRepairCount}</dd></div>
              <div><dt>Spaces</dt><dd>{activePassport?.spaces.length || 0}</dd></div>
              <div><dt>Systems</dt><dd>{activePassport?.assets.length || 0}</dd></div>
              <div><dt>Home Team</dt><dd>{activePassport?.team_members.length || 0}</dd></div>
            </dl>
          </section>
        </aside>
      </section>

      {activePassport ? (
        <div id="home-record">
          <HomePassportSection
            homeownerID={user.id}
            passport={activePassport}
            loading={loadingPassport}
            onRefresh={loadPassport}
            onInviteTeamMember={handleInviteFromHomeTeam}
          />
        </div>
      ) : null}

      {familyAIEnabled ? <TenkiangConnection /> : null}

      {addPropertyOpen ? (
        <Dialog
          kicker="Another property"
          title="Add a property"
          error={error}
          onClose={() => {
            setAddPropertyOpen(false);
            setError(null);
          }}
        >
          <form className="modal-form" onSubmit={handleCreateProperty}>
            <PropertyFields />
            <div className="modal-actions">
              <button
                className="text-button"
                type="button"
                onClick={() => {
                  setAddPropertyOpen(false);
                  setError(null);
                }}
              >
                Cancel
              </button>
              <button className="primary-button" type="submit" disabled={savingProperty}>
                {savingProperty ? "Saving property..." : "Save property"}
              </button>
            </div>
          </form>
        </Dialog>
      ) : null}

      {requestOpen ? (
        <Dialog
          kicker="New repair"
          title="What needs attention?"
          error={error}
          onClose={() => {
            setRequestOpen(false);
            setPendingInvitePro(null);
            setError(null);
          }}
        >
          <form className="modal-form" onSubmit={handleCreateWorkRequest}>
            {pendingInvitePro ? (
              <p className="muted-copy">
                Save this repair request first, and MyCasaPro will open a private estimate link pre-filled for <strong>{pendingInvitePro.display_name}</strong>.
              </p>
            ) : null}
            <label className="field full-field">
              <span>Property</span>
              <select
                name="property_id"
                value={requestPropertyID || currentProperty?.id || ""}
                onChange={(event) => {
                  setRequestPropertyID(event.target.value);
                  setRequestArea("");
                }}
                required
              >
                {dashboard.properties.map((property) => (
                  <option key={property.id} value={property.id}>
                    {property.label}
                  </option>
                ))}
              </select>
            </label>
            <label className="field full-field"><span>Issue title</span><input name="title" required /></label>
            <div className="form-row two-columns">
              <label className="field">
                <span>Category</span>
                <select name="category" defaultValue={matchingCategory(pendingInvitePro?.trade)} required>
                  <option value="" disabled>Select a category</option>
                  <option value="plumbing">Plumbing</option>
                  <option value="electrical">Electrical</option>
                  <option value="heating-cooling">Heating and cooling</option>
                  <option value="appliance">Appliance</option>
                  <option value="roof-exterior">Roof or exterior</option>
                  <option value="general">General repair</option>
                </select>
              </label>
              <div className="field">
                <label className="field">
                  <span>Room or area</span>
                  <input
                    name="area"
                    value={requestArea}
                    onChange={(event) => setRequestArea(event.target.value)}
                    list={requestPropertySpaces.length > 0 ? "repair-room-suggestions" : undefined}
                    required
                  />
                </label>
                {requestPropertySpaces.length > 0 ? (
                  <>
                    <datalist id="repair-room-suggestions">
                      {requestPropertySpaces.map((space) => (
                        <option key={space.id} value={space.name} />
                      ))}
                    </datalist>
                    <div className="room-suggestions" aria-label="Recorded spaces">
                      {requestPropertySpaces.slice(0, 6).map((space) => (
                        <button
                          key={space.id}
                          className="room-suggestion-chip"
                          type="button"
                          onClick={() => setRequestArea(space.name)}
                        >
                          {space.name}
                        </button>
                      ))}
                    </div>
                  </>
                ) : null}
              </div>
            </div>
            <label className="field full-field"><span>What did you notice?</span><textarea name="description" rows={5} required /></label>
            <label className="field full-field file-picker"><span>Photos or documents <em>Optional</em></span><input name="attachments" type="file" accept="image/jpeg,image/png,image/webp,image/heic,image/heif,application/pdf" multiple /><small>Up to five JPEG, PNG, WebP, HEIC, or PDF files, 10 MB each. Location data is removed from photos. PDFs and HEIC files are shared only after you award the job.</small></label>
            <div className="form-row two-columns">
              <label className="field"><span>Urgency</span><select name="urgency" defaultValue="medium" required><option value="low">Low</option><option value="medium">Medium</option><option value="high">High</option><option value="urgent">Urgent</option></select></label>
              <label className="field"><span>Preferred timing <em>Optional</em></span><input name="preferred_timing" /></label>
            </div>
            {openRequestsAvailable ? <label className="field full-field"><span>Who can discover this request?</span><select name="visibility" defaultValue="private"><option value="private">Keep private</option><option value="qualified_marketplace">Contractor accounts on this installation</option></select><small>Contractors see the task and approximate location only. MyCasaPro has not checked their credentials.</small></label> : null}
            <div className="modal-actions">
              <button
                className="text-button"
                type="button"
                onClick={() => {
                  setRequestOpen(false);
                  setPendingInvitePro(null);
                  setError(null);
                }}
              >
                Cancel
              </button>
              <button className="primary-button" type="submit" disabled={savingRequest}>
                {savingRequest ? "Submitting..." : "Submit repair request"}
              </button>
            </div>
          </form>
        </Dialog>
      ) : null}

      {sharingRequest ? (
        <Dialog kicker="Private invitation" title={`Share “${sharingRequest.title}”`} className="share-sheet" error={error} onClose={() => { setSharingRequest(null); setError(null); }}>
          <div className="share-modal-body">
            <div className="share-scope-note">
              <strong>The contractor does not need a MyCasaPro account.</strong>
              <p>They will see the issue, room, timing, photos, and approximate location. Your address, home name, account details, and any PDF or HEIC files stay private until you award the job. The link expires after seven days.</p>
            </div>

            {activePassport && activePassport.team_members.length > 0 ? (
              <div>
                <span className="kicker">Choose from Home Team</span>
                <div className="room-suggestions">
                  {activePassport.team_members.map((member) => (
                    <button
                      key={member.id}
                      className="room-suggestion-chip"
                      type="button"
                      onClick={() => applyHomeTeamRecipient(member)}
                    >
                      {member.display_name}
                    </button>
                  ))}
                </div>
              </div>
            ) : null}

            {shareResult ? (
              <div className="share-link-panel">
                <label className="field full-field"><span>{shareResult.invite.recipient_email ? `${deliveryLabel(shareResult.invite.delivery_status)}, ${shareResult.invite.recipient_email}` : "New private estimate link"}</span><input value={shareResult.share_url} readOnly onFocus={(event) => event.currentTarget.select()} /></label>
                <div className="share-link-actions">
                  <button className="primary-button" type="button" onClick={() => void copyShareLink()}>{copiedInvite ? "Copied" : "Copy link"}</button>
                  <a className="secondary-button" href={shareViaTextURL(shareResult.share_url, textRecipientPhone)}>Text link</a>
                  <a className="secondary-button" href={shareViaEmailURL(shareResult.share_url)}>Email link</a>
                  <a className="secondary-button" href={shareResult.share_url} target="_blank" rel="noreferrer">Preview</a>
                </div>
              </div>
            ) : null}
            <form className="invite-delivery-form" onSubmit={(event) => void sendInviteText(event)}>
              <div className="invite-delivery-heading"><h3>Text the contractor</h3><p>Create a private link and open your Messages app with the job invitation ready to send.</p></div>
              <div className="form-row two-columns">
                <label className="field">
                  <span>Contractor name <em>Optional</em></span>
                  <input
                    name="recipient_name"
                    autoComplete="name"
                    maxLength={120}
                    value={inviteRecipientName}
                    onChange={(event) => setInviteRecipientName(event.target.value)}
                  />
                </label>
                <label className="field">
                  <span>Mobile number</span>
                  <input
                    name="recipient_phone"
                    type="tel"
                    autoComplete="tel"
                    inputMode="tel"
                    maxLength={30}
                    placeholder="(555) 555-0123"
                    value={inviteRecipientPhone}
                    onChange={(event) => setInviteRecipientPhone(event.target.value)}
                    required
                  />
                </label>
              </div>
              <button className="primary-button" type="submit" disabled={creatingInvite}>{creatingInvite ? "Preparing text..." : "Open text invitation"}</button>
              <p className="muted-copy">MyCasaPro does not send the message in the background. You review it and tap Send in your messaging app.</p>
            </form>
            {emailDeliveryAvailable ? (
              <form className="invite-delivery-form" onSubmit={(event) => void sendInviteEmail(event)}>
                <div className="invite-delivery-heading"><h3>Email the contractor</h3><p>We will send the private link and record its delivery status.</p></div>
                <div className="form-row two-columns">
                  <label className="field">
                    <span>Contractor name <em>Optional</em></span>
                    <input
                      name="recipient_name"
                      autoComplete="name"
                      maxLength={120}
                      value={inviteRecipientName}
                      onChange={(event) => setInviteRecipientName(event.target.value)}
                    />
                  </label>
                  <label className="field">
                    <span>Email</span>
                    <input
                      name="recipient_email"
                      type="email"
                      autoComplete="email"
                      value={inviteRecipientEmail}
                      onChange={(event) => setInviteRecipientEmail(event.target.value)}
                      required
                    />
                  </label>
                </div>
                <button className="primary-button" type="submit" disabled={creatingInvite}>{creatingInvite ? "Preparing invitation..." : "Send private invitation"}</button>
              </form>
            ) : (
              <div className="invite-delivery-unavailable"><strong>Email delivery is not configured here.</strong><p>Create a private link and send it through your usual email or messaging app.</p></div>
            )}
            <div className="share-link-only">
              <span>Or share it yourself</span>
              <button
                className="secondary-button"
                type="button"
                disabled={creatingInvite}
                onClick={() => void createInvite(inviteRecipientName || inviteRecipientEmail ? { name: inviteRecipientName, email: "" } : undefined)}
              >
                {creatingInvite ? "Creating..." : "Create private link"}
              </button>
            </div>
            <section className="invite-register" aria-labelledby="invite-register-title">
              <div className="invite-register-heading"><h3 id="invite-register-title">Invitation history</h3><span>{invites.length}</span></div>
              {loadingInvites ? <p className="muted-copy">Loading invitation history...</p> : null}
              {!loadingInvites && invites.length === 0 ? <p className="muted-copy">No links have been issued for this repair.</p> : null}
              {invites.map((invite) => {
                const inactive = Boolean(invite.revoked_at) || new Date(invite.expires_at).getTime() <= Date.now();
                return (
                  <div className="invite-register-row" key={invite.id}>
                    <div><strong>{invite.recipient_name || invite.recipient_email || (inactive ? (invite.revoked_at ? "Revoked link" : "Expired link") : "Private link")}</strong><small>{invite.recipient_email ? `${deliveryLabel(invite.delivery_status)}, ` : ""}Created {formatShortDate(invite.created_at)}, expires {formatDateTime(invite.expires_at)}</small></div>
                    {!inactive ? <button className="text-button danger-text" type="button" onClick={() => void revokeInvite(invite.id)}>Revoke</button> : null}
                  </div>
                );
              })}
            </section>
          </div>
        </Dialog>
      ) : null}

      {estimateRequest ? (
        <Dialog kicker="Contractor responses" title={`Estimates for “${estimateRequest.title}”`} className="estimate-review-sheet" error={error} onClose={() => { setEstimateRequest(null); setError(null); }}>
          <div className="estimate-review-body">
            {loadingEstimates ? <p className="muted-copy">Loading estimates...</p> : null}
            {!loadingEstimates && guestEstimates.length === 0 ? <CompactEmpty title="No estimates received" body="Share a private link with a contractor and their response will appear here." /> : null}
            {guestEstimates.map((estimate) => (
              <article className="guest-estimate-record" key={estimate.id}>
                <header><div><p className="kicker">Received {formatDateTime(estimate.created_at)}</p><h3>{estimate.business_name || estimate.contractor_name}</h3><p>{estimate.business_name ? `${estimate.contractor_name}, ` : ""}<a href={`mailto:${estimate.email}`}>{estimate.email}</a></p></div><div className="guest-estimate-price"><strong>{formatMoney(estimate.total_amount_cents)}</strong><StatusBadge status={estimate.status} /></div></header>
                <p className="estimate-summary">{estimate.summary}</p>
                <dl className="estimate-lines">{estimate.line_items.map((item) => <div key={item.id}><dt>{item.label}</dt><dd>{formatMoney(item.amount_cents)}</dd></div>)}</dl>
                {estimate.available_timing ? <p className="estimate-detail"><strong>Availability</strong>{estimate.available_timing}</p> : null}
                {estimate.notes ? <p className="estimate-detail"><strong>Notes</strong>{estimate.notes}</p> : null}
                {estimate.status === "submitted" ? <div className="guest-estimate-actions"><button className="primary-button" type="button" disabled={decidingGuestEstimateID === estimate.id} onClick={() => void decideGuestEstimate(estimate, "approve")}>{decidingGuestEstimateID === estimate.id ? "Saving..." : "Approve and create project"}</button><button className="secondary-button" type="button" disabled={decidingGuestEstimateID === estimate.id} onClick={() => void decideGuestEstimate(estimate, "reject")}>Decline</button></div> : null}
                {estimate.awarded_project_id ? <Link className="text-button" href={`/homeowner/projects/${estimate.awarded_project_id}`}>Open project workspace</Link> : null}
              </article>
            ))}
          </div>
        </Dialog>
      ) : null}

      {interestRequest ? (
        <Dialog kicker="Contractor interest" title={`Choose who can work on “${interestRequest.title}”`} className="estimate-review-sheet" error={error} onClose={() => { setInterestRequest(null); setError(null); }}>
          <div className="estimate-review-body">
            <div className="share-scope-note"><strong>Awarding creates the shared project.</strong><p>Only the selected company receives the exact address, homeowner files, and project workspace. Other interested companies lose access to the opportunity.</p></div>
            {loadingInterests ? <p className="muted-copy">Loading contractor interest...</p> : null}
            {!loadingInterests && opportunityInterests.length === 0 ? <CompactEmpty title="No responses yet" body="Contractors can express interest while this request is published." /> : null}
            {opportunityInterests.map((interest) => (
              <article className="opportunity-interest-card" key={interest.id}>
                <div><p className="kicker">Received {formatDateTime(interest.created_at)}</p><h3>{interest.organization_name}</h3>{interest.message ? <p>{interest.message}</p> : null}</div>
                {interest.status === "interested" ? <button className="primary-button" type="button" onClick={() => void awardOpportunity(interest)} disabled={awardingInterestID === interest.id}>{awardingInterestID === interest.id ? "Creating project..." : "Award job"}</button> : <StatusBadge status={interest.status} />}
              </article>
            ))}
          </div>
        </Dialog>
      ) : null}
    </SiteShell>
  );
}

function matchingCategory(trade?: string): string {
  const normalized = (trade || "").toLowerCase().trim();
  if (["plumbing", "electrical", "heating-cooling", "appliance", "roof-exterior", "general"].includes(normalized)) {
    return normalized;
  }
  return "";
}

function PropertyFields() {
  return (
    <>
      <label className="field full-field"><span>Property name</span><input name="label" required /><small>Use a name you will recognize, such as Home or Rental.</small></label>
      <label className="field full-field"><span>Street address</span><input name="address_line_1" autoComplete="address-line1" required /></label>
      <label className="field full-field"><span>Apartment, suite, or unit <em>Optional</em></span><input name="address_line_2" autoComplete="address-line2" /></label>
      <div className="form-row three-columns">
        <label className="field"><span>City</span><input name="city" autoComplete="address-level2" required /></label>
        <label className="field"><span>State or region</span><input name="region" autoComplete="address-level1" required /></label>
        <label className="field"><span>Postal code</span><input name="postal_code" autoComplete="postal-code" required /></label>
      </div>
      <label className="field full-field"><span>Country</span><select name="country_code" defaultValue="US"><option value="US">United States</option><option value="CA">Canada</option><option value="GB">United Kingdom</option><option value="NG">Nigeria</option><option value="GH">Ghana</option><option value="KE">Kenya</option><option value="ZA">South Africa</option><option value="OTHER">Other</option></select></label>
    </>
  );
}

function PropertyForm({ onSubmit, saving, error }: { onSubmit: (event: FormEvent<HTMLFormElement>) => void; saving: boolean; error: string | null }) {
  return (
    <form className="form-card" onSubmit={onSubmit}>
      <div className="form-heading">
        <p className="kicker">Property details</p>
        <h3>Where do you need work managed?</h3>
      </div>
      {error ? <div className="form-error" role="alert">{error}</div> : null}
      <PropertyFields />
      <button className="primary-button" type="submit" disabled={saving}>{saving ? "Saving your home..." : "Save and continue"}</button>
    </form>
  );
}

function DashboardSkeleton() {
  return <div className="dashboard-layout"><div className="dashboard-primary"><div className="section-card skeleton-card"><div className="skeleton skeleton-line short" /><div className="skeleton skeleton-title" /><div className="skeleton skeleton-block" /></div><div className="section-card skeleton-card"><div className="skeleton skeleton-title" /><div className="skeleton skeleton-block tall" /></div></div><div className="dashboard-secondary"><div className="section-card skeleton-card"><div className="skeleton skeleton-line" /><div className="skeleton skeleton-block" /></div></div></div>;
}

function ActionRow({ tone, title, detail, href, onClick }: { tone: string; title: string; detail: string; href?: string; onClick?: () => void }) {
  const inner = (
    <>
      <span className="action-dot" data-tone={tone} />
      <div><strong>{title}</strong><p>{detail}</p></div>
      <span className="row-arrow" aria-hidden="true">→</span>
    </>
  );
  if (href) {
    return <Link className="action-row" href={href}>{inner}</Link>;
  }
  if (onClick) {
    return <button className="action-row text-button" type="button" onClick={onClick}>{inner}</button>;
  }
  return <div className="action-row">{inner}</div>;
}

function RepairRequestRow({ request, homeownerID, onShare, onViewEstimates, onPublish, onViewInterests, publishing }: { request: WorkRequest; property?: Property; homeownerID: string; onShare: () => void; onViewEstimates: () => void; onPublish?: () => void; onViewInterests: () => void; publishing: boolean }) {
  return <article className="repair-row repair-request-row"><span className="repair-copy"><strong>{request.title}</strong><small>{request.area}, {formatShortDate(request.created_at)}</small><span className="request-sharing-state">{onPublish && request.visibility === "qualified_marketplace" ? "Open request, address protected" : request.visibility === "invite_only" ? "Private links issued" : "Private"}</span>{request.attachments?.length ? <span className="attachment-links">{request.attachments.slice(0, 3).map((attachment) => <a key={attachment.id} href={`${appURL}/api/v1/homeowners/${homeownerID}/work-requests/${request.id}/attachments/${attachment.id}`} target="_blank" rel="noreferrer">{attachment.content_type.startsWith("image/") ? "Photo" : "PDF"}: {attachment.file_name}</a>)}{request.attachments.length > 3 ? <em>+{request.attachments.length - 3} more</em> : null}</span> : null}</span><StatusBadge status={request.status} /><span className="repair-row-actions">{onPublish && request.visibility !== "qualified_marketplace" ? <button type="button" onClick={onPublish} disabled={publishing}>{publishing ? "Publishing..." : "Find contractors"}</button> : null}{request.interest_count > 0 ? <button type="button" onClick={onViewInterests}>Review {request.interest_count} interested</button> : null}<button type="button" onClick={onShare}>Private invite</button>{request.guest_estimate_count > 0 ? <button type="button" onClick={onViewEstimates}>Review {request.guest_estimate_count} estimate{request.guest_estimate_count === 1 ? "" : "s"}</button> : null}</span></article>;
}

class AttachmentUploadError extends Error {}

function isAllowedAttachment(file: File) {
  const extension = file.name.split(".").pop()?.toLowerCase() || "";
  return allowedAttachmentTypes.has(file.type.toLowerCase()) || allowedAttachmentExtensions.has(extension);
}

function StatusBadge({ status }: { status: string }) {
  return <span className={`status-badge status-${status}`}>{status.replaceAll("_", " ")}</span>;
}

function deliveryLabel(status: WorkRequestInvite["delivery_status"]) {
  switch (status) {
    case "queued": return "Email queued";
    case "processing": return "Sending email";
    case "sent": return "Email sent";
    case "failed": return "Email delivery failed";
    case "canceled": return "Email canceled";
    default: return "Private link";
  }
}

function CompactEmpty({ title, body, action }: { title: string; body: string; action?: ReactNode }) {
  return <div className="compact-empty"><strong>{title}</strong><p>{body}</p>{action}</div>;
}

function firstName(displayName: string) {
  return displayName.trim().split(/\s+/)[0] || "there";
}

function formatAddress(property: Property) {
  return `${property.address_line_1}, ${property.city}, ${property.region} ${property.postal_code}`;
}

function formatShortDate(value: string) {
  return new Intl.DateTimeFormat(undefined, { month: "short", day: "numeric" }).format(new Date(value));
}

function formatTimeOnly(value: string) {
  return new Intl.DateTimeFormat(undefined, { hour: "numeric", minute: "2-digit" }).format(new Date(value));
}

function formatDateTime(value: string) {
  return new Intl.DateTimeFormat(undefined, { month: "short", day: "numeric", year: "numeric", hour: "numeric", minute: "2-digit" }).format(new Date(value));
}

function formatMoney(value: number) {
  return new Intl.NumberFormat(undefined, { style: "currency", currency: "USD" }).format(value / 100);
}

function shareViaEmailURL(shareURL: string) {
  const subject = encodeURIComponent("Repair request for estimate");
  const body = encodeURIComponent(`I would like you to review this repair request and provide an estimate. The private link expires in seven days.\n\n${shareURL}`);
  return `mailto:?subject=${subject}&body=${body}`;
}

function shareViaTextURL(shareURL: string, phone = "", name = "") {
  const recipient = phone.replace(/[^\d+]/g, "");
  const greeting = name ? `Hi ${name}, ` : "";
  const body = encodeURIComponent(`${greeting}I would like you to review this repair request and provide an estimate. This private link expires in seven days: ${shareURL}`);
  return `sms:${recipient}?body=${body}`;
}
