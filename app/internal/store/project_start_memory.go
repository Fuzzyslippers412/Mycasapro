package store

import (
	"context"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) StartProjectWork(_ context.Context, input StartProjectWorkInput) (domain.Project, error) {
	input.ContractorUserID = strings.TrimSpace(input.ContractorUserID)
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	if input.ContractorUserID == "" || input.ProjectID == "" {
		return domain.Project{}, ErrInvalidInput
	}
	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.projects {
		project := &s.projects[index]
		if project.ID != input.ProjectID {
			continue
		}
		if !s.userBelongsToOrganizationLocked(input.ContractorUserID, project.ContractorOrgID) {
			return domain.Project{}, ErrForbidden
		}
		return startProjectWork(project, s.hasApprovedEstimateLocked(project.ID), now)
	}
	return domain.Project{}, ErrProjectNotFound
}

func (s *MemoryStore) StartGuestProjectWork(_ context.Context, input StartGuestProjectWorkInput) (domain.Project, error) {
	input.TokenHash = strings.TrimSpace(input.TokenHash)
	if input.TokenHash == "" {
		return domain.Project{}, ErrInvalidInput
	}
	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	stored, err := s.activeInviteByHashLocked(input.TokenHash, now)
	if err != nil {
		return domain.Project{}, err
	}
	for _, estimate := range s.guestEstimates {
		if estimate.InviteID != stored.Invite.ID || estimate.Status != domain.GuestEstimateStatusApproved || estimate.AwardedProjectID == "" {
			continue
		}
		for index := range s.projects {
			if s.projects[index].ID == estimate.AwardedProjectID {
				return startProjectWork(&s.projects[index], s.hasApprovedEstimateLocked(s.projects[index].ID), now)
			}
		}
		break
	}
	return domain.Project{}, ErrProjectUnavailable
}

func startProjectWork(project *domain.Project, hasApprovedEstimate bool, now time.Time) (domain.Project, error) {
	if project.Status == domain.ProjectStatusInProgress {
		if project.StartedAt == nil {
			startedAt := now.UTC()
			project.StartedAt = &startedAt
		}
		return *project, nil
	}
	if !hasApprovedEstimate || !projectCanStartWork(project.Status) {
		return domain.Project{}, ErrProjectUnavailable
	}
	project.Status = domain.ProjectStatusInProgress
	if project.StartedAt == nil {
		startedAt := now.UTC()
		project.StartedAt = &startedAt
	}
	return *project, nil
}
