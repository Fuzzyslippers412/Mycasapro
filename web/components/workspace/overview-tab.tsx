"use client";

import { FormEvent, ReactNode } from "react";
import { EmptyState } from "@/components/empty-state";
import { Panel } from "@/components/panel";
import { appURL } from "@/lib/api";
import type { Appointment, Estimate, ProjectDetail } from "@/lib/types";
import {
  approvedScopeValue,
  formatMoney,
  formatTimestamp,
  WorkspaceRole,
  WorkspaceTabID,
} from "./helpers";

type OverviewTabProps = {
  role: WorkspaceRole;
  userID: string;
  project: ProjectDetail;
  pendingEstimate: Estimate | null;
  upcomingAppointment: Appointment | null;
  outstandingBalance: number;
  paidToDate: number;
  canStartWork: boolean;
  canSubmitCompletion: boolean;
  savingCompletionClaim: boolean;
  uploadingCompletionClaimID: string | null;
  decisioningCompletionClaimID: string | null;
  completionDecisionNotes: Record<string, string>;
  onCompletionNoteChange: (claimID: string, value: string) => void;
  onCreateCompletionClaim: (event: FormEvent<HTMLFormElement>) => void;
  onUploadCompletionEvidence: (event: FormEvent<HTMLFormElement>, claimID: string) => void;
  onCompletionClaimDecision: (claimID: string, decision: "accept" | "reject") => void;
  savingWarranty: boolean;
  onCreateWarranty: (event: FormEvent<HTMLFormElement>) => void;
  onSelectTab: (tab: WorkspaceTabID) => void;
  homeTeamAction?: ReactNode;
};

