package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestMemoryStorePreparesExactInvoiceCheckout(t *testing.T) {
	now := time.Date(2026, time.September, 20, 15, 0, 0, 0, time.UTC)
	repo := NewMemoryStore()
	repo.properties = append(repo.properties, domain.Property{ID: "prop-checkout", HomeownerUserID: "homeowner-checkout"})
	repo.organizations = append(repo.organizations, domain.Organization{
		ID: "org-checkout", Name: "Bodhan Home Services", PaymentProvider: "stripe", PaymentAccountID: "acct_bodhan",
		PaymentDetailsSubmitted: true, PaymentChargesEnabled: true, PaymentPayoutsEnabled: true,
	})
	repo.projects = append(repo.projects, domain.Project{ID: "proj-checkout", PropertyID: "prop-checkout", ContractorOrgID: "org-checkout"})
	repo.invoices = append(repo.invoices, domain.Invoice{
		ID: "inv-checkout", ProjectID: "proj-checkout", ContractorOrgID: "org-checkout", Summary: "Install seven locks",
		AmountCents: 30000, AmountPaidCents: 5500, OutstandingAmountCents: 24500, Status: domain.InvoiceStatusPartiallyPaid,
	})

	preparation, err := repo.PrepareInvoiceCheckout(context.Background(), PrepareInvoiceCheckoutInput{
		HomeownerUserID: "homeowner-checkout", ProjectID: "proj-checkout", InvoiceID: "inv-checkout",
		Provider: "stripe", Currency: "usd", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if preparation.Attempt.AmountCents != 24500 || preparation.Organization.PaymentAccountID != "acct_bodhan" {
		t.Fatalf("unexpected checkout preparation: %+v", preparation)
	}
	attached, err := repo.AttachInvoiceCheckoutSession(context.Background(), AttachInvoiceCheckoutSessionInput{
		AttemptID: preparation.Attempt.ID, ProviderSessionID: "cs_checkout", CheckoutURL: "https://checkout.example/pay",
		ExpiresAt: time.Now().UTC().Add(time.Hour), Now: now.Add(time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	if attached.CheckoutURL == "" || attached.ProviderSessionID != "cs_checkout" {
		t.Fatalf("checkout session was not attached: %+v", attached)
	}
	reused, err := repo.PrepareInvoiceCheckout(context.Background(), PrepareInvoiceCheckoutInput{
		HomeownerUserID: "homeowner-checkout", ProjectID: "proj-checkout", InvoiceID: "inv-checkout",
		Provider: "stripe", Currency: "usd", Now: now.Add(time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	if reused.Attempt.ID != preparation.Attempt.ID || reused.Attempt.CheckoutURL == "" {
		t.Fatalf("pending checkout was not reused: %+v", reused.Attempt)
	}
	if _, err := repo.RecordInvoicePayment(context.Background(), RecordInvoicePaymentInput{
		HomeownerUserID: "homeowner-checkout", ProjectID: "proj-checkout", InvoiceID: "inv-checkout",
		AmountCents: 1000, Method: "bank_transfer",
	}); !errors.Is(err, ErrPaymentCheckoutInProgress) {
		t.Fatalf("manual payment should not race active checkout, got %v", err)
	}
	if _, err := repo.PrepareInvoiceCheckout(context.Background(), PrepareInvoiceCheckoutInput{
		HomeownerUserID: "someone-else", ProjectID: "proj-checkout", InvoiceID: "inv-checkout",
		Provider: "stripe", Currency: "usd", Now: now,
	}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected homeowner authorization, got %v", err)
	}
}

func TestMemoryStorePrepareInvoiceCheckoutReplacesExpiredSession(t *testing.T) {
	now := time.Date(2026, time.September, 20, 12, 0, 0, 0, time.UTC)
	repo := NewMemoryStore()
	repo.properties = append(repo.properties, domain.Property{ID: "prop-expired", HomeownerUserID: "homeowner-expired"})
	repo.organizations = append(repo.organizations, domain.Organization{
		ID: "org-expired", Name: "Bodhan Home Services", PaymentProvider: "stripe", PaymentAccountID: "acct_expired",
		PaymentDetailsSubmitted: true, PaymentChargesEnabled: true, PaymentPayoutsEnabled: true,
	})
	repo.projects = append(repo.projects, domain.Project{ID: "proj-expired", PropertyID: "prop-expired", ContractorOrgID: "org-expired"})
	repo.invoices = append(repo.invoices, domain.Invoice{
		ID: "inv-expired", ProjectID: "proj-expired", ContractorOrgID: "org-expired", Summary: "Expired checkout",
		AmountCents: 5000, OutstandingAmountCents: 5000, Status: domain.InvoiceStatusSent,
	})
	expiredAt := now.Add(-time.Minute)
	repo.paymentAttempts = append(repo.paymentAttempts, domain.PaymentAttempt{
		ID: "pat-expired", InvoiceID: "inv-expired", ProjectID: "proj-expired", HomeownerUserID: "homeowner-expired",
		ContractorOrgID: "org-expired", Provider: "stripe", ProviderSessionID: "cs_expired",
		AmountCents: 5000, Currency: "usd", Status: domain.PaymentAttemptPending, CheckoutURL: "https://checkout.example/expired",
		CheckoutExpiresAt: &expiredAt, CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour),
	})

	preparation, err := repo.PrepareInvoiceCheckout(context.Background(), PrepareInvoiceCheckoutInput{
		HomeownerUserID: "homeowner-expired", ProjectID: "proj-expired", InvoiceID: "inv-expired",
		Provider: "stripe", Currency: "usd", Now: now,
	})
	if err != nil {
		t.Fatalf("replace expired checkout: %v", err)
	}
	if preparation.Attempt.ID == "pat-expired" || preparation.Attempt.Status != domain.PaymentAttemptPending {
		t.Fatalf("expired attempt was reused: %+v", preparation.Attempt)
	}
	if repo.paymentAttempts[0].Status != domain.PaymentAttemptCanceled {
		t.Fatalf("expired attempt was not canceled: %+v", repo.paymentAttempts[0])
	}
}
