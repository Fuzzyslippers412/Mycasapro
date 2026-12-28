package store

import (
	"context"
	"strings"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) PrepareInvoiceCheckout(_ context.Context, input PrepareInvoiceCheckoutInput) (InvoiceCheckoutPreparation, error) {
	if strings.TrimSpace(input.HomeownerUserID) == "" || strings.TrimSpace(input.ProjectID) == "" ||
		strings.TrimSpace(input.InvoiceID) == "" || strings.TrimSpace(input.Provider) != "stripe" ||
		len(strings.TrimSpace(input.Currency)) != 3 || input.Now.IsZero() {
		return InvoiceCheckoutPreparation{}, ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	project, ok := s.projectByIDLocked(strings.TrimSpace(input.ProjectID))
	if !ok {
		return InvoiceCheckoutPreparation{}, ErrProjectNotFound
	}
	property, ok := s.propertyByIDLocked(project.PropertyID)
	if !ok || property.HomeownerUserID != strings.TrimSpace(input.HomeownerUserID) {
		return InvoiceCheckoutPreparation{}, ErrForbidden
	}
	var invoice domain.Invoice
	foundInvoice := false
	for _, candidate := range s.invoices {
		if candidate.ID == strings.TrimSpace(input.InvoiceID) && candidate.ProjectID == project.ID {
			invoice = candidate
			foundInvoice = true
			break
		}
	}
	if !foundInvoice {
		return InvoiceCheckoutPreparation{}, ErrInvoiceNotFound
	}
	if invoice.OutstandingAmountCents <= 0 || invoice.Status == domain.InvoiceStatusPaid {
		return InvoiceCheckoutPreparation{}, ErrInvoiceUnavailable
	}
	organization, ok := s.organizationByIDLocked(project.ContractorOrgID)
	organization = finalizeOrganizationPaymentState(organization)
	if !ok || !organization.PaymentReady {
		return InvoiceCheckoutPreparation{}, ErrPaymentAccountUnavailable
	}
	provider := strings.TrimSpace(input.Provider)
	currency := strings.ToLower(strings.TrimSpace(input.Currency))
	for index := range s.paymentAttempts {
		attempt := &s.paymentAttempts[index]
		if attempt.InvoiceID == invoice.ID && attempt.Provider == provider && attempt.Status == domain.PaymentAttemptPending {
			if attempt.CheckoutExpiresAt != nil && !attempt.CheckoutExpiresAt.After(input.Now) {
				attempt.Status = domain.PaymentAttemptCanceled
				attempt.UpdatedAt = input.Now.UTC()
				break
			}
			if attempt.AmountCents != invoice.OutstandingAmountCents || attempt.Currency != currency {
				return InvoiceCheckoutPreparation{}, ErrPaymentCheckoutUnavailable
			}
			return InvoiceCheckoutPreparation{Attempt: *attempt, Invoice: invoice, Organization: organization}, nil
		}
	}
	now := input.Now.UTC()
	attempt := domain.PaymentAttempt{
		ID: newID("pat"), InvoiceID: invoice.ID, ProjectID: project.ID,
		HomeownerUserID: property.HomeownerUserID, ContractorOrgID: project.ContractorOrgID,
		Provider: provider, AmountCents: invoice.OutstandingAmountCents, Currency: currency,
		Status: domain.PaymentAttemptPending, CreatedAt: now, UpdatedAt: now,
	}
	s.paymentAttempts = append(s.paymentAttempts, attempt)
	return InvoiceCheckoutPreparation{Attempt: attempt, Invoice: invoice, Organization: organization}, nil
}

func (s *MemoryStore) AttachInvoiceCheckoutSession(_ context.Context, input AttachInvoiceCheckoutSessionInput) (domain.PaymentAttempt, error) {
	if strings.TrimSpace(input.AttemptID) == "" || strings.TrimSpace(input.ProviderSessionID) == "" ||
		strings.TrimSpace(input.CheckoutURL) == "" || input.ExpiresAt.IsZero() || input.Now.IsZero() {
		return domain.PaymentAttempt{}, ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for index := range s.paymentAttempts {
		attempt := &s.paymentAttempts[index]
		if attempt.ID != strings.TrimSpace(input.AttemptID) {
			continue
		}
		if attempt.Status != domain.PaymentAttemptPending {
			return domain.PaymentAttempt{}, ErrPaymentCheckoutUnavailable
		}
		if attempt.ProviderSessionID != "" && attempt.ProviderSessionID != strings.TrimSpace(input.ProviderSessionID) {
			return domain.PaymentAttempt{}, ErrPaymentCheckoutUnavailable
		}
		expiresAt := input.ExpiresAt.UTC()
		attempt.ProviderSessionID = strings.TrimSpace(input.ProviderSessionID)
		attempt.CheckoutURL = strings.TrimSpace(input.CheckoutURL)
		attempt.CheckoutExpiresAt = &expiresAt
		attempt.UpdatedAt = input.Now.UTC()
		return *attempt, nil
	}
	return domain.PaymentAttempt{}, ErrPaymentCheckoutUnavailable
}