export function OverviewTab({
  role,
  userID,
  project,
  pendingEstimate,
  upcomingAppointment,
  outstandingBalance,
  paidToDate,
  canStartWork,
  canSubmitCompletion,
  savingCompletionClaim,
  uploadingCompletionClaimID,
  decisioningCompletionClaimID,
  completionDecisionNotes,
  onCompletionNoteChange,
  onCreateCompletionClaim,
  onUploadCompletionEvidence,
  onCompletionClaimDecision,
  savingWarranty,
  onCreateWarranty,
  onSelectTab,
  homeTeamAction,
}: OverviewTabProps) {
  const completionClaims = project.completion_claims || [];
  const workUpdates = project.work_updates || [];
  const changeOrders = project.change_orders || [];
  const warranties = project.warranties || [];
  const pendingChangeOrder = changeOrders.find((item) => item.status === "proposed") || null;
  const pendingCompletionClaim = completionClaims.find((claim) => claim.status === "submitted") || null;
  const proposedVisit = project.appointments.find((item) => item.status === "proposed") || null;

  return (
    <div className="workspace-tabpanel">
      <section className="stats-grid project-stats-grid">
        <Panel title="Approved scope" description="The approved estimate plus every approved change order.">
          <p className="metric-value">
            {project.estimates.some((estimate) => estimate.status === "approved") ? formatMoney(approvedScopeValue(project)) : "Pending"}
          </p>
          <p className="metric-caption">
            {changeOrders.filter((changeOrder) => changeOrder.status === "approved").length
              ? `${changeOrders.filter((changeOrder) => changeOrder.status === "approved").length} approved scope change(s)`
              : "No approved scope changes."}
          </p>
        </Panel>

        <Panel title="Next visit" description="The next homeowner-confirmed time someone is expected on site.">
          <p className="metric-value">{upcomingAppointment ? formatTimestamp(upcomingAppointment.starts_at) : "None"}</p>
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

        <Panel title="Paid to date" description="Payments recorded by the homeowner or confirmed online.">
          <p className="metric-value">{formatMoney(paidToDate)}</p>
          <p className="metric-caption">
            {project.invoices.length > 0 ? `${project.invoices.length} invoice(s) issued so far` : "No billing activity yet."}
          </p>
        </Panel>
      </section>

      {role === "homeowner" && (pendingEstimate || pendingChangeOrder || proposedVisit || outstandingBalance > 0) ? (
        <Panel title="Decisions waiting" description="Jump straight to the tab that needs your review.">
          <div className="inline-actions">
            {pendingEstimate ? (
              <button className="button button-secondary" type="button" onClick={() => onSelectTab("scope")}>
                Review estimate ({formatMoney(pendingEstimate.total_amount_cents)})
              </button>
            ) : null}
            {pendingChangeOrder ? (
              <button className="button button-secondary" type="button" onClick={() => onSelectTab("scope")}>
                Review change order ({formatMoney(pendingChangeOrder.total_delta_cents)})
              </button>
            ) : null}
            {proposedVisit ? (
              <button className="button button-secondary" type="button" onClick={() => onSelectTab("schedule")}>
                Confirm proposed visit
              </button>
            ) : null}
            {outstandingBalance > 0 ? (
              <button className="button button-secondary" type="button" onClick={() => onSelectTab("payments")}>
                Review open balance ({formatMoney(outstandingBalance)})
              </button>
            ) : null}
          </div>
        </Panel>
      ) : null}

      <section className="feature-grid two-up">
        <Panel title="Work status" description="Contractor progress and blockers stay visible to everyone on the job.">
          {project.item.project.status === "blocked" ? (
            <div className="card-list">
              <article className="mini-card">
                <div className="mini-card-topline">
                  <h3>Work is blocked</h3>
                  <span className="status-pill status-blocked">Attention needed</span>
                </div>
                <p>{workUpdates.find((update) => update.kind === "blocked")?.summary || "The contractor reported a blocker."}</p>
              </article>
            </div>
          ) : project.item.project.status === "in_progress" ? (
            <div className="card-list">
              <article className="mini-card">
                <h3>Work is in progress</h3>
                <p>{project.item.project.started_at ? `Started ${formatTimestamp(project.item.project.started_at)}.` : "The contractor has started the approved scope."}</p>
              </article>
            </div>
          ) : project.item.project.status === "completed" ? (
            <div className="card-list">
              <article className="mini-card">
                <h3>Project completed</h3>
                <p>The completed work has been accepted and preserved in the home record.</p>
                {homeTeamAction}
              </article>
            </div>
          ) : (
            <EmptyState title="No active work yet" body="Progress updates become available after the contractor starts the approved work." />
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
              {project.item.contractor_name ? (
                <p className="metric-caption">Assigned professional: {project.item.contractor_name}</p>
              ) : null}
            </article>
          </div>
        </Panel>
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
                            href={`${appURL}/api/v1/${role === "homeowner" ? "homeowners" : "contractors"}/${userID}/projects/${project.item.project.id}/completion-claims/${claim.id}/attachments/${attachment.id}`}
                            target="_blank"
                            rel="noreferrer"
                          >
                            {attachment.content_type.startsWith("image/") ? "Photo" : "PDF"}: {attachment.file_name}
                          </a>
                        ))}
                      </div>
                    </div>
                  ) : (
                    <p className="metric-caption">No photo or document evidence attached.</p>
                  )}
                  {claim.decision_note ? <p>Homeowner note: {claim.decision_note}</p> : null}
                  {role === "contractor" && claim.status === "submitted" && (claim.attachments?.length || 0) < 5 ? (
                    <form className="stack-form compact-form" onSubmit={(event) => onUploadCompletionEvidence(event, claim.id)}>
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
                      <label className="field">
                        <span>Review note</span>
                        <input
                          value={completionDecisionNotes[claim.id] || ""}
                          onChange={(event) => onCompletionNoteChange(claim.id, event.target.value)}
                          placeholder="Optional when accepting; required when requesting follow-up"
                        />
                      </label>
                      <div className="inline-actions">
                        <button className="button button-primary" type="button" disabled={decisioningCompletionClaimID === claim.id} onClick={() => onCompletionClaimDecision(claim.id, "accept")}>
                          {decisioningCompletionClaimID === claim.id ? "Saving..." : "Accept completed work"}
                        </button>
                        <button className="button button-secondary" type="button" disabled={decisioningCompletionClaimID === claim.id} onClick={() => onCompletionClaimDecision(claim.id, "reject")}>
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
              <form className="stack-form" onSubmit={onCreateCompletionClaim}>
                <label>
                  Completed work summary
                  <textarea name="summary" rows={6} placeholder="Describe completed work, tests performed, cleanup, and any warranty or follow-up details" required />
                </label>
                <label>
                  Photos or documents <span className="metric-caption">Optional, up to five files</span>
                  <input name="evidence" type="file" accept="image/jpeg,image/png,image/webp,image/heic,image/heif,application/pdf" multiple />
                </label>
                <button className="button button-primary" type="submit" disabled={savingCompletionClaim}>
                  {savingCompletionClaim ? "Submitting..." : "Submit work for review"}
                </button>
              </form>
            ) : (
              <EmptyState
                title="Completion handoff unavailable"
                body={
                  pendingChangeOrder
                    ? "Resolve the pending change order before submitting finished work."
                    : canStartWork
                      ? "Mark the project as started before submitting finished work."
                      : "Approve the scope or resolve the current review before submitting another completion handoff."
                }
              />
            )}
          </Panel>
        ) : (
          <Panel title="Final sign-off" description="Only you can close the work. A rejection returns the project to active follow-up without erasing history.">
            {pendingCompletionClaim ? (
              <div className="card-list">
                <article className="mini-card">
                  <h3>Your review is needed</h3>
                  <p>Compare the handoff with the agreed scope, then accept it or leave a specific follow-up note.</p>
                </article>
              </div>
            ) : project.item.project.status === "completed" ? (
              <div className="card-list">
                <article className="mini-card">
                  <h3>Project completed</h3>
                  <p>The final handoff is accepted and preserved in the project timeline.</p>
                </article>
              </div>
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
                  <div className="mini-card-topline">
                    <h3>{warranty.title}</h3>
                    <span className="status-pill status-approved">Recorded</span>
                  </div>
                  <p>{warranty.terms}</p>
                  <p className="metric-caption">
                    Coverage starts {formatTimestamp(warranty.starts_at)}
                    {warranty.expires_at ? `, ends ${formatTimestamp(warranty.expires_at)}` : ", no stated expiration"}
                  </p>
                </article>
              ))}
            </div>
          ) : (
            <EmptyState title="No warranty recorded" body="After the homeowner accepts the work, the contractor can record labor, material, or manufacturer coverage here." />
          )}
        </Panel>

        {role === "contractor" ? (
          <Panel title="Issue warranty" description="Record clear coverage terms while the finished work and evidence are still fresh.">
            {project.item.project.status === "completed" ? (
              <form className="stack-form" onSubmit={onCreateWarranty}>
                <label>
                  Warranty title
                  <input name="warranty_title" placeholder="Warranty title" maxLength={300} required />
                </label>
                <label>
                  Coverage terms
                  <textarea name="warranty_terms" rows={5} maxLength={5000} placeholder="What is covered, exclusions, and how the homeowner requests service" required />
                </label>
                <div className="compact-grid">
                  <label>
                    Coverage starts
                    <input name="warranty_starts_at" type="datetime-local" required />
                  </label>
                  <label>
                    Coverage ends <span className="metric-caption">Optional</span>
                    <input name="warranty_expires_at" type="datetime-local" />
                  </label>
                </div>
                <button className="button button-primary" type="submit" disabled={savingWarranty}>
                  {savingWarranty ? "Recording warranty..." : "Record warranty"}
                </button>
              </form>
            ) : (
              <EmptyState title="Completion required" body="The homeowner must accept the completed work before warranty coverage can be issued." />
            )}
          </Panel>
        ) : (
          <Panel title="Coverage clarity" description="The contractor's stated coverage remains visible with the completed project.">
            {warranties.length ? (
              <div className="card-list">
                <article className="mini-card">
                  <h3>
                    {warranties.length} coverage record{warranties.length === 1 ? "" : "s"}
                  </h3>
                  <p>Use these terms when requesting service related to this completed work.</p>
                </article>
              </div>
            ) : (
              <EmptyState title="Waiting on coverage details" body="Ask the contractor to record any promised labor or material warranty after acceptance." />
            )}
          </Panel>
        )}
      </section>

      <Panel title="Shared timeline" description="A durable record of how this job moved from request to active project.">
        {project.timeline.length === 0 ? (
          <EmptyState title="Timeline is empty" body="Timeline events will appear here as the estimate, schedule, updates, and payments are added." />
        ) : (
          <div className="timeline-list">
            {project.timeline.map((event) => (
              <article className="timeline-item" key={event.id}>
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
