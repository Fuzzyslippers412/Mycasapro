package store

import (
	"context"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) DecideGuestEstimate(_ context.Context, input DecideGuestEstimateInput) (domain.GuestEstimateDecision, error) {
	homeownerUserID := strings.TrimSpace(input.HomeownerUserID)
	workRequestID := strings.TrimSpace(input.WorkRequestID)
	estimateID := strings.TrimSpace(input.GuestEstimateID)
	note := strings.TrimSpace(input.DecisionNote)
	if homeownerUserID == "" || workRequestID == "" || estimateID == "" || len(note) > 1000 ||
		(input.Decision != domain.GuestEstimateStatusApproved && input.Decision != domain.GuestEstimateStatusRejected) {
		return domain.GuestEstimateDecision{}, ErrInvalidInput
	}
	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	requestIndex := -1
	for index := range s.workRequests {
		request := s.workRequests[index]
		if request.ID == workRequestID && request.RequestedByUserID == homeownerUserID {
			requestIndex = index
			break
		}
	}
	if requestIndex < 0 {
		return domain.GuestEstimateDecision{}, ErrWorkRequestNotFound
	}

	estimateIndex := -1
	for index := range s.guestEstimates {
		if s.guestEstimates[index].ID == estimateID && s.guestEstimates[index].WorkRequestID == workRequestID {
			estimateIndex = index
			break
		}
	}
	if estimateIndex < 0 {
		return domain.GuestEstimateDecision{}, ErrEstimateNotFound
	}
	if s.guestEstimates[estimateIndex].Status != domain.GuestEstimateStatusSubmitted {
		return domain.GuestEstimateDecision{}, ErrEstimateUnavailable
	}

	if input.Decision == domain.GuestEstimateStatusRejected {
		s.guestEstimates[estimateIndex].Status = domain.GuestEstimateStatusRejected
		s.guestEstimates[estimateIndex].DecisionNote = note
		s.guestEstimates[estimateIndex].DecidedAt = &now
		pending := false
		for index := range s.guestEstimates {
			if s.guestEstimates[index].WorkRequestID == workRequestID && s.guestEstimates[index].Status == domain.GuestEstimateStatusSubmitted {
				pending = true
				break
			}
		}
		if !pending && s.workRequests[requestIndex].Status == domain.WorkRequestStatusQuoted {
			s.workRequests[requestIndex].Status = domain.WorkRequestStatusReviewing
		}
		return domain.GuestEstimateDecision{Estimate: s.guestEstimates[estimateIndex]}, nil
	}

	workRequest := s.workRequests[requestIndex]
	if !isWorkRequestAvailable(workRequest) {
		return domain.GuestEstimateDecision{}, ErrWorkRequestUnavailable
	}
	for _, project := range s.projects {
		if project.WorkRequestID == workRequest.ID {
			return domain.GuestEstimateDecision{}, ErrWorkRequestUnavailable
		}
	}

	guestEstimate := s.guestEstimates[estimateIndex]
	organizationName := strings.TrimSpace(guestEstimate.BusinessName)
	if organizationName == "" {
		organizationName = guestEstimate.ContractorName
	}
	organization := domain.Organization{
		ID: newID("org"), Name: organizationName, Kind: "external_contractor", CreatedAt: now,
	}
	project := domain.Project{
		ID: newID("proj"), PropertyID: workRequest.PropertyID, WorkRequestID: workRequest.ID,
		ContractorOrgID: organization.ID, Title: workRequest.Title, Status: domain.ProjectStatusApproved, CreatedAt: now,
	}
	lineItems := make([]domain.EstimateLineItem, 0, len(guestEstimate.LineItems))
	for _, item := range guestEstimate.LineItems {
		lineItems = append(lineItems, domain.EstimateLineItem{
			ID: newID("eli"), Label: item.Label, AmountCents: item.AmountCents, Position: item.Position,
		})
	}
	canonicalEstimate := domain.Estimate{
		ID: newID("est"), ProjectID: project.ID, ContractorOrgID: organization.ID,
		Summary: guestEstimate.Summary, Notes: guestEstimate.Notes, TotalAmountCents: guestEstimate.TotalAmountCents,
		Status: domain.EstimateStatusApproved, LineItems: lineItems, CreatedAt: guestEstimate.CreatedAt,
		UpdatedAt: now, SentAt: &guestEstimate.CreatedAt, DecidedAt: &now,
	}

	s.organizations = append(s.organizations, organization)
	s.projects = append(s.projects, project)
	s.estimates = append(s.estimates, canonicalEstimate)
	s.workRequests[requestIndex].Status = domain.WorkRequestStatusConverted
	s.workRequests[requestIndex].Visibility = domain.WorkRequestVisibilityAwarded
	s.revokeCompetingInvitesLocked(workRequest.ID, guestEstimate.InviteID, now)
	for index := range s.invites {
		if s.invites[index].Invite.ID == guestEstimate.InviteID {
			extendedExpiry := now.Add(guestProjectAccessLifetime)
			if s.invites[index].Invite.ExpiresAt.Before(extendedExpiry) {
				s.invites[index].Invite.ExpiresAt = extendedExpiry
			}
			break
		}
	}

	for index := range s.guestEstimates {
		if s.guestEstimates[index].WorkRequestID != workRequest.ID || s.guestEstimates[index].Status != domain.GuestEstimateStatusSubmitted {
			continue
		}
		s.guestEstimates[index].DecidedAt = &now
		if index == estimateIndex {
			s.guestEstimates[index].Status = domain.GuestEstimateStatusApproved
			s.guestEstimates[index].DecisionNote = note
			s.guestEstimates[index].AwardedProjectID = project.ID
		} else {
			s.guestEstimates[index].Status = domain.GuestEstimateStatusRejected
			s.guestEstimates[index].DecisionNote = "Another estimate was selected."
		}
	}
	for index := range s.interests {
		if s.interests[index].WorkRequestID == workRequest.ID && s.interests[index].Status == domain.OpportunityInterestStatusInterested {
			s.interests[index].Status = domain.OpportunityInterestStatusLost
			s.interests[index].UpdatedAt = now
		}
	}

	return domain.GuestEstimateDecision{Estimate: s.guestEstimates[estimateIndex], Project: &project}, nil
}
