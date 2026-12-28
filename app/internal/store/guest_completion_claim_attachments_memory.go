package store

import (
	"context"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) CreateGuestCompletionClaimAttachment(_ context.Context, input CreateGuestCompletionClaimAttachmentInput) (domain.Attachment, error) {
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

	s.mu.Lock()
	defer s.mu.Unlock()
	stored, err := s.activeInviteByHashLocked(input.TokenHash, now)
	if err != nil {
		return domain.Attachment{}, err
	}
	projectID := ""
	for _, estimate := range s.guestEstimates {
		if estimate.InviteID == stored.Invite.ID && estimate.Status == domain.GuestEstimateStatusApproved && estimate.AwardedProjectID != "" {
			projectID = estimate.AwardedProjectID
			break
		}
	}
	if projectID == "" {
		return domain.Attachment{}, ErrProjectNotFound
	}
	claimFound := false
	claimAvailable := false
	for _, claim := range s.completionClaims {
		if claim.ID == input.ClaimID && claim.ProjectID == projectID {
			claimFound = true
			claimAvailable = claim.Status == domain.CompletionClaimStatusSubmitted
			break
		}
	}
	if !claimFound {
		return domain.Attachment{}, ErrCompletionClaimNotFound
	}
	if !claimAvailable {
		return domain.Attachment{}, ErrCompletionClaimUnavailable
	}
	if len(s.listCompletionClaimAttachmentsLocked(input.ClaimID)) >= 5 {
		return domain.Attachment{}, ErrAttachmentLimit
	}
	attachment := domain.Attachment{
		ID: newID("att"), ProjectID: projectID, CompletionClaimID: input.ClaimID,
		FileName: input.FileName, ContentType: input.ContentType, SizeBytes: input.SizeBytes,
		SHA256: input.SHA256, StorageKey: input.StorageKey, CreatedAt: now,
	}
	s.attachments = append(s.attachments, attachment)
	return attachment, nil
}

func (s *MemoryStore) GetCompletionClaimAttachmentForInvite(_ context.Context, tokenHash string, claimID string, attachmentID string, now time.Time) (domain.Attachment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	stored, err := s.activeInviteByHashLocked(strings.TrimSpace(tokenHash), now)
	if err != nil {
		return domain.Attachment{}, err
	}
	projectID := ""
	for _, estimate := range s.guestEstimates {
		if estimate.InviteID == stored.Invite.ID && estimate.Status == domain.GuestEstimateStatusApproved && estimate.AwardedProjectID != "" {
			projectID = estimate.AwardedProjectID
			break
		}
	}
	if projectID == "" {
		return domain.Attachment{}, ErrAttachmentNotFound
	}
	return s.completionClaimAttachmentLocked(projectID, claimID, attachmentID)
}
