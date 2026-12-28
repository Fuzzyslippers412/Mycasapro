package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *PostgresStore) CreateCompletionClaimAttachment(ctx context.Context, input CreateCompletionClaimAttachmentInput) (domain.Attachment, error) {
	input.ContractorUserID = strings.TrimSpace(input.ContractorUserID)
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.ClaimID = strings.TrimSpace(input.ClaimID)
	input.StorageKey = strings.TrimSpace(input.StorageKey)
	input.FileName = strings.TrimSpace(input.FileName)
	input.ContentType = strings.TrimSpace(input.ContentType)
	input.SHA256 = strings.TrimSpace(input.SHA256)
	if input.ContractorUserID == "" || input.ProjectID == "" || input.ClaimID == "" || input.StorageKey == "" ||
		input.FileName == "" || input.ContentType == "" || input.SizeBytes <= 0 || input.SHA256 == "" {
		return domain.Attachment{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Attachment{}, err
	}
	defer rollback(tx)
	var orgID string
	if err := tx.QueryRowContext(ctx, `select contractor_org_id from projects where id=$1 for update`, input.ProjectID).Scan(&orgID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Attachment{}, ErrProjectNotFound
		}
		return domain.Attachment{}, err
	}
	var member bool
	if err := tx.QueryRowContext(ctx, `select exists(select 1 from organization_members where organization_id=$1 and user_id=$2)`, orgID, input.ContractorUserID).Scan(&member); err != nil {
		return domain.Attachment{}, err
	}
	if !member {
		return domain.Attachment{}, ErrProjectNotFound
	}
	var claimStatus string
	if err := tx.QueryRowContext(ctx, `select status from project_completion_claims where id=$1 and project_id=$2 for update`, input.ClaimID, input.ProjectID).Scan(&claimStatus); err != nil {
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
		ID: newID("att"), ProjectID: input.ProjectID, CompletionClaimID: input.ClaimID,
		UploadedByUserID: input.ContractorUserID, FileName: input.FileName, ContentType: input.ContentType,
		SizeBytes: input.SizeBytes, SHA256: input.SHA256, StorageKey: input.StorageKey, CreatedAt: time.Now().UTC(),
	}
	if _, err := tx.ExecContext(ctx, `
		insert into attachments (
			id, work_request_id, project_id, uploaded_by_user_id, file_name, content_type,
			size_bytes, sha256, storage_key, created_at
		) values ($1,null,$2,$3,$4,$5,$6,$7,$8,$9)
	`, attachment.ID, attachment.ProjectID, attachment.UploadedByUserID, attachment.FileName,
		attachment.ContentType, attachment.SizeBytes, attachment.SHA256, attachment.StorageKey, attachment.CreatedAt); err != nil {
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

func (s *PostgresStore) ListCompletionClaimAttachments(ctx context.Context, claimID string) ([]domain.Attachment, error) {
	rows, err := s.db.QueryContext(ctx, `
		select a.id, a.work_request_id, a.project_id, a.uploaded_by_user_id, a.file_name,
		       a.content_type, a.size_bytes, a.sha256, a.storage_key, a.created_at
		from attachments a
		join completion_claim_attachments cca on cca.attachment_id=a.id
		where cca.completion_claim_id=$1
		order by a.created_at asc
	`, strings.TrimSpace(claimID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Attachment, 0)
	for rows.Next() {
		attachment, err := scanAttachment(rows)
		if err != nil {
			return nil, err
		}
		attachment.CompletionClaimID = strings.TrimSpace(claimID)
		out = append(out, attachment)
	}
	return out, rows.Err()
}

func (s *PostgresStore) GetCompletionClaimAttachmentForHomeowner(ctx context.Context, homeownerUserID string, projectID string, claimID string, attachmentID string) (domain.Attachment, error) {
	return s.getCompletionClaimAttachment(ctx, projectID, claimID, attachmentID, `
		exists(select 1 from properties p where p.id=pr.property_id and p.homeowner_user_id=$4)
	`, strings.TrimSpace(homeownerUserID))
}

func (s *PostgresStore) GetCompletionClaimAttachmentForContractor(ctx context.Context, contractorUserID string, projectID string, claimID string, attachmentID string) (domain.Attachment, error) {
	return s.getCompletionClaimAttachment(ctx, projectID, claimID, attachmentID, `
		exists(select 1 from organization_members om where om.organization_id=pr.contractor_org_id and om.user_id=$4)
	`, strings.TrimSpace(contractorUserID))
}

func (s *PostgresStore) getCompletionClaimAttachment(ctx context.Context, projectID string, claimID string, attachmentID string, authorizationSQL string, actorID string) (domain.Attachment, error) {
	attachment, err := scanAttachment(s.db.QueryRowContext(ctx, `
		select a.id, a.work_request_id, a.project_id, a.uploaded_by_user_id, a.file_name,
		       a.content_type, a.size_bytes, a.sha256, a.storage_key, a.created_at
		from attachments a
		join completion_claim_attachments cca on cca.attachment_id=a.id
		join project_completion_claims claim on claim.id=cca.completion_claim_id
		join projects pr on pr.id=claim.project_id
		where pr.id=$1 and claim.id=$2 and a.id=$3 and `+authorizationSQL,
		strings.TrimSpace(projectID), strings.TrimSpace(claimID), strings.TrimSpace(attachmentID), actorID))
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, ErrAttachmentNotFound) {
		return domain.Attachment{}, ErrAttachmentNotFound
	}
	if err != nil {
		return domain.Attachment{}, err
	}
	attachment.CompletionClaimID = strings.TrimSpace(claimID)
	return attachment, nil
}
