"use client";

import { FormEvent } from "react";
import { EmptyState } from "@/components/empty-state";
import { Panel } from "@/components/panel";
import { appURL } from "@/lib/api";
import type { ProjectDetail } from "@/lib/types";
import { formatFileSize, formatTimestamp, WorkspaceRole } from "./helpers";

type FilesTabProps = {
  role: WorkspaceRole;
  userID: string;
  project: ProjectDetail;
  uploadingCompletionClaimID: string | null;
  onUploadCompletionEvidence: (event: FormEvent<HTMLFormElement>, claimID: string) => void;
};

export function FilesTab({
  role,
  userID,
  project,
  uploadingCompletionClaimID,
  onUploadCompletionEvidence,
}: FilesTabProps) {
  const actorSegment = role === "homeowner" ? "homeowners" : "contractors";
  const requestAttachments = project.item.work_request?.attachments || [];
  const completionClaims = project.completion_claims || [];
  const completionFiles = completionClaims.flatMap((claim) =>
    (claim.attachments || []).map((attachment) => ({
      claim,
      attachment,
      href: `${appURL}/api/v1/${actorSegment}/${userID}/projects/${project.item.project.id}/completion-claims/${claim.id}/attachments/${attachment.id}`,
    })),
  );
  const submittedClaim = completionClaims.find((claim) => claim.status === "submitted") || null;

  return (
    <div className="workspace-tabpanel">
      <section className="feature-grid two-up">
        <Panel title="Repair request files" description="Photos and documents attached when the homeowner reported the issue.">
          {requestAttachments.length === 0 ? (
            <EmptyState title="No request files attached" body="The original repair request did not include photos or PDFs." />
          ) : (
            <div className="passport-list">
              {requestAttachments.map((attachment) => (
                <article className="passport-row" key={attachment.id}>
                  <div className="passport-row-main">
                    <strong>{attachment.file_name}</strong>
                    <div className="passport-meta">
                      <span>{attachment.content_type.startsWith("image/") ? "Photo" : "PDF document"}</span>
                      <span>{formatFileSize(attachment.size_bytes)}</span>
                      <span>Added {formatTimestamp(attachment.created_at)}</span>
                    </div>
                  </div>
                  <div className="passport-row-actions">
                    <a
                      className="secondary-button"
                      href={`${appURL}/api/v1/${actorSegment}/${userID}/work-requests/${project.item.work_request!.id}/attachments/${attachment.id}`}
                      target="_blank"
                      rel="noreferrer"
                    >
                      Open file
                    </a>
                  </div>
                </article>
              ))}
            </div>
          )}
        </Panel>

        <Panel title="Completion evidence" description="Photos and documents attached to completion handoffs on this project.">
          {completionFiles.length === 0 ? (
            <EmptyState title="No completion files yet" body="Evidence uploaded with a completion handoff appears here for review and permanent reference." />
          ) : (
            <div className="passport-list">
              {completionFiles.map(({ claim, attachment, href }) => (
                <article className="passport-row" key={attachment.id}>
                  <div className="passport-row-main">
                    <strong>{attachment.file_name}</strong>
                    <div className="passport-meta">
                      <span>{attachment.content_type.startsWith("image/") ? "Photo" : "PDF document"}</span>
                      <span>{formatFileSize(attachment.size_bytes)}</span>
                      <span>Handoff ({claim.status})</span>
                    </div>
                  </div>
                  <div className="passport-row-actions">
                    <a className="secondary-button" href={href} target="_blank" rel="noreferrer">
                      Open file
                    </a>
                  </div>
                </article>
              ))}
            </div>
          )}

          {role === "contractor" && submittedClaim && (submittedClaim.attachments?.length || 0) < 5 ? (
            <form className="stack-form compact-form" onSubmit={(event) => onUploadCompletionEvidence(event, submittedClaim.id)}>
              <label>
                Add evidence to current handoff
                <input name="evidence" type="file" accept="image/jpeg,image/png,image/webp,image/heic,image/heif,application/pdf" multiple required />
              </label>
              <button className="button button-secondary" type="submit" disabled={uploadingCompletionClaimID === submittedClaim.id}>
                {uploadingCompletionClaimID === submittedClaim.id ? "Uploading..." : "Upload evidence"}
              </button>
            </form>
          ) : null}
        </Panel>
      </section>
    </div>
  );
}
