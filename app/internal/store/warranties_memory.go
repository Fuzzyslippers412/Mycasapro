package store

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) CreateProjectWarranty(_ context.Context, input CreateProjectWarrantyInput) (domain.ProjectWarranty, error) {
	input.ContractorUserID = strings.TrimSpace(input.ContractorUserID)
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	title, terms, startsAt, expiresAt, now, ok := normalizeWarranty(input.Title, input.Terms, input.StartsAt, input.ExpiresAt, input.Now)
	if input.ContractorUserID == "" || input.ProjectID == "" || !ok {
		return domain.ProjectWarranty{}, ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	project, found := s.projectByIDLocked(input.ProjectID)
	if !found {
		return domain.ProjectWarranty{}, ErrProjectNotFound
	}
	if !s.userBelongsToOrganizationLocked(input.ContractorUserID, project.ContractorOrgID) {
		return domain.ProjectWarranty{}, ErrForbidden
	}
	return s.createProjectWarrantyLocked(project, title, terms, startsAt, expiresAt, now)
}

func (s *MemoryStore) CreateGuestProjectWarranty(_ context.Context, input CreateGuestProjectWarrantyInput) (domain.ProjectWarranty, error) {
	input.TokenHash = strings.TrimSpace(input.TokenHash)
	title, terms, startsAt, expiresAt, now, ok := normalizeWarranty(input.Title, input.Terms, input.StartsAt, input.ExpiresAt, input.Now)
	if input.TokenHash == "" || !ok {
		return domain.ProjectWarranty{}, ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	stored, err := s.activeInviteByHashLocked(input.TokenHash, now)
	if err != nil {
		return domain.ProjectWarranty{}, err
	}
	for _, estimate := range s.guestEstimates {
		if estimate.InviteID != stored.Invite.ID || estimate.Status != domain.GuestEstimateStatusApproved || estimate.AwardedProjectID == "" {
			continue
		}
		project, found := s.projectByIDLocked(estimate.AwardedProjectID)
		if !found {
			return domain.ProjectWarranty{}, ErrProjectNotFound
		}
		return s.createProjectWarrantyLocked(project, title, terms, startsAt, expiresAt, now)
	}
	return domain.ProjectWarranty{}, ErrWarrantyUnavailable
}

func (s *MemoryStore) ListProjectWarranties(_ context.Context, projectID string) ([]domain.ProjectWarranty, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.listProjectWarrantiesLocked(strings.TrimSpace(projectID)), nil
}

func (s *MemoryStore) createProjectWarrantyLocked(project domain.Project, title, terms string, startsAt time.Time, expiresAt *time.Time, now time.Time) (domain.ProjectWarranty, error) {
	if project.Status != domain.ProjectStatusCompleted {
		return domain.ProjectWarranty{}, ErrWarrantyUnavailable
	}
	warranty := domain.ProjectWarranty{
		ID: newID("war"), ProjectID: project.ID, ContractorOrgID: project.ContractorOrgID,
		Title: title, Terms: terms, StartsAt: startsAt, ExpiresAt: expiresAt, CreatedAt: now,
	}
	s.warranties = append(s.warranties, warranty)
	return warranty, nil
}

func (s *MemoryStore) listProjectWarrantiesLocked(projectID string) []domain.ProjectWarranty {
	out := make([]domain.ProjectWarranty, 0)
	for _, warranty := range s.warranties {
		if warranty.ProjectID == projectID {
			out = append(out, warranty)
		}
	}
	slices.SortFunc(out, func(a, b domain.ProjectWarranty) int {
		if compare := b.StartsAt.Compare(a.StartsAt); compare != 0 {
			return compare
		}
		return b.CreatedAt.Compare(a.CreatedAt)
	})
	return out
}

func normalizeWarranty(rawTitle, rawTerms string, rawStartsAt time.Time, rawExpiresAt *time.Time, rawNow time.Time) (string, string, time.Time, *time.Time, time.Time, bool) {
	title := strings.TrimSpace(rawTitle)
	terms := strings.TrimSpace(rawTerms)
	now := normalizedStoreTime(rawNow)
	startsAt := rawStartsAt.UTC()
	if startsAt.IsZero() {
		startsAt = now
	}
	var expiresAt *time.Time
	if rawExpiresAt != nil {
		value := rawExpiresAt.UTC()
		if value.IsZero() || !value.After(startsAt) {
			return "", "", time.Time{}, nil, time.Time{}, false
		}
		expiresAt = &value
	}
	if title == "" || terms == "" || len([]rune(title)) > 300 || len([]rune(terms)) > 5000 {
		return "", "", time.Time{}, nil, time.Time{}, false
	}
	return title, terms, startsAt, expiresAt, now, true
}
