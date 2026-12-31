"use client";

import { FormEvent } from "react";
import { EmptyState } from "@/components/empty-state";
import { Panel } from "@/components/panel";
import type { ProjectDetail } from "@/lib/types";
import { authorLabel, formatTimestamp, WorkspaceRole } from "./helpers";

type UpdatesTabProps = {
  role: WorkspaceRole;
  project: ProjectDetail;
  savingWorkUpdate: boolean;
  savingMessage: boolean;
  onCreateWorkUpdate: (event: FormEvent<HTMLFormElement>) => void;
  onCreateMessage: (event: FormEvent<HTMLFormElement>) => void;
};

export function UpdatesTab({
  role,
  project,
  savingWorkUpdate,
  savingMessage,
  onCreateWorkUpdate,
  onCreateMessage,
}: UpdatesTabProps) {
  const workUpdates = project.work_updates || [];

  return (
    <div className="workspace-tabpanel">
      <section className="feature-grid two-up">
        <Panel title="Latest field updates" description="A running record between visits and final completion.">
          {workUpdates.length ? (
            <div className="card-list">
              {workUpdates.map((update) => (
                <article className="mini-card" key={update.id}>
                  <div className="mini-card-topline">
                    <h3>{update.kind === "blocked" ? "Blocker reported" : update.kind === "resumed" ? "Work resumed" : "Progress update"}</h3>
                    <span className={`status-pill status-${update.kind}`}>{update.kind}</span>
                  </div>
                  <p>{update.summary}</p>
                  <p className="metric-caption">{formatTimestamp(update.created_at)}</p>
                </article>
              ))}
            </div>
          ) : (
            <EmptyState title="No field updates yet" body="Contractor updates will appear here after work starts." />
          )}
        </Panel>

        {role === "contractor" && ["in_progress", "blocked"].includes(project.item.project.status) ? (
          <Panel
            title={project.item.project.status === "blocked" ? "Resume work" : "Post a work update"}
            description={
              project.item.project.status === "blocked"
                ? "Explain what changed so the homeowner knows the blocker is resolved."
                : "Record real progress or flag a blocker before it becomes a surprise."
            }
          >
            <form className="stack-form" onSubmit={onCreateWorkUpdate}>
              {project.item.project.status === "in_progress" ? (
                <label>
                  Update type
                  <select name="kind" defaultValue="progress">
                    <option value="progress">Progress update</option>
                    <option value="blocked">Work is blocked</option>
                  </select>
                </label>
              ) : null}
              <label>
                {project.item.project.status === "blocked" ? "Resolution details" : "Work update"}
                <textarea
                  name="summary"
                  rows={4}
                  maxLength={5000}
                  placeholder={project.item.project.status === "blocked" ? "What resolved the blocker, and what happens next?" : "What changed, what was completed, or what is needed?"}
                  required
                />
              </label>
              <button className="button button-primary" type="submit" disabled={savingWorkUpdate}>
                {savingWorkUpdate ? "Saving..." : project.item.project.status === "blocked" ? "Resume work" : "Save update"}
              </button>
            </form>
          </Panel>
        ) : (
          <Panel title="Field progress status" description="Work updates keep both sides aligned without side texts.">
            <EmptyState
              title={role === "contractor" ? "Start work to post field updates" : "Shared field log"}
              body={
                role === "contractor"
                  ? "Once the approved project is marked started, you can log progress or report blockers here."
                  : "Every progress note and blocker logged by the contractor appears in chronological order."
              }
            />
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
          <form className="stack-form" onSubmit={onCreateMessage}>
            {role === "contractor" ? (
              <label>
                Visibility
                <select name="visibility" defaultValue="shared">
                  <option value="shared">Shared with homeowner</option>
                  <option value="internal">Internal contractor note</option>
                </select>
              </label>
            ) : null}
            <label>
              Message
              <textarea name="body" rows={5} placeholder="Write a project update or question" required />
            </label>
            <button className="button button-primary" type="submit" disabled={savingMessage}>
              {savingMessage ? "Sending..." : role === "contractor" ? "Post update" : "Send message"}
            </button>
          </form>
        </Panel>
      </section>
    </div>
  );
}
