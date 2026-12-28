package store

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) CreateChangeOrder(_ context.Context, input CreateChangeOrderInput) (domain.ChangeOrder, error) {
	input.ContractorUserID = strings.TrimSpace(input.ContractorUserID)
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	summary, reason, items, total, ok := normalizeChangeOrder(input.Summary, input.Reason, input.LineItems)
	if input.ContractorUserID == "" || input.ProjectID == "" || !ok {
		return domain.ChangeOrder{}, ErrInvalidInput
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	project, found := s.projectByIDLocked(input.ProjectID)
	if !found {
		return domain.ChangeOrder{}, ErrProjectNotFound
	}
	if !s.userBelongsToOrganizationLocked(input.ContractorUserID, project.ContractorOrgID) {
		return domain.ChangeOrder{}, ErrForbidden
	}
	return s.createChangeOrderLocked(project, summary, reason, items, total, normalizedStoreTime(input.Now))
}

func (s *MemoryStore) CreateGuestChangeOrder(_ context.Context, input CreateGuestChangeOrderInput) (domain.ChangeOrder, error) {
	input.TokenHash = strings.TrimSpace(input.TokenHash)
	summary, reason, items, total, ok := normalizeChangeOrder(input.Summary, input.Reason, input.LineItems)
	if input.TokenHash == "" || !ok {
		return domain.ChangeOrder{}, ErrInvalidInput
	}
	now := normalizedStoreTime(input.Now)

	s.mu.Lock()
	defer s.mu.Unlock()
	stored, err := s.activeInviteByHashLocked(input.TokenHash, now)
	if err != nil {
		return domain.ChangeOrder{}, err
	}
	for _, estimate := range s.guestEstimates {
		if estimate.InviteID != stored.Invite.ID || estimate.Status != domain.GuestEstimateStatusApproved || estimate.AwardedProjectID == "" {
			continue
		}
		project, found := s.projectByIDLocked(estimate.AwardedProjectID)
		if !found {
			return domain.ChangeOrder{}, ErrProjectNotFound
		}
		return s.createChangeOrderLocked(project, summary, reason, items, total, now)
	}
	return domain.ChangeOrder{}, ErrProjectUnavailable
}

func (s *MemoryStore) DecideChangeOrder(_ context.Context, input DecideChangeOrderInput) (domain.ChangeOrder, error) {
	input.HomeownerUserID = strings.TrimSpace(input.HomeownerUserID)
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.ChangeOrderID = strings.TrimSpace(input.ChangeOrderID)
	input.DecisionNote = strings.TrimSpace(input.DecisionNote)
	if input.HomeownerUserID == "" || input.ProjectID == "" || input.ChangeOrderID == "" ||
		!validChangeOrderDecision(input.Decision, input.DecisionNote) {
		return domain.ChangeOrder{}, ErrInvalidInput
	}
	now := normalizedStoreTime(input.Now)

	s.mu.Lock()
	defer s.mu.Unlock()
	project, found := s.projectByIDLocked(input.ProjectID)
	if !found {
		return domain.ChangeOrder{}, ErrProjectNotFound
	}
	property, found := s.propertyByIDLocked(project.PropertyID)
	if !found || property.HomeownerUserID != input.HomeownerUserID {
		return domain.ChangeOrder{}, ErrProjectNotFound
	}
	for index := range s.changeOrders {
		changeOrder := &s.changeOrders[index]
		if changeOrder.ID != input.ChangeOrderID || changeOrder.ProjectID != input.ProjectID {
			continue
		}
		if changeOrder.Status != domain.ChangeOrderStatusProposed {
			return domain.ChangeOrder{}, ErrChangeOrderUnavailable
		}
		changeOrder.Status = input.Decision
		changeOrder.DecisionNote = input.DecisionNote
		changeOrder.UpdatedAt = now
		changeOrder.DecidedAt = &now
		return *changeOrder, nil
	}
	return domain.ChangeOrder{}, ErrChangeOrderNotFound
}

func (s *MemoryStore) ListChangeOrdersForProject(_ context.Context, projectID string) ([]domain.ChangeOrder, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.listChangeOrdersForProjectLocked(strings.TrimSpace(projectID)), nil
}

func (s *MemoryStore) createChangeOrderLocked(project domain.Project, summary, reason string, items []ChangeOrderLineItemInput, total int64, now time.Time) (domain.ChangeOrder, error) {
	if !projectAcceptsChangeOrder(project.Status) {
		return domain.ChangeOrder{}, ErrChangeOrderUnavailable
	}
	for _, existing := range s.changeOrders {
		if existing.ProjectID == project.ID && existing.Status == domain.ChangeOrderStatusProposed {
			return domain.ChangeOrder{}, ErrChangeOrderUnavailable
		}
	}
	changeOrder := domain.ChangeOrder{
		ID: newID("chg"), ProjectID: project.ID, ContractorOrgID: project.ContractorOrgID,
		Summary: summary, Reason: reason, TotalDeltaCents: total, Status: domain.ChangeOrderStatusProposed,
		LineItems: make([]domain.ChangeOrderLineItem, 0, len(items)), CreatedAt: now, UpdatedAt: now,
	}
	for position, item := range items {
		changeOrder.LineItems = append(changeOrder.LineItems, domain.ChangeOrderLineItem{
			ID: newID("cli"), ChangeOrderID: changeOrder.ID, Label: item.Label,
			AmountCents: item.AmountCents, Position: position,
		})
	}
	s.changeOrders = append(s.changeOrders, changeOrder)
	return changeOrder, nil
}

func (s *MemoryStore) listChangeOrdersForProjectLocked(projectID string) []domain.ChangeOrder {
	out := make([]domain.ChangeOrder, 0)
	for _, changeOrder := range s.changeOrders {
		if changeOrder.ProjectID == projectID {
			out = append(out, changeOrder)
		}
	}
	slices.SortFunc(out, func(a, b domain.ChangeOrder) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out
}

func (s *MemoryStore) projectHasPendingChangeOrderLocked(projectID string) bool {
	for _, changeOrder := range s.changeOrders {
		if changeOrder.ProjectID == projectID && changeOrder.Status == domain.ChangeOrderStatusProposed {
			return true
		}
	}
	return false
}

func normalizeChangeOrder(summary, reason string, rawItems []ChangeOrderLineItemInput) (string, string, []ChangeOrderLineItemInput, int64, bool) {
	summary = strings.TrimSpace(summary)
	reason = strings.TrimSpace(reason)
	if summary == "" || reason == "" || len([]rune(summary)) > 300 || len([]rune(reason)) > 5000 || len(rawItems) == 0 || len(rawItems) > 100 {
		return "", "", nil, 0, false
	}
	items := make([]ChangeOrderLineItemInput, 0, len(rawItems))
	var total int64
	for _, raw := range rawItems {
		label := strings.TrimSpace(raw.Label)
		if label == "" || len([]rune(label)) > 300 || raw.AmountCents <= 0 || total > (1<<63-1)-raw.AmountCents {
			return "", "", nil, 0, false
		}
		total += raw.AmountCents
		items = append(items, ChangeOrderLineItemInput{Label: label, AmountCents: raw.AmountCents})
	}
	return summary, reason, items, total, true
}

func projectAcceptsChangeOrder(status domain.ProjectStatus) bool {
	return status == domain.ProjectStatusApproved || status == domain.ProjectStatusScheduled ||
		status == domain.ProjectStatusInProgress || status == domain.ProjectStatusBlocked
}

func validChangeOrderDecision(decision domain.ChangeOrderStatus, note string) bool {
	if len([]rune(note)) > 5000 {
		return false
	}
	if decision == domain.ChangeOrderStatusRejected {
		return strings.TrimSpace(note) != ""
	}
	return decision == domain.ChangeOrderStatusApproved
}
