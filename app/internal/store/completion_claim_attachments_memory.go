package store

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) CreateCompletionClaimAttachment(_ context.Context, input CreateCompletionClaimAttachmentInput) (domain.Attachment, error) {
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
	s.mu.Lock()
	defer s.mu.Unlock()
	project, ok := s.projectByIDLocked(input.ProjectID)
	if !ok || !s.userBelongsToOrganizationLocked(input.ContractorUserID, project.ContractorOrgID) {
		return domain.Attachment{}, ErrProjectNotFound
	}
	claimFound := false
	claimAvailable := false
	for _, claim := range s.completionClaims {
		if claim.ID == input.ClaimID && claim.ProjectID == project.ID {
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
		ID: newID("att"), ProjectID: project.ID, CompletionClaimID: input.ClaimID,
		UploadedByUserID: input.ContractorUserID, FileName: input.FileName, ContentType: input.ContentType,
		SizeBytes: input.SizeBytes, SHA256: input.SHA256, StorageKey: input.StorageKey, CreatedAt: time.Now().UTC(),
	}
	s.attachments = append(s.attachments, attachment)
	return attachment, nil
}

func (s *MemoryStore) ListCompletionClaimAttachments(_ context.Context, claimID string) ([]domain.Attachment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.listCompletionClaimAttachmentsLocked(strings.TrimSpace(claimID)), nil
}

func (s *MemoryStore) listCompletionClaimAttachmentsLocked(claimID string) []domain.Attachment {
	out := make([]domain.Attachment, 0)
	for _, attachment := range s.attachments {
		if attachment.CompletionClaimID == claimID {
			out = append(out, attachment)
		}
	}
	slices.SortFunc(out, func(a, b domain.Attachment) int { return a.CreatedAt.Compare(b.CreatedAt) })
	return out
}

func (s *MemoryStore) GetCompletionClaimAttachmentForHomeowner(_ context.Context, homeownerUserID string, projectID string, claimID string, attachmentID string) (domain.Attachment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	project, ok := s.projectByIDLocked(strings.TrimSpace(projectID))
	if !ok {
		return domain.Attachment{}, ErrAttachmentNotFound
	}
	property, ok := s.propertyByIDLocked(project.PropertyID)
	if !ok || property.HomeownerUserID != strings.TrimSpace(homeownerUserID) {
		return domain.Attachment{}, ErrAttachmentNotFound
	}
	return s.completionClaimAttachmentLocked(project.ID, claimID, attachmentID)
}

func (s *MemoryStore) GetCompletionClaimAttachmentForContractor(_ context.Context, contractorUserID string, projectID string, claimID string, attachmentID string) (domain.Attachment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	project, ok := s.projectByIDLocked(strings.TrimSpace(projectID))
	if !ok || !s.userBelongsToOrganizationLocked(strings.TrimSpace(contractorUserID), project.ContractorOrgID) {
		return domain.Attachment{}, ErrAttachmentNotFound
	}
	return s.completionClaimAttachmentLocked(project.ID, claimID, attachmentID)
}

func (s *MemoryStore) completionClaimAttachmentLocked(projectID string, claimID string, attachmentID string) (domain.Attachment, error) {
	claimID = strings.TrimSpace(claimID)
	attachmentID = strings.TrimSpace(attachmentID)
	for _, attachment := range s.attachments {
		if attachment.ID == attachmentID && attachment.ProjectID == projectID && attachment.CompletionClaimID == claimID {
			return attachment, nil
		}
	}
	return domain.Attachment{}, ErrAttachmentNotFound
}
