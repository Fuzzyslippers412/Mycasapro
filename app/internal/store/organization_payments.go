package store

import (
	"strings"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func finalizeOrganizationPaymentState(organization domain.Organization) domain.Organization {
	organization.PaymentReady = organization.PaymentProvider != "" &&
		organization.PaymentAccountID != "" &&
		organization.PaymentDetailsSubmitted &&
		organization.PaymentChargesEnabled &&
		organization.PaymentPayoutsEnabled
	return organization
}

func validateOrganizationPaymentAccountInput(input UpdateOrganizationPaymentAccountInput) bool {
	return strings.TrimSpace(input.ContractorUserID) != "" &&
		strings.TrimSpace(input.OrganizationID) != "" &&
		strings.TrimSpace(input.Provider) == "stripe" &&
		strings.TrimSpace(input.ProviderAccountID) != "" &&
		!input.Now.IsZero()
}
