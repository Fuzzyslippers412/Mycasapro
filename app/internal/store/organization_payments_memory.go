package store

import (
	"context"
	"strings"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) GetOrganizationForContractor(_ context.Context, contractorUserID string, organizationID string) (domain.Organization, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	contractorUserID = strings.TrimSpace(contractorUserID)
	organizationID = strings.TrimSpace(organizationID)
	if !s.userBelongsToOrganizationLocked(contractorUserID, organizationID) {
		return domain.Organization{}, ErrForbidden
	}
	organization, ok := s.organizationByIDLocked(organizationID)
	if !ok {
		return domain.Organization{}, ErrOrganizationNotFound
	}
	return finalizeOrganizationPaymentState(organization), nil
}

func (s *MemoryStore) UpdateOrganizationPaymentAccount(_ context.Context, input UpdateOrganizationPaymentAccountInput) (domain.Organization, error) {
	if !validateOrganizationPaymentAccountInput(input) {
		return domain.Organization{}, ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.userBelongsToOrganizationLocked(strings.TrimSpace(input.ContractorUserID), strings.TrimSpace(input.OrganizationID)) {
		return domain.Organization{}, ErrForbidden
	}
	for index := range s.organizations {
		organization := &s.organizations[index]
		if organization.ID != strings.TrimSpace(input.OrganizationID) {
			continue
		}
		provider := strings.TrimSpace(input.Provider)
		accountID := strings.TrimSpace(input.ProviderAccountID)
		if organization.PaymentAccountID != "" && (organization.PaymentProvider != provider || organization.PaymentAccountID != accountID) {
			return domain.Organization{}, ErrPaymentAccountConflict
		}
		updatedAt := input.Now.UTC()
		organization.PaymentProvider = provider
		organization.PaymentAccountID = accountID
		organization.PaymentDetailsSubmitted = input.DetailsSubmitted
		organization.PaymentChargesEnabled = input.ChargesEnabled
		organization.PaymentPayoutsEnabled = input.PayoutsEnabled
		organization.PaymentAccountUpdatedAt = &updatedAt
		return finalizeOrganizationPaymentState(*organization), nil
	}
	return domain.Organization{}, ErrOrganizationNotFound
}
