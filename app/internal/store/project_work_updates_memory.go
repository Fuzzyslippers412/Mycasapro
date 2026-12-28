package store

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) CreateProjectWorkUpdate(_ context.Context, input CreateProjectWorkUpdateInput) (domain.ProjectWorkUpdate, error) {
	input.ContractorUserID = strings.TrimSpace(input.ContractorUserID)
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.Summary = strings.TrimSpace(input.Summary)
	if input.ContractorUserID == "" || input.ProjectID == "" || !validProjectWorkUpdate(input.Kind, input.Summary) {
		return domain.ProjectWorkUpdate{}, ErrInvalidInput
	}
	now := normalizedStoreTime(input.Now)

	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.projects {
		project := &s.projects[index]
		if project.ID != input.ProjectID {
			continue
		}
		if !s.userBelongsToOrganizationLocked(input.ContractorUserID, project.ContractorOrgID) {
			return domain.ProjectWorkUpdate{}, ErrForbidden
		}
		return s.createProjectWorkUpdateLocked(project, input.Kind, input.Summary, now)
	}
	return domain.ProjectWorkUpdate{}, ErrProjectNotFound
}

func (s *MemoryStore) CreateGuestProjectWorkUpdate(_ context.Context, input CreateGuestProjectWorkUpdateInput) (domain.ProjectWorkUpdate, error) {
	input.TokenHash = strings.TrimSpace(input.TokenHash)
	input.Summary = strings.TrimSpace(input.Summary)
	if input.TokenHash == "" || !validProjectWorkUpdate(input.Kind, input.Summary) {
		return domain.ProjectWorkUpdate{}, ErrInvalidInput
	}
	now := normalizedStoreTime(input.Now)

	s.mu.Lock()
	defer s.mu.Unlock()
	stored, err := s.activeInviteByHashLocked(input.TokenHash, now)
	if err != nil {
		return domain.ProjectWorkUpdate{}, err
	}
	for _, estimate := range s.guestEstimates {
		if estimate.InviteID != stored.Invite.ID || estimate.Status != domain.GuestEstimateStatusApproved || estimate.AwardedProjectID == "" {
			continue
		}
		for index := range s.projects {
			if s.projects[index].ID == estimate.AwardedProjectID {
				return s.createProjectWorkUpdateLocked(&s.projects[index], input.Kind, input.Summary, now)
			}
		}
		break
	}
	return domain.ProjectWorkUpdate{}, ErrProjectUnavailable
}

func (s *MemoryStore) ListProjectWorkUpdates(_ context.Context, projectID string) ([]domain.ProjectWorkUpdate, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.listProjectWorkUpdatesLocked(strings.TrimSpace(projectID)), nil
}

func (s *MemoryStore) createProjectWorkUpdateLocked(project *domain.Project, kind domain.ProjectWorkUpdateKind, summary string, now time.Time) (domain.ProjectWorkUpdate, error) {
	nextStatus, err := projectStatusAfterWorkUpdate(project.Status, kind)
	if err != nil {
		return domain.ProjectWorkUpdate{}, err
	}
	update := domain.ProjectWorkUpdate{
		ID: newID("wrk"), ProjectID: project.ID, ContractorOrgID: project.ContractorOrgID,
		Kind: kind, Summary: summary, CreatedAt: now,
	}
	project.Status = nextStatus
	s.workUpdates = append(s.workUpdates, update)
	return update, nil
}

func (s *MemoryStore) listProjectWorkUpdatesLocked(projectID string) []domain.ProjectWorkUpdate {
	out := make([]domain.ProjectWorkUpdate, 0)
	for _, update := range s.workUpdates {
		if update.ProjectID == projectID {
			out = append(out, update)
		}
	}
	slices.SortFunc(out, func(a, b domain.ProjectWorkUpdate) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out
}

func validProjectWorkUpdate(kind domain.ProjectWorkUpdateKind, summary string) bool {
	if strings.TrimSpace(summary) == "" || len([]rune(summary)) > 5000 {
		return false
	}
	return kind == domain.ProjectWorkUpdateProgress || kind == domain.ProjectWorkUpdateBlocked || kind == domain.ProjectWorkUpdateResumed
}

func projectStatusAfterWorkUpdate(status domain.ProjectStatus, kind domain.ProjectWorkUpdateKind) (domain.ProjectStatus, error) {
	switch kind {
	case domain.ProjectWorkUpdateProgress:
		if status != domain.ProjectStatusInProgress {
			return status, ErrProjectUnavailable
		}
		return status, nil
	case domain.ProjectWorkUpdateBlocked:
		if status != domain.ProjectStatusInProgress {
			return status, ErrProjectUnavailable
		}
		return domain.ProjectStatusBlocked, nil
	case domain.ProjectWorkUpdateResumed:
		if status != domain.ProjectStatusBlocked {
			return status, ErrProjectUnavailable
		}
		return domain.ProjectStatusInProgress, nil
	default:
		return status, ErrInvalidInput
	}
}

func normalizedStoreTime(value time.Time) time.Time {
	if value.IsZero() {
		return time.Now().UTC()
	}
	return value.UTC()
}
