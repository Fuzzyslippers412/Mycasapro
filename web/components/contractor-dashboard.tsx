"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { FormEvent, useCallback, useEffect, useRef, useState } from "react";
import { useAuth } from "@/components/auth-context";
import { SiteShell } from "@/components/site-shell";
import { apiError, apiFetch } from "@/lib/api";
import type { ContractorDashboard } from "@/lib/types";

function emptyDashboard(contractorID: string): ContractorDashboard {
  return {
    contractor_user_id: contractorID,
    summary: { organization_count: 0, available_request_count: 0, active_project_count: 0, completed_project_count: 0, pending_quote_count: 0 },
    organizations: [],
    available_requests: [],
    active_projects: [],
    project_history: [],
  };
}

export function ContractorDashboardView() {
  const { user } = useAuth();
  const searchParams = useSearchParams();
  const [dashboard, setDashboard] = useState<ContractorDashboard>(() => emptyDashboard(user.id));
  const [loading, setLoading] = useState(true);
  const [savingOrg, setSavingOrg] = useState(false);
  const [startingPayments, setStartingPayments] = useState(false);
  const [providerPaymentsEnabled, setProviderPaymentsEnabled] = useState(false);
  const [openRequestsAvailable, setOpenRequestsAvailable] = useState(false);
  const [emailDeliveryAvailable, setEmailDeliveryAvailable] = useState(false);
  const [expressingRequestID, setExpressingRequestID] = useState<string | null>(null);
  const [activeOrganizationID, setActiveOrganizationID] = useState<string>("");
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const handledPaymentReturn = useRef(false);

  const loadDashboard = useCallback(async (background = false) => {
    if (!background) {
      setLoading(true);
      setError(null);
    }
    try {
      const response = await apiFetch(`/api/v1/contractors/${user.id}/dashboard`);
      if (!response.ok) throw new Error(await apiError(response, "Unable to load the contractor workspace"));
      const nextDashboard = (await response.json()) as ContractorDashboard;
      setDashboard(nextDashboard);
      setActiveOrganizationID((current) => current || nextDashboard.organizations[0]?.id || "");
    } catch (err) {
      if (!background) setError(err instanceof Error ? err.message : "Unable to load the contractor workspace");
    } finally {
      if (!background) setLoading(false);
    }
  }, [user.id]);

  useEffect(() => {
    void loadDashboard();
  }, [loadDashboard]);

  useEffect(() => {
    void apiFetch("/api/v1/meta")
      .then(async (response) => response.ok ? response.json() as Promise<{ provider_payments?: boolean; open_requests?: boolean; email_delivery?: boolean }> : null)
      .then((meta) => {
        setProviderPaymentsEnabled(Boolean(meta?.provider_payments));
        setOpenRequestsAvailable(Boolean(meta?.open_requests));
        setEmailDeliveryAvailable(Boolean(meta?.email_delivery));
      })
      .catch(() => setProviderPaymentsEnabled(false));
  }, []);

  useEffect(() => {
    const paymentSetup = searchParams.get("payment_setup");
    const organizationID = searchParams.get("organization_id");
    if (!paymentSetup || !organizationID || handledPaymentReturn.current) return;
    handledPaymentReturn.current = true;
    void (async () => {
      try {
        const response = await apiFetch(`/api/v1/contractors/${user.id}/organizations/${encodeURIComponent(organizationID)}/payment-account`);
        if (!response.ok) throw new Error(await apiError(response, "Unable to confirm payment setup"));
        const updated = (await response.json()) as ContractorDashboard["organizations"][number];
        setNotice(updated.payment_ready ? "Online payments are ready." : "Payment setup is saved. Complete any remaining Stripe requirements to accept payments.");
        await loadDashboard(true);
      } catch (err) {
        setError(err instanceof Error ? err.message : "Unable to confirm payment setup");
      } finally {
        window.history.replaceState(null, "", "/contractor");
      }
    })();
  }, [loadDashboard, searchParams, user.id]);

  useEffect(() => {
    const refresh = () => {
      if (document.visibilityState === "visible") void loadDashboard(true);
    };
    const interval = window.setInterval(refresh, 15_000);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      window.clearInterval(interval);
      document.removeEventListener("visibilitychange", refresh);
    };
  }, [loadDashboard]);

  async function handleCreateOrganization(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const formData = new FormData(form);
    setSavingOrg(true);
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/contractors/${user.id}/organizations`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name: formData.get("name") }),
      });
      if (!response.ok) throw new Error(await apiError(response, "Unable to create this company"));
      form.reset();
      await loadDashboard(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to create this company");
    } finally {
      setSavingOrg(false);
    }
  }

  async function expressInterest(workRequestID: string) {
    const organization = dashboard.organizations.find((item) => item.id === activeOrganizationID) || dashboard.organizations[0];
    if (!organization) return;
    setExpressingRequestID(workRequestID);
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/contractors/${user.id}/organizations/${organization.id}/opportunities/${workRequestID}/interest`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ message: "Available to review the scope and provide an estimate." }),
      });
      if (!response.ok) throw new Error(await apiError(response, "Unable to send your interest"));
      await loadDashboard(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to send your interest");
    } finally {
      setExpressingRequestID(null);
    }
  }

  async function startPaymentSetup(organizationID: string) {
    setStartingPayments(true);
    setError(null);
    try {
      const response = await apiFetch(`/api/v1/contractors/${user.id}/organizations/${encodeURIComponent(organizationID)}/payment-account/onboarding`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ country: "US" }),
      });
      if (!response.ok) throw new Error(await apiError(response, "Unable to start payment setup"));
      const result = (await response.json()) as { onboarding_url: string };
      window.location.assign(result.onboarding_url);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to start payment setup");
      setStartingPayments(false);
    }
  }

  const hasOrganizations = dashboard.organizations.length > 0;
  useEffect(() => {
    if (loading || !hasOrganizations) return;
    const scrollToHash = () => {
      const targetID = window.location.hash.replace(/^#/, "");
      if (!targetID) return;
      if (targetID === "today") {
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
  }, [hasOrganizations, loading]);

  if (loading) {
    return <SiteShell role="contractor" title={`Welcome, ${firstName(user.display_name)}`} description="Loading your work queue..."><div className="section-card skeleton-card"><div className="skeleton skeleton-title" /><div className="skeleton skeleton-block tall" /></div></SiteShell>;
  }

  if (dashboard.organizations.length === 0) {
    return (
      <SiteShell role="contractor" onboarding title={`Welcome, ${firstName(user.display_name)}`} description="Set up the company that will own estimates, jobs, and invoices.">
        {notice ? <div className="page-notice">{notice}</div> : null}
        <section className="onboarding-layout">
          <div className="onboarding-intro">
            <p className="kicker">Professional setup</p>
            <h2>Set up your work desk</h2>
            <p>Use the real business or working name your clients know. Your jobs, documents, and payment records will live here.</p>
            <ul className="plain-check-list"><li>Job records stay attached to the company.</li><li>Private field notes stay separate from homeowner updates.</li><li>You can invite team members later.</li></ul>
          </div>
          <form className="form-card compact-form-card" onSubmit={handleCreateOrganization}>
            <div className="form-heading"><p className="kicker">Company details</p><h3>What name should clients see?</h3></div>
            {error ? <div className="form-error" role="alert">{error}</div> : null}
            <label className="field full-field"><span>Business or team name</span><input name="name" required /></label>
            <button className="primary-button" type="submit" disabled={savingOrg}>{savingOrg ? "Creating workspace..." : "Create contractor workspace"}</button>
          </form>
        </section>
      </SiteShell>
    );
  }

  const organization = dashboard.organizations.find((item) => item.id === activeOrganizationID) || dashboard.organizations[0];
  return (
    <SiteShell role="contractor" title="Today’s work" description={organization.name}>
      {notice ? <div className="page-notice">{notice}</div> : null}
      {error ? <div className="form-error page-error" role="alert">{error}<button type="button" onClick={() => void loadDashboard()}>Try again</button></div> : null}
      <section className="operations-strip" id="today">
        {openRequestsAvailable ? <div><span>New requests</span><strong>{dashboard.summary.available_request_count}</strong></div> : null}
        <div><span>Active jobs</span><strong>{dashboard.summary.active_project_count}</strong></div>
        <div><span>Quotes due</span><strong>{dashboard.summary.pending_quote_count}</strong></div>
		<div><span>Completed</span><strong>{dashboard.summary.completed_project_count}</strong></div>
      </section>

      {openRequestsAvailable && dashboard.organizations.length > 1 ? (
        <label className="workspace-switcher"><span>Reviewing opportunities as</span><select value={organization.id} onChange={(event) => setActiveOrganizationID(event.target.value)}>{dashboard.organizations.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label>
      ) : null}

      <section className="section-card payment-readiness-card" id="payments" aria-labelledby="payment-readiness-title">
        <div className="section-heading-row">
          <div><p className="kicker">Payments</p><h2 id="payment-readiness-title">Online payments</h2></div>
          <span className={`status-badge ${providerPaymentsEnabled && organization.payment_ready ? "status-completed" : "status-draft"}`}>{!providerPaymentsEnabled ? "Off" : organization.payment_ready ? "Ready" : "Setup required"}</span>
        </div>
        {providerPaymentsEnabled && organization.payment_ready ? (
          <p>{organization.name} can receive provider-confirmed online payments. MyCasaPro will only mark an invoice paid after the payment provider confirms settlement.</p>
        ) : providerPaymentsEnabled ? (
          <div className="payment-readiness-actions">
            <p>Connect a Stripe payout account before homeowners can pay invoices online. Stripe collects bank and identity details on its secure onboarding page.</p>
            <button className="primary-button" type="button" disabled={startingPayments} onClick={() => void startPaymentSetup(organization.id)}>{startingPayments ? "Opening secure setup..." : organization.payment_provider ? "Continue payment setup" : "Set up online payments"}</button>
          </div>
        ) : (
          <p>Online payments are off. Homeowners can record payments they made to you outside MyCasaPro.</p>
        )}
      </section>

      <section className={openRequestsAvailable ? "contractor-grid contractor-grid--with-inbox" : "contractor-grid"}>
        {openRequestsAvailable ? <section className="section-card" id="requests">
          <div className="section-heading-row"><div><p className="kicker">Inbox</p><h2>Requests to review</h2></div><span className="section-count">{dashboard.available_requests.length}</span></div>
          {dashboard.available_requests.length === 0 ? (
            <CompactEmpty title="Inbox clear" body="New homeowner requests will appear here when they are available." />
          ) : (
            <div className="job-list">
              {dashboard.available_requests.map((item) => (
                <article className="job-card" key={item.work_request.id}>
                  <div className="job-card-head"><div><span className={`urgency-tag urgency-${item.work_request.urgency}`}>{item.work_request.urgency}</span><h3>{item.work_request.title}</h3></div><span className="job-location">{item.property.city}, {item.property.region}</span></div>
                  <p>{item.work_request.description}</p>
                  <div className="job-meta"><span>{item.work_request.area}</span><span>{item.work_request.category}</span></div>
                  <p className="opportunity-privacy-note">The exact address and homeowner files stay private until the homeowner awards the job.</p>
                  {item.interests.find((interest) => interest.contractor_org_id === organization.id) ? <div className="interest-confirmation"><strong>Interest sent</strong><span>The homeowner can now review {organization.name}.</span></div> : <button className="secondary-button" type="button" onClick={() => void expressInterest(item.work_request.id)} disabled={expressingRequestID === item.work_request.id}>{expressingRequestID === item.work_request.id ? "Sending interest..." : "Express interest"}</button>}
                </article>
              ))}
            </div>
          )}
        </section> : null}

        <section className="section-card" id="jobs">
          <div className="section-heading-row"><div><p className="kicker">Pipeline</p><h2>Active jobs</h2></div><span className="section-count">{dashboard.active_projects.length}</span></div>
          {dashboard.active_projects.length === 0 ? (
            <CompactEmpty
              title="No active jobs"
              body={
                emailDeliveryAvailable
                  ? "Homeowners invite you with a private link. After they approve your estimate, you can claim and manage the job here."
                  : "Homeowners invite you with a private estimate link, where you can price, schedule, and update work directly."
              }
            />
          ) : (
            <div className="repair-list">
              {dashboard.active_projects.map((item) => (
                <Link className="repair-row" href={`/contractor/projects/${item.project.id}`} key={item.project.id}>
                  <span className="repair-copy"><strong>{item.project.title}</strong><small>{item.property.label}, {item.property.city}</small></span><span className={`status-badge status-${item.project.status}`}>{item.project.status.replaceAll("_", " ")}</span><span className="row-arrow">→</span>
                </Link>
              ))}
            </div>
          )}
        </section>

        <section className="section-card" id="history">
          <div className="section-heading-row"><div><p className="kicker">History</p><h2>Completed jobs</h2></div><span className="section-count">{dashboard.summary.completed_project_count}</span></div>
          {dashboard.project_history.length === 0 ? (
            <CompactEmpty title="No completed jobs yet" body="Finished work and warranties remain documented here after homeowner acceptance." />
          ) : (
            <div className="repair-list">
              {dashboard.project_history.map((item) => (
                <Link className="repair-row" href={`/contractor/projects/${item.project.id}`} key={item.project.id}>
                  <span className="repair-copy"><strong>{item.project.title}</strong><small>{item.property.label}, {item.property.city}</small></span><span className={`status-badge status-${item.project.status}`}>{item.project.status.replaceAll("_", " ")}</span><span className="row-arrow">→</span>
                </Link>
              ))}
            </div>
          )}
        </section>
      </section>
    </SiteShell>
  );
}

function CompactEmpty({ title, body }: { title: string; body: string }) {
  return <div className="compact-empty"><strong>{title}</strong><p>{body}</p></div>;
}

function firstName(displayName: string) {
  return displayName.trim().split(/\s+/)[0] || "there";
}
