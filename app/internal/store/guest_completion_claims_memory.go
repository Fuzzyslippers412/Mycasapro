package store

import (
	"context"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) CreateGuestCompletionClaim(_ context.Context, input CreateGuestCompletionClaimInput) (domain.ProjectCompletionClaim, error) {
	input.TokenHash = strings.TrimSpace(input.TokenHash)
	input.Summary = strings.TrimSpace(input.Summary)
	if input.TokenHash == "" || input.Summary == "" {
		return domain.ProjectCompletionClaim{}, ErrInvalidInput
	}
	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	stored, err := s.activeInviteByHashLocked(input.TokenHash, now)
	if err != nil {
		return domain.ProjectCompletionClaim{}, err
	}

	projectIndex := -1
	for _, estimate := range s.guestEstimates {
		if estimate.InviteID != stored.Invite.ID || estimate.Status != domain.GuestEstimateStatusApproved || estimate.AwardedProjectID == "" {
			continue
		}
		for index := range s.projects {
			if s.projects[index].ID == estimate.AwardedProjectID {
				projectIndex = index
				break
			}
		}
		break
	}
	if projectIndex < 0 {
		return domain.ProjectCompletionClaim{}, ErrCompletionClaimUnavailable
	}
	project := s.projects[projectIndex]
	if !projectAcceptsCompletionClaim(project.Status) {
		return domain.ProjectCompletionClaim{}, ErrCompletionClaimUnavailable
	}
	if s.projectHasPendingChangeOrderLocked(project.ID) {
		return domain.ProjectCompletionClaim{}, ErrCompletionClaimUnavailable
	}
	for _, claim := range s.completionClaims {
		if claim.ProjectID == project.ID && claim.Status == domain.CompletionClaimStatusSubmitted {
			return domain.ProjectCompletionClaim{}, ErrCompletionClaimUnavailable
		}
	}
	claim := domain.ProjectCompletionClaim{
		ID: newID("claim"), ProjectID: project.ID, ContractorOrgID: project.ContractorOrgID,
		Summary: input.Summary, Status: domain.CompletionClaimStatusSubmitted, CreatedAt: now, UpdatedAt: now,
		Attachments: []domain.Attachment{},
	}
	s.completionClaims = append(s.completionClaims, claim)
	s.projects[projectIndex].Status = domain.ProjectStatusCompletionReview
	return claim, nil
}
