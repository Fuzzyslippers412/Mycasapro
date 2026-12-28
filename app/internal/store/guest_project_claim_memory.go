package store

import (
	"context"
	"strings"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) ClaimGuestProject(_ context.Context, input ClaimGuestProjectInput) (domain.GuestProjectClaim, error) {
	contractorUserID := strings.TrimSpace(input.ContractorUserID)
	tokenHash := strings.TrimSpace(input.TokenHash)
	if contractorUserID == "" || tokenHash == "" || input.Now.IsZero() {
		return domain.GuestProjectClaim{}, ErrInvalidInput
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	invite, err := s.activeInviteByHashLocked(tokenHash, input.Now)
	if err != nil {
		return domain.GuestProjectClaim{}, err
	}

	var estimate domain.GuestEstimate
	foundEstimate := false
	for _, candidate := range s.guestEstimates {
		if candidate.InviteID == invite.Invite.ID && candidate.Status == domain.GuestEstimateStatusApproved && candidate.AwardedProjectID != "" {
			estimate = candidate
			foundEstimate = true
			break
		}
	}
	if !foundEstimate {
		return domain.GuestProjectClaim{}, ErrEstimateUnavailable
	}

	project, foundProject := s.projectByIDLocked(estimate.AwardedProjectID)
	if !foundProject || project.ContractorOrgID == "" {
		return domain.GuestProjectClaim{}, ErrProjectNotFound
	}
	organization, foundOrganization := s.organizationByIDLocked(project.ContractorOrgID)
	if !foundOrganization {
		return domain.GuestProjectClaim{}, ErrOrganizationNotFound
	}
	for _, membership := range s.memberships {
		if membership.OrganizationID != organization.ID {
			continue
		}
		if membership.UserID == contractorUserID {
			return domain.GuestProjectClaim{Organization: organization, Project: project}, nil
		}
		return domain.GuestProjectClaim{}, ErrForbidden
	}

	for index := range s.organizations {
		if s.organizations[index].ID == organization.ID {
			s.organizations[index].Kind = "contractor"
			organization = s.organizations[index]
			break
		}
	}
	s.memberships = append(s.memberships, organizationMembership{
		OrganizationID: organization.ID,
		UserID:         contractorUserID,
		Role:           string(domain.RoleContractorAdmin),
		CreatedAt:      input.Now.UTC(),
	})
	return domain.GuestProjectClaim{Organization: organization, Project: project}, nil
}
