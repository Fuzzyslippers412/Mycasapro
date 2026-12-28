package store

import (
	"context"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) CreateGuestProjectMessage(_ context.Context, input CreateGuestProjectMessageInput) (domain.ProjectMessage, error) {
	input.TokenHash = strings.TrimSpace(input.TokenHash)
	input.Body = strings.TrimSpace(input.Body)
	if input.TokenHash == "" || input.Body == "" || len(input.Body) > 5000 {
		return domain.ProjectMessage{}, ErrInvalidInput
	}
	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	stored, err := s.activeInviteByHashLocked(input.TokenHash, now)
	if err != nil {
		return domain.ProjectMessage{}, err
	}
	var selected *domain.GuestEstimate
	for index := range s.guestEstimates {
		estimate := &s.guestEstimates[index]
		if estimate.InviteID == stored.Invite.ID && estimate.Status == domain.GuestEstimateStatusApproved && estimate.AwardedProjectID != "" {
			selected = estimate
			break
		}
	}
	if selected == nil {
		return domain.ProjectMessage{}, ErrProjectNotFound
	}
	if _, found := s.projectByIDLocked(selected.AwardedProjectID); !found {
		return domain.ProjectMessage{}, ErrProjectNotFound
	}
	authorLabel := strings.TrimSpace(selected.BusinessName)
	if authorLabel == "" {
		authorLabel = strings.TrimSpace(selected.ContractorName)
	}
	message := domain.ProjectMessage{
		ID: newID("msg"), ProjectID: selected.AwardedProjectID, AuthorLabel: authorLabel,
		AuthorRole: domain.RoleContractor, Visibility: domain.MessageVisibilityShared,
		Body: input.Body, CreatedAt: now,
	}
	s.messages = append(s.messages, message)
	return message, nil
}
