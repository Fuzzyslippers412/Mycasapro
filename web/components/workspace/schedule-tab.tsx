"use client";

import { FormEvent } from "react";
import { EmptyState } from "@/components/empty-state";
import { Panel } from "@/components/panel";
import type { Appointment, ProjectDetail } from "@/lib/types";
import { formatTimestamp, WorkspaceRole } from "./helpers";

type ScheduleTabProps = {
  role: WorkspaceRole;
  project: ProjectDetail;
  upcomingAppointment: Appointment | null;
  savingAppointment: boolean;
  decisioningAppointmentID: string | null;
  cancellingAppointmentID: string | null;
  appointmentDecisionNotes: Record<string, string>;
  onAppointmentNoteChange: (appointmentID: string, value: string) => void;
  onCreateAppointment: (event: FormEvent<HTMLFormElement>) => void;
  onAppointmentDecision: (appointmentID: string, decision: "approve" | "decline") => void;
  onCancelAppointment: (appointmentID: string) => void;
};

export function ScheduleTab({
  role,
  project,
  upcomingAppointment,
  savingAppointment,
  decisioningAppointmentID,
  cancellingAppointmentID,
  appointmentDecisionNotes,
  onAppointmentNoteChange,
  onCreateAppointment,
  onAppointmentDecision,
  onCancelAppointment,
}: ScheduleTabProps) {
  return (
    <div className="workspace-tabpanel">
      <section className="feature-grid two-up">
        <Panel title="Visits and schedule" description="Everyone can see when the next site visit is happening.">
          {project.appointments.length === 0 ? (
            <EmptyState title="No visits scheduled yet" body="Once the contractor proposes a walkthrough or repair visit, it will appear here with the full time window." />
          ) : (
            <div className="card-list">
              {project.appointments.map((appointment) => (
                <article className="mini-card" key={appointment.id}>
                  <div className="mini-card-topline">
                    <h3>{appointment.title}</h3>
                    <span className={`status-pill status-${appointment.status}`}>{appointment.status}</span>
                  </div>
                  <p>
                    {formatTimestamp(appointment.starts_at)} to {formatTimestamp(appointment.ends_at)}
                  </p>
                  {appointment.notes ? <p>{appointment.notes}</p> : null}
                  {appointment.decision_note ? <p>Decision note: {appointment.decision_note}</p> : null}
                  {appointment.cancellation_note ? <p>Cancellation note: {appointment.cancellation_note}</p> : null}
                  {role === "homeowner" && appointment.status === "proposed" ? (
                    <div className="appointment-decision">
                      <label className="field">
                        <span>Optional note</span>
                        <input
                          value={appointmentDecisionNotes[appointment.id] || ""}
                          onChange={(event) => onAppointmentNoteChange(appointment.id, event.target.value)}
                          placeholder="Access note or a better time"
                        />
                      </label>
                      <div className="inline-actions">
                        <button
                          className="button button-primary"
                          type="button"
                          disabled={decisioningAppointmentID === appointment.id}
                          onClick={() => onAppointmentDecision(appointment.id, "approve")}
                        >
                          {decisioningAppointmentID === appointment.id ? "Saving..." : "Confirm visit"}
                        </button>
                        <button
                          className="button button-secondary"
                          type="button"
                          disabled={decisioningAppointmentID === appointment.id}
                          onClick={() => onAppointmentDecision(appointment.id, "decline")}
                        >
                          Request another time
                        </button>
                      </div>
                    </div>
                  ) : null}
                  {appointment.status === "scheduled" || (role === "contractor" && appointment.status === "proposed") ? (
                    <div className="appointment-decision">
                      <label className="field">
                        <span>Cancellation note <span className="sr-only">for {appointment.title}</span></span>
                        <input
                          value={appointmentDecisionNotes[appointment.id] || ""}
                          onChange={(event) => onAppointmentNoteChange(appointment.id, event.target.value)}
                          placeholder="Reason or next step (optional)"
                        />
                      </label>
                      <div className="inline-actions">
                        <button
                          className="button button-secondary"
                          type="button"
                          disabled={cancellingAppointmentID === appointment.id}
                          onClick={() => onCancelAppointment(appointment.id)}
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
            <form className="stack-form" onSubmit={onCreateAppointment}>
              <label>
                Visit title
                <input name="title" placeholder="Visit title" required />
              </label>
              <div className="compact-grid">
                <label>
                  Arrival
                  <input name="starts_at" type="datetime-local" required />
                </label>
                <label>
                  End
                  <input name="ends_at" type="datetime-local" required />
                </label>
              </div>
              <label>
                Arrival notes
                <textarea name="notes" rows={4} placeholder="Arrival notes, access details, or prep instructions" />
              </label>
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
                  <h3>Next confirmed visit</h3>
                  <p>
                    {upcomingAppointment.title} is confirmed for {formatTimestamp(upcomingAppointment.starts_at)}.
                  </p>
                  <p>Need to reschedule? Keep the conversation on this project so the history stays clear for both sides.</p>
                </article>
              </div>
            ) : (
              <EmptyState title="Waiting on a scheduled visit" body="After you approve scope, the contractor can propose a time for you to confirm here." />
            )}
          </Panel>
        )}
      </section>
    </div>
  );
}
