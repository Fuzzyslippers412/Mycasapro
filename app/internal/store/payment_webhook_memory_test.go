package store

import (
	"context"
	"testing"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func seededProviderPaymentStore(now time.Time) *MemoryStore {
	repo := NewMemoryStore()
	repo.invoices = append(repo.invoices, domain.Invoice{
		ID: "inv-webhook", ProjectID: "proj-webhook", ContractorOrgID: "org-webhook",
		Summary: "Install seven locks", AmountCents: 12500, OutstandingAmountCents: 12500,
		Status: domain.InvoiceStatusSent, CreatedAt: now, UpdatedAt: now, IssuedAt: now,
	})
	repo.paymentAttempts = append(repo.paymentAttempts, domain.PaymentAttempt{
		ID: "pat-webhook", InvoiceID: "inv-webhook", ProjectID: "proj-webhook",
		HomeownerUserID: "homeowner-webhook", ContractorOrgID: "org-webhook",
		Provider: "stripe", AmountCents: 12500, Currency: "usd", Status: domain.PaymentAttemptPending,
		CreatedAt: now, UpdatedAt: now,
	})
	return repo
}

func providerPaymentInput(now time.Time) ApplyProviderPaymentInput {
	return ApplyProviderPaymentInput{
		Provider: "stripe", ProviderEventID: "evt-webhook", EventType: "payment_intent.succeeded",
		PayloadSHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		AttemptID:     "pat-webhook", InvoiceID: "inv-webhook", ProjectID: "proj-webhook",
		HomeownerUserID: "homeowner-webhook", ProviderPaymentID: "pi-webhook",
		AmountCents: 12500, Currency: "usd", OccurredAt: now.Add(time.Minute), Now: now.Add(2 * time.Minute),
	}
}

func TestMemoryStoreApplyProviderPaymentIsExactAndIdempotent(t *testing.T) {
	now := time.Date(2026, time.September, 20, 12, 0, 0, 0, time.UTC)
	repo := seededProviderPaymentStore(now)
	input := providerPaymentInput(now)

	result, err := repo.ApplyProviderPayment(context.Background(), input)
	if err != nil {
		t.Fatalf("apply provider payment: %v", err)
	}
	if result.Invoice == nil || result.Invoice.Status != domain.InvoiceStatusPaid || result.Invoice.OutstandingAmountCents != 0 {
		t.Fatalf("invoice not settled: %+v", result)
	}
	if len(result.Invoice.Payments) != 1 || result.Invoice.Payments[0].Source != "stripe" || result.Invoice.Payments[0].ProviderPaymentID != "pi-webhook" {
		t.Fatalf("provider receipt not recorded: %+v", result.Invoice.Payments)
	}

	replay, err := repo.ApplyProviderPayment(context.Background(), input)
	if err != nil || !replay.Duplicate {
		t.Fatalf("event replay should be idempotent: result=%+v err=%v", replay, err)
	}
	input.ProviderEventID = "evt-webhook-second"
	secondEvent, err := repo.ApplyProviderPayment(context.Background(), input)
	if err != nil || !secondEvent.Rejected {
		t.Fatalf("provider payment replay under another event must be rejected: result=%+v err=%v", secondEvent, err)
	}
	if len(repo.invoices[0].Payments) != 1 {
		t.Fatalf("duplicate provider payment was recorded: %+v", repo.invoices[0].Payments)
	}
}

func TestMemoryStoreRejectsProviderPaymentMismatchWithoutChangingInvoice(t *testing.T) {
	now := time.Date(2026, time.September, 20, 12, 0, 0, 0, time.UTC)
	repo := seededProviderPaymentStore(now)
	input := providerPaymentInput(now)
	input.AmountCents = 12499

	result, err := repo.ApplyProviderPayment(context.Background(), input)
	if err != nil || !result.Rejected {
		t.Fatalf("mismatched payment should be rejected: result=%+v err=%v", result, err)
	}
	if repo.invoices[0].Status != domain.InvoiceStatusSent || repo.invoices[0].OutstandingAmountCents != 12500 || len(repo.invoices[0].Payments) != 0 {
		t.Fatalf("rejected payment changed invoice: %+v", repo.invoices[0])
	}
	if repo.paymentAttempts[0].Status != domain.PaymentAttemptPending {
		t.Fatalf("rejected payment changed attempt: %+v", repo.paymentAttempts[0])
	}
}
