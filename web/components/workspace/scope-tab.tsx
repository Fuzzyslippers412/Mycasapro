"use client";

import { FormEvent } from "react";
import { EmptyState } from "@/components/empty-state";
import { Panel } from "@/components/panel";
import type { Estimate, ProjectDetail } from "@/lib/types";
import { capitalizeLabel, formatMoney, formatTimestamp, WorkspaceRole } from "./helpers";

type ScopeTabProps = {
  role: WorkspaceRole;
  project: ProjectDetail;
  pendingEstimate: Estimate | null;
  canSendEstimate: boolean;
  canProposeChangeOrder: boolean;
  savingEstimate: boolean;
  decisioningEstimateID: string | null;
  savingChangeOrder: boolean;
  decisioningChangeOrderID: string | null;
  changeOrderDecisionNotes: Record<string, string>;
  onChangeOrderNoteChange: (changeOrderID: string, value: string) => void;
  onCreateEstimate: (event: FormEvent<HTMLFormElement>) => void;
  onEstimateDecision: (estimateID: string, decision: "approve" | "reject") => void;
  onCreateChangeOrder: (event: FormEvent<HTMLFormElement>) => void;
  onChangeOrderDecision: (changeOrderID: string, decision: "approve" | "reject") => void;
};

export function ScopeTab({
  role,
  project,
  pendingEstimate,
  canSendEstimate,
  canProposeChangeOrder,
  savingEstimate,
  decisioningEstimateID,
  savingChangeOrder,
  decisioningChangeOrderID,
  changeOrderDecisionNotes,
  onChangeOrderNoteChange,
  onCreateEstimate,
  onEstimateDecision,
  onCreateChangeOrder,
  onChangeOrderDecision,
}: ScopeTabProps) {
  const changeOrders = project.change_orders || [];
  const pendingChangeOrder = changeOrders.find((changeOrder) => changeOrder.status === "proposed") || null;

  return (
    <div className="workspace-tabpanel">
      <Panel title="Scope origin" description="How this project started.">
        {project.item.work_request ? (
          <div className="card-list">
            <article className="mini-card">
              <h3>{project.item.work_request.title}</h3>
              <p>
                {capitalizeLabel(project.item.work_request.category)}, {project.item.work_request.area}, {capitalizeLabel(project.item.work_request.urgency)} priority
              </p>
              <p>{project.item.work_request.description}</p>
              {project.item.work_request.preferred_timing ? <p>Preferred timing: {project.item.work_request.preferred_timing}</p> : null}
            </article>
          </div>
        ) : (
          <EmptyState title="No linked request" body="This project does not currently have the original homeowner request attached." />
        )}
      </Panel>

      <section className="feature-grid two-up">
        <Panel title="Estimate workspace" description="Shared pricing, deposit terms, and approval history stay attached to the job.">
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
                    <span className={`status-pill status-${estimate.status}`}>{estimate.status === "superseded" ? "replaced" : estimate.status}</span>
                  </div>
                  <p>
                    Total {formatMoney(estimate.total_amount_cents)}
                    {estimate.deposit_amount_cents > 0 ? `, Deposit ${formatMoney(estimate.deposit_amount_cents)}` : ""}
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
                    {estimate.decided_at ? `, Decision ${formatTimestamp(estimate.decided_at)}` : ""}
                  </p>
                  {role === "homeowner" && estimate.status === "sent" ? (
                    <div className="inline-actions">
                      <button
                        className="button button-primary"
                        type="button"
                        disabled={decisioningEstimateID === estimate.id}
                        onClick={() => onEstimateDecision(estimate.id, "approve")}
                      >
                        {decisioningEstimateID === estimate.id ? "Saving..." : "Approve estimate"}
                      </button>
                      <button
                        className="button button-secondary"
                        type="button"
                        disabled={decisioningEstimateID === estimate.id}
                        onClick={() => onEstimateDecision(estimate.id, "reject")}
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
            {!canSendEstimate ? (
              <EmptyState title="Work has started" body="Use a change order to price added work." />
            ) : (
              <form className="stack-form" onSubmit={onCreateEstimate}>
                <label className="field">
                  <span>Estimate summary</span>
                  <input name="summary" placeholder="Estimate summary" required />
                </label>
                <div className="compact-grid">
                  <label className="field">
                    <span>Labor ($)</span>
                    <input name="labor_amount" inputMode="decimal" placeholder="0.00" />
                  </label>
                  <label className="field">
                    <span>Materials ($)</span>
                    <input name="materials_amount" inputMode="decimal" placeholder="0.00" />
                  </label>
                </div>
                <div className="compact-grid">
                  <label className="field">
                    <span>Additional item <em>Optional</em></span>
                    <input name="additional_label" placeholder="Permit or disposal" />
                  </label>
                  <label className="field">
                    <span>Additional amount ($) <em>Optional</em></span>
                    <input name="additional_amount" inputMode="decimal" placeholder="0.00" />
                  </label>
                </div>
                <label className="field">
                  <span>Deposit requested ($) <em>Optional</em></span>
                  <input name="deposit_amount" inputMode="decimal" placeholder="0.00" />
                </label>
                <label className="field">
                  <span>Scope notes <em>Optional</em></span>
                  <textarea name="notes" rows={5} placeholder="Exclusions, materials, or schedule assumptions" />
                </label>
                <button className="button button-primary" type="submit" disabled={savingEstimate}>
                  {savingEstimate ? "Sending estimate..." : "Send estimate"}
                </button>
              </form>
            )}
          </Panel>
        ) : (
          <Panel title="Homeowner next step" description="This panel keeps the decision simple when pricing lands.">
            {pendingEstimate ? (
              <div className="card-list">
                <article className="mini-card">
                  <h3>Review the latest estimate</h3>
                  <p>
                    {pendingEstimate.summary} is waiting for your decision at {formatMoney(pendingEstimate.total_amount_cents)}.
                  </p>
                  <p>Approving it replaces any other estimate on this project. Declining it keeps the history and lets the contractor send a revision.</p>
                </article>
              </div>
            ) : (
              <EmptyState title="No decision pending" body="Once the contractor sends or revises pricing, you will be able to approve or decline it here." />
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
                      <li key={item.id}>
                        <span>{item.label}</span>
                        <strong>{formatMoney(item.amount_cents)}</strong>
                      </li>
                    ))}
                    <li>
                      <span>Added scope total</span>
                      <strong>{formatMoney(changeOrder.total_delta_cents)}</strong>
                    </li>
                  </ul>
                  <p className="metric-caption">
                    Proposed {formatTimestamp(changeOrder.created_at)}
                    {changeOrder.decided_at ? `, Decided ${formatTimestamp(changeOrder.decided_at)}` : ""}
                  </p>
                  {changeOrder.decision_note ? <p>Homeowner note: {changeOrder.decision_note}</p> : null}
                  {role === "homeowner" && changeOrder.status === "proposed" ? (
                    <div className="appointment-decision">
                      <label className="field">
                        <span>Decision note</span>
                        <input
                          value={changeOrderDecisionNotes[changeOrder.id] || ""}
                          onChange={(event) => onChangeOrderNoteChange(changeOrder.id, event.target.value)}
                          placeholder="Optional when approving; required when declining"
                        />
                      </label>
                      <div className="inline-actions">
                        <button className="button button-primary" type="button" disabled={decisioningChangeOrderID === changeOrder.id} onClick={() => onChangeOrderDecision(changeOrder.id, "approve")}>
                          {decisioningChangeOrderID === changeOrder.id ? "Saving..." : "Approve added work"}
                        </button>
                        <button className="button button-secondary" type="button" disabled={decisioningChangeOrderID === changeOrder.id} onClick={() => onChangeOrderDecision(changeOrder.id, "reject")}>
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
              <form className="stack-form" onSubmit={onCreateChangeOrder}>
                <label className="field">
                  <span>Added work summary</span>
                  <input name="change_summary" placeholder="Added work summary" maxLength={300} required />
                </label>
                <label className="field">
                  <span>Why the scope changed</span>
                  <textarea name="change_reason" rows={4} maxLength={5000} placeholder="What changed, why it was not part of the original scope, and what happens if it is declined" required />
                </label>
                <div className="compact-grid">
                  <label className="field">
                    <span>Additional labor ($)</span>
                    <input name="change_labor_amount" inputMode="decimal" placeholder="0.00" />
                  </label>
                  <label className="field">
                    <span>Additional materials ($)</span>
                    <input name="change_materials_amount" inputMode="decimal" placeholder="0.00" />
                  </label>
                </div>
                <div className="compact-grid">
                  <label className="field">
                    <span>Other item <em>Optional</em></span>
                    <input name="change_additional_label" placeholder="Hardware or disposal" />
                  </label>
                  <label className="field">
                    <span>Other amount ($) <em>Optional</em></span>
                    <input name="change_additional_amount" inputMode="decimal" placeholder="0.00" />
                  </label>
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
              <div className="card-list">
                <article className="mini-card">
                  <h3>Your decision is needed</h3>
                  <p>
                    {pendingChangeOrder.summary} adds {formatMoney(pendingChangeOrder.total_delta_cents)} to the approved scope.
                  </p>
                </article>
              </div>
            ) : (
              <EmptyState title="No change waiting" body="The approved scope remains the source of truth." />
            )}
          </Panel>
        )}
      </section>
    </div>
  );
}
