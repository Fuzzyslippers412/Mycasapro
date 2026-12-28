"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { useAuth } from "@/components/auth-context";
import { SiteShell } from "@/components/site-shell";
import { apiError, apiFetch } from "@/lib/api";

type ClaimStep =
  | { kind: "loading" | "missing" }
  | { kind: "request" | "confirm"; token: string }
  | { kind: "sent"; address: string }
  | { kind: "added"; title: string; projectID: string };

// The token stays after # so it is never sent to a server in a page address.
function readStep(): ClaimStep {
  const hash = window.location.hash.slice(1);
  if (hash.startsWith("request=")) return { kind: "request", token: hash.slice("request=".length) };
  return hash ? { kind: "confirm", token: hash } : { kind: "missing" };
}

export function ProjectClaimView() {
  const { user } = useAuth();
  const [step, setStep] = useState<ClaimStep>({ kind: "loading" });
  const [working, setWorking] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const read = () => { setError(null); setStep(readStep()); };
    read();
    window.addEventListener("hashchange", read);
    return () => window.removeEventListener("hashchange", read);
  }, []);

  async function submit() {
    if (step.kind !== "request" && step.kind !== "confirm") return;
    setWorking(true);
    setError(null);
    try {
      if (step.kind === "request") {
        const response = await apiFetch(`/api/v1/contractors/${user.id}/invites/${encodeURIComponent(step.token)}/claim`, { method: "POST" });
        if (!response.ok) throw new Error(await apiError(response, "Unable to send the confirmation email"));
        const result = (await response.json()) as { sent_to: string };
        setStep({ kind: "sent", address: result.sent_to });
      } else {
        const response = await apiFetch(`/api/v1/contractors/${user.id}/claims/confirm`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ token: step.token }),
        });
        if (!response.ok) throw new Error(await apiError(response, "Unable to add this project"));
        const result = (await response.json()) as { project: { id: string; title: string } };
        window.history.replaceState(null, "", "/contractor/claim");
        setStep({ kind: "added", title: result.project.title, projectID: result.project.id });
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to continue");
    } finally {
      setWorking(false);
    }
  }

  return (
    <SiteShell role="contractor" title="Add a project" description={`Signed in as ${user.email}`}>
      <section className="section-card claim-step">
        {error ? <div className="form-error" role="alert">{error}</div> : null}
        {step.kind === "missing" ? <><h2>Open your project link first</h2><p>Use the private link from the homeowner, then choose “Manage this project in MyCasaPro”.</p><Link className="secondary-button" href="/contractor">Go to your work desk</Link></> : null}
        {step.kind === "request" ? <><h2>Confirm it was your estimate</h2><p>We will email a confirmation link to the address on the approved estimate. Open it while signed in to this account.</p><button className="primary-button" type="button" disabled={working} onClick={() => void submit()}>{working ? "Sending..." : "Email the confirmation link"}</button></> : null}
        {step.kind === "sent" ? <><h2>Check your email</h2><p role="status">A confirmation link is on its way to {step.address}. It works for 24 hours. Your private project link keeps working until you confirm.</p></> : null}
        {step.kind === "confirm" ? <><h2>Add this project to your account</h2><p>After you confirm, the private project link stops working and you manage the job here.</p><button className="primary-button" type="button" disabled={working} onClick={() => void submit()}>{working ? "Adding project..." : "Confirm and add the project"}</button></> : null}
        {step.kind === "added" ? <><h2>{step.title} is in your account</h2><p role="status">The private link no longer works. Use your account from now on.</p><Link className="primary-button" href={`/contractor/projects/${step.projectID}`}>Open the project</Link></> : null}
      </section>
    </SiteShell>
  );
}
