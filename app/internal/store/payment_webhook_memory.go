package store

import (
	"context"
	"strings"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) ApplyProviderPayment(_ context.Context, input ApplyProviderPaymentInput) (ApplyProviderPaymentResult, error) {
	if !validProviderWebhookEnvelope(input) {
		return ApplyProviderPaymentResult{}, ErrInvalidInput
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.paymentEvents[input.ProviderEventID]; exists {
		return ApplyProviderPaymentResult{Duplicate: true}, nil
	}
	s.paymentEvents[input.ProviderEventID] = "received"
	reject := func() (ApplyProviderPaymentResult, error) {
		s.paymentEvents[input.ProviderEventID] = "rejected"
		return ApplyProviderPaymentResult{Rejected: true}, nil
	}
	if !validProviderPaymentDetails(input) {
		return reject()
	}
	for _, invoice := range s.invoices {
		for _, recorded := range invoice.Payments {
			if recorded.ProviderPaymentID == input.ProviderPaymentID {
				return reject()
			}
		}
	}
	attemptIndex := -1
	for index, attempt := range s.paymentAttempts {
		if attempt.ID == input.AttemptID {
			attemptIndex = index
			break
		}
	}
	if attemptIndex < 0 {
		return reject()
	}
	attempt := &s.paymentAttempts[attemptIndex]
	if attempt.Status != domain.PaymentAttemptPending || attempt.Provider != input.Provider ||
		attempt.InvoiceID != input.InvoiceID || attempt.ProjectID != input.ProjectID ||
		attempt.HomeownerUserID != input.HomeownerUserID || attempt.AmountCents != input.AmountCents ||
		attempt.Currency != strings.ToLower(strings.TrimSpace(input.Currency)) {
		return reject()
	}
	invoiceIndex := -1
	for index, invoice := range s.invoices {
		if invoice.ID == input.InvoiceID && invoice.ProjectID == input.ProjectID {
			invoiceIndex = index
			break
		}
	}
	if invoiceIndex < 0 {
		return reject()
	}
	invoice := &s.invoices[invoiceIndex]
	if invoice.OutstandingAmountCents != input.AmountCents || invoice.Status == domain.InvoiceStatusPaid {
		return reject()
	}
	paidAt := input.OccurredAt.UTC()
	payment := domain.Payment{
		ID: newID("pay"), InvoiceID: invoice.ID, PayerUserID: input.HomeownerUserID,
		AmountCents: input.AmountCents, Source: input.Provider, Method: "card",
		ProviderPaymentID: input.ProviderPaymentID, Note: "Online payment confirmed by provider.",
		PaidAt: paidAt, CreatedAt: input.Now.UTC(),
	}
	invoice.AmountPaidCents += input.AmountCents
	invoice.OutstandingAmountCents = invoice.AmountCents - invoice.AmountPaidCents
	invoice.Status = domain.InvoiceStatusPaid
	invoice.PaidAt = &paidAt
	invoice.UpdatedAt = input.Now.UTC()
	invoice.Payments = append(invoice.Payments, payment)
	attempt.Status = domain.PaymentAttemptSucceeded
	attempt.ProviderPaymentID = input.ProviderPaymentID
	attempt.UpdatedAt = input.Now.UTC()
	s.paymentEvents[input.ProviderEventID] = "processed"
	resultInvoice := *invoice
	return ApplyProviderPaymentResult{Invoice: &resultInvoice}, nil
}

func validProviderWebhookEnvelope(input ApplyProviderPaymentInput) bool {
	return strings.TrimSpace(input.Provider) == "stripe" && strings.TrimSpace(input.ProviderEventID) != "" &&
		strings.TrimSpace(input.EventType) != "" && len(strings.TrimSpace(input.PayloadSHA256)) == 64 &&
		!input.OccurredAt.IsZero() && !input.Now.IsZero()
}

func validProviderPaymentDetails(input ApplyProviderPaymentInput) bool {
	return strings.TrimSpace(input.AttemptID) != "" && strings.TrimSpace(input.InvoiceID) != "" &&
		strings.TrimSpace(input.ProjectID) != "" && strings.TrimSpace(input.HomeownerUserID) != "" &&
		strings.TrimSpace(input.ProviderPaymentID) != "" && input.AmountCents > 0 &&
		len(strings.TrimSpace(input.Currency)) == 3
}
