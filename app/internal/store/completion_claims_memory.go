package store

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) CreateCompletionClaim(_ context.Context, input CreateCompletionClaimInput) (domain.ProjectCompletionClaim, error) {
	input.ContractorUserID = strings.TrimSpace(input.ContractorUserID)
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.Summary = strings.TrimSpace(input.Summary)
	if input.ContractorUserID == "" || input.ProjectID == "" || input.Summary == "" {
		return domain.ProjectCompletionClaim{}, ErrInvalidInput
	}
	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	projectIndex := -1
	for index := range s.projects {
		if s.projects[index].ID == input.ProjectID {
			projectIndex = index
			break
		}
	}
	if projectIndex < 0 {
		return domain.ProjectCompletionClaim{}, ErrProjectNotFound
	}
	project := s.projects[projectIndex]
	if !s.userBelongsToOrganizationLocked(input.ContractorUserID, project.ContractorOrgID) {
		return domain.ProjectCompletionClaim{}, ErrForbidden
	}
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

func (s *MemoryStore) DecideCompletionClaim(_ context.Context, input DecideCompletionClaimInput) (domain.ProjectCompletionClaim, error) {
	input.HomeownerUserID = strings.TrimSpace(input.HomeownerUserID)
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.ClaimID = strings.TrimSpace(input.ClaimID)
	input.DecisionNote = strings.TrimSpace(input.DecisionNote)
	if input.HomeownerUserID == "" || input.ProjectID == "" || input.ClaimID == "" || !validCompletionDecision(input.Decision) {
		return domain.ProjectCompletionClaim{}, ErrInvalidInput
	}
	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	projectIndex := -1
	for index := range s.projects {
		if s.projects[index].ID == input.ProjectID {
			projectIndex = index
			break
		}
	}
	if projectIndex < 0 {
		return domain.ProjectCompletionClaim{}, ErrProjectNotFound
	}
	property, ok := s.propertyByIDLocked(s.projects[projectIndex].PropertyID)
	if !ok || property.HomeownerUserID != input.HomeownerUserID {
		return domain.ProjectCompletionClaim{}, ErrProjectNotFound
	}
	claimIndex := -1
	for index := range s.completionClaims {
		if s.completionClaims[index].ID == input.ClaimID && s.completionClaims[index].ProjectID == input.ProjectID {
			claimIndex = index
			break
		}
	}
	if claimIndex < 0 {
		return domain.ProjectCompletionClaim{}, ErrCompletionClaimNotFound
	}
	if s.completionClaims[claimIndex].Status != domain.CompletionClaimStatusSubmitted {
		return domain.ProjectCompletionClaim{}, ErrCompletionClaimUnavailable
	}
	s.completionClaims[claimIndex].Status = input.Decision
	s.completionClaims[claimIndex].DecisionNote = input.DecisionNote
	s.completionClaims[claimIndex].UpdatedAt = now
	s.completionClaims[claimIndex].DecidedAt = &now
	if input.Decision == domain.CompletionClaimStatusAccepted {
		s.projects[projectIndex].Status = domain.ProjectStatusCompleted
	} else {
		s.projects[projectIndex].Status = domain.ProjectStatusInProgress
	}
	return s.completionClaims[claimIndex], nil
}

func (s *MemoryStore) ListCompletionClaimsForProject(_ context.Context, projectID string) ([]domain.ProjectCompletionClaim, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.listCompletionClaimsForProjectLocked(strings.TrimSpace(projectID)), nil
}

func (s *MemoryStore) listCompletionClaimsForProjectLocked(projectID string) []domain.ProjectCompletionClaim {
	out := make([]domain.ProjectCompletionClaim, 0)
	for _, claim := range s.completionClaims {
		if claim.ProjectID == projectID {
			claim.Attachments = s.listCompletionClaimAttachmentsLocked(claim.ID)
			out = append(out, claim)
		}
	}
	slices.SortFunc(out, func(a, b domain.ProjectCompletionClaim) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out
}

func projectAcceptsCompletionClaim(status domain.ProjectStatus) bool {
	return status == domain.ProjectStatusInProgress
}

func validCompletionDecision(status domain.CompletionClaimStatus) bool {
	return status == domain.CompletionClaimStatusAccepted || status == domain.CompletionClaimStatusRejected
}
