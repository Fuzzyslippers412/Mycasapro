package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *PostgresStore) CreateGuestCompletionClaimAttachment(ctx context.Context, input CreateGuestCompletionClaimAttachmentInput) (domain.Attachment, error) {
	input.TokenHash = strings.TrimSpace(input.TokenHash)
	input.ClaimID = strings.TrimSpace(input.ClaimID)
	input.StorageKey = strings.TrimSpace(input.StorageKey)
	input.FileName = strings.TrimSpace(input.FileName)
	input.ContentType = strings.TrimSpace(input.ContentType)
	input.SHA256 = strings.TrimSpace(input.SHA256)
	if input.TokenHash == "" || input.ClaimID == "" || input.StorageKey == "" || input.FileName == "" ||
		input.ContentType == "" || input.SizeBytes <= 0 || input.SHA256 == "" {
		return domain.Attachment{}, ErrInvalidInput
	}
	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Attachment{}, err
	}
	defer rollback(tx)
	invite, err := getInviteByTokenHashUsing(ctx, tx, input.TokenHash, now)
	if err != nil {
		return domain.Attachment{}, err
	}
	var projectID string
	if err := tx.QueryRowContext(ctx, `
		select pr.id
		from guest_estimates ge
		join projects pr on pr.id=ge.awarded_project_id
		where ge.invite_id=$1 and ge.status=$2
	`, invite.ID, string(domain.GuestEstimateStatusApproved)).Scan(&projectID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Attachment{}, ErrProjectNotFound
		}
		return domain.Attachment{}, err
	}
	var claimStatus string
	if err := tx.QueryRowContext(ctx, `select status from project_completion_claims where id=$1 and project_id=$2 for update`, input.ClaimID, projectID).Scan(&claimStatus); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Attachment{}, ErrCompletionClaimNotFound
		}
		return domain.Attachment{}, err
	}
	if domain.CompletionClaimStatus(claimStatus) != domain.CompletionClaimStatusSubmitted {
		return domain.Attachment{}, ErrCompletionClaimUnavailable
	}
	var attachmentCount int
	if err := tx.QueryRowContext(ctx, `select count(*) from completion_claim_attachments where completion_claim_id=$1`, input.ClaimID).Scan(&attachmentCount); err != nil {
		return domain.Attachment{}, err
	}
	if attachmentCount >= 5 {
		return domain.Attachment{}, ErrAttachmentLimit
	}
	attachment := domain.Attachment{
		ID: newID("att"), ProjectID: projectID, CompletionClaimID: input.ClaimID,
		FileName: input.FileName, ContentType: input.ContentType, SizeBytes: input.SizeBytes,
		SHA256: input.SHA256, StorageKey: input.StorageKey, CreatedAt: now,
	}
	if _, err := tx.ExecContext(ctx, `
		insert into attachments (
			id, work_request_id, project_id, uploaded_by_user_id, file_name, content_type,
			size_bytes, sha256, storage_key, created_at
		) values ($1,null,$2,null,$3,$4,$5,$6,$7,$8)
	`, attachment.ID, attachment.ProjectID, attachment.FileName, attachment.ContentType,
		attachment.SizeBytes, attachment.SHA256, attachment.StorageKey, attachment.CreatedAt); err != nil {
		return domain.Attachment{}, err
	}
	if _, err := tx.ExecContext(ctx, `insert into completion_claim_attachments (completion_claim_id, attachment_id) values ($1,$2)`, input.ClaimID, attachment.ID); err != nil {
		return domain.Attachment{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Attachment{}, err
	}
	return attachment, nil
}

func (s *PostgresStore) GetCompletionClaimAttachmentForInvite(ctx context.Context, tokenHash string, claimID string, attachmentID string, now time.Time) (domain.Attachment, error) {
	invite, err := getInviteByTokenHashUsing(ctx, s.db, strings.TrimSpace(tokenHash), now)
	if err != nil {
		return domain.Attachment{}, err
	}
	attachment, err := scanAttachment(s.db.QueryRowContext(ctx, `
		select a.id, a.work_request_id, a.project_id, a.uploaded_by_user_id, a.file_name,
		       a.content_type, a.size_bytes, a.sha256, a.storage_key, a.created_at
		from attachments a
		join completion_claim_attachments cca on cca.attachment_id=a.id
		join project_completion_claims claim on claim.id=cca.completion_claim_id
		join guest_estimates ge on ge.awarded_project_id=claim.project_id
		where ge.invite_id=$1 and ge.status=$2 and claim.id=$3 and a.id=$4
	`, invite.ID, string(domain.GuestEstimateStatusApproved), strings.TrimSpace(claimID), strings.TrimSpace(attachmentID)))
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, ErrAttachmentNotFound) {
		return domain.Attachment{}, ErrAttachmentNotFound
	}
	if err != nil {
		return domain.Attachment{}, err
	}
	attachment.CompletionClaimID = strings.TrimSpace(claimID)
	return attachment, nil
}
