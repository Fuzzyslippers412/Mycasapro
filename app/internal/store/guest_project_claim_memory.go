package store

import (
	"context"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

type memoryClaimConfirmation struct {
	InviteID         string
	ContractorUserID string
	TokenHash        string
	ExpiresAt        time.Time
	UsedAt           *time.Time
	CreatedAt        time.Time
}

func (s *MemoryStore) RequestGuestProjectClaim(_ context.Context, input RequestGuestProjectClaimInput) (string, error) {
	if !input.valid() {
		return "", ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	invite, err := s.activeInviteByHashLocked(input.TokenHash, input.Now)
	if err != nil {
		return "", err
	}
	estimate, _, organization, err := s.guestAwardLocked(invite.Invite.ID)
	if err != nil {
		return "", err
	}
	if s.organizationHasMembersLocked(organization.ID) {
		return "", ErrForbidden
	}
	recent := 0
	for _, confirmation := range s.claimConfirmations {
		if confirmation.InviteID == invite.Invite.ID && confirmation.CreatedAt.After(input.Now.Add(-time.Hour)) {
			recent++
		}
	}
	if recent >= maxClaimConfirmationsPerHour {
		return "", ErrInviteRateLimited
	}
	now := input.Now.UTC()
	s.claimConfirmations = append(s.claimConfirmations, memoryClaimConfirmation{
		InviteID: invite.Invite.ID, ContractorUserID: input.ContractorUserID, TokenHash: input.ConfirmationTokenHash,
		ExpiresAt: input.ExpiresAt.UTC(), CreatedAt: now,
	})
	s.emailOutbox = append(s.emailOutbox, domain.EmailNotification{
		ID: newID("mail"), Kind: "guest_claim", AggregateID: newID("gcc"), RecipientEmail: estimate.Email,
		Subject: input.EmailSubject, TextBody: input.EmailTextBody, HTMLBody: input.EmailHTMLBody,
		DeliveryStatus: domain.EmailDeliveryQueued, NextAttemptAt: now, CreatedAt: now,
	})
	return estimate.Email, nil
}

func (s *MemoryStore) ConfirmGuestProjectClaim(_ context.Context, input ConfirmGuestProjectClaimInput) (domain.GuestProjectClaim, error) {
	if !input.valid() {
		return domain.GuestProjectClaim{}, ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var confirmation *memoryClaimConfirmation
	for index := range s.claimConfirmations {
		if s.claimConfirmations[index].TokenHash == input.ConfirmationTokenHash {
			confirmation = &s.claimConfirmations[index]
			break
		}
	}
	if confirmation == nil || confirmation.ContractorUserID != input.ContractorUserID {
		return domain.GuestProjectClaim{}, ErrClaimConfirmationInvalid
	}
	_, project, organization, err := s.guestAwardLocked(confirmation.InviteID)
	if err != nil {
		return domain.GuestProjectClaim{}, err
	}
	if confirmation.UsedAt != nil {
		if s.userBelongsToOrganizationLocked(input.ContractorUserID, organization.ID) {
			return domain.GuestProjectClaim{Organization: organization, Project: project}, nil
		}
		return domain.GuestProjectClaim{}, ErrClaimConfirmationInvalid
	}
	if !confirmation.ExpiresAt.After(input.Now) {
		return domain.GuestProjectClaim{}, ErrClaimConfirmationInvalid
	}
	now := input.Now.UTC()
	var invite *domain.WorkRequestInvite
	for index := range s.invites {
		if s.invites[index].Invite.ID == confirmation.InviteID {
			invite = &s.invites[index].Invite
			break
		}
	}
	switch {
	case invite == nil:
		return domain.GuestProjectClaim{}, ErrInviteNotFound
	case invite.RevokedAt != nil:
		return domain.GuestProjectClaim{}, ErrInviteRevoked
	case !invite.ExpiresAt.After(now):
		return domain.GuestProjectClaim{}, ErrInviteExpired
	}
	if s.organizationHasMembersLocked(organization.ID) {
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
		OrganizationID: organization.ID, UserID: input.ContractorUserID, Role: string(domain.RoleContractorAdmin), CreatedAt: now,
	})
	confirmation.UsedAt = &now
	invite.RevokedAt = &now
	return domain.GuestProjectClaim{Organization: organization, Project: project}, nil
}

func (s *MemoryStore) guestAwardLocked(inviteID string) (domain.GuestEstimate, domain.Project, domain.Organization, error) {
	for _, estimate := range s.guestEstimates {
		if estimate.InviteID != inviteID || estimate.Status != domain.GuestEstimateStatusApproved || estimate.AwardedProjectID == "" {
			continue
		}
		project, found := s.projectByIDLocked(estimate.AwardedProjectID)
		if !found {
			return domain.GuestEstimate{}, domain.Project{}, domain.Organization{}, ErrProjectNotFound
		}
		organization, found := s.organizationByIDLocked(project.ContractorOrgID)
		if !found {
			return domain.GuestEstimate{}, domain.Project{}, domain.Organization{}, ErrProjectNotFound
		}
		return estimate, project, organization, nil
	}
	return domain.GuestEstimate{}, domain.Project{}, domain.Organization{}, ErrEstimateUnavailable
}

func (s *MemoryStore) organizationHasMembersLocked(organizationID string) bool {
	for _, membership := range s.memberships {
		if membership.OrganizationID == organizationID {
			return true
		}
	}
	return false
}
