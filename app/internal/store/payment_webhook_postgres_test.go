package store

import (
	"context"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestPostgresStoreApplyProviderPaymentSettlesInvoiceOnce(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)
	now := time.Date(2026, time.September, 20, 12, 0, 0, 0, time.UTC)
	occurredAt := now.Add(-time.Minute)
	input := providerPaymentInput(now)
	input.OccurredAt = occurredAt
	input.Now = now

	mock.ExpectBegin()
	mock.ExpectExec("insert into payment_webhook_events").
		WithArgs("evt-webhook", "stripe", "payment_intent.succeeded", input.PayloadSHA256, now).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("select id, invoice_id, project_id, homeowner_user_id, contractor_org_id").
		WithArgs("pat-webhook").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "invoice_id", "project_id", "homeowner_user_id", "contractor_org_id", "provider",
			"provider_session_id", "provider_payment_id", "amount_cents", "currency", "status",
			"checkout_url", "checkout_expires_at", "created_at", "updated_at",
		}).AddRow("pat-webhook", "inv-webhook", "proj-webhook", "homeowner-webhook", "org-webhook", "stripe",
			"cs-webhook", nil, int64(12500), "usd", string(domain.PaymentAttemptPending),
			"https://checkout.example/pay", now.Add(time.Hour), now.Add(-time.Hour), now.Add(-time.Hour)))
	mock.ExpectQuery("select exists\\(select 1 from invoice_payments").
		WithArgs("pi-webhook").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectQuery("select project_id, amount_cents, amount_paid_cents, outstanding_amount_cents, status").
		WithArgs("inv-webhook").
		WillReturnRows(sqlmock.NewRows([]string{"project_id", "amount_cents", "amount_paid_cents", "outstanding_amount_cents", "status"}).
			AddRow("proj-webhook", int64(12500), int64(0), int64(12500), string(domain.InvoiceStatusSent)))
	mock.ExpectExec("insert into invoice_payments").
		WithArgs(sqlmock.AnyArg(), "inv-webhook", "homeowner-webhook", int64(12500), "stripe", "card", "", "pi-webhook", "Online payment confirmed by provider.", occurredAt, now).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("update invoices").
		WithArgs("inv-webhook", int64(12500), string(domain.InvoiceStatusPaid), occurredAt, now).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("update invoice_payment_attempts").
		WithArgs("pat-webhook", string(domain.PaymentAttemptSucceeded), "pi-webhook", now, string(domain.PaymentAttemptPending)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("update payment_webhook_events").
		WithArgs("evt-webhook", now).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("select id, project_id, contractor_org_id, summary, notes, amount_cents").
		WithArgs("inv-webhook").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "project_id", "contractor_org_id", "summary", "notes", "amount_cents", "amount_paid_cents",
			"outstanding_amount_cents", "status", "due_at", "created_at", "updated_at", "issued_at", "paid_at",
		}).AddRow("inv-webhook", "proj-webhook", "org-webhook", "Install seven locks", "", int64(12500), int64(12500),
			int64(0), string(domain.InvoiceStatusPaid), now.Add(24*time.Hour), now, now, now, occurredAt))
	mock.ExpectQuery("select id, invoice_id, source_type, source_id, source_label, amount_cents").
		WithArgs("inv-webhook").
		WillReturnRows(sqlmock.NewRows([]string{"id", "invoice_id", "source_type", "source_id", "source_label", "amount_cents"}))
	mock.ExpectQuery("select id, invoice_id, payer_user_id, amount_cents, source, method, reference, provider_payment_id").
		WithArgs("inv-webhook").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "invoice_id", "payer_user_id", "amount_cents", "source", "method", "reference", "provider_payment_id", "note", "paid_at", "created_at",
		}).AddRow("pay-webhook", "inv-webhook", "homeowner-webhook", int64(12500), "stripe", "card", "", "pi-webhook", "Online payment confirmed by provider.", occurredAt, now))
	mock.ExpectCommit()

	result, err := repo.ApplyProviderPayment(context.Background(), input)
	if err != nil {
		t.Fatalf("apply provider payment: %v", err)
	}
	if result.Invoice == nil || result.Invoice.Status != domain.InvoiceStatusPaid || len(result.Invoice.Payments) != 1 {
		t.Fatalf("unexpected settlement result: %+v", result)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPostgresStoreApplyProviderPaymentDeduplicatesEvent(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)
	now := time.Date(2026, time.September, 20, 12, 0, 0, 0, time.UTC)
	input := providerPaymentInput(now)
	input.Now = now

	mock.ExpectBegin()
	mock.ExpectExec("insert into payment_webhook_events").
		WithArgs("evt-webhook", "stripe", "payment_intent.succeeded", input.PayloadSHA256, now).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("select payload_sha256, provider, event_type").
		WithArgs("evt-webhook").
		WillReturnRows(sqlmock.NewRows([]string{"payload_sha256", "provider", "event_type"}).
			AddRow(input.PayloadSHA256, "stripe", "payment_intent.succeeded"))
	mock.ExpectCommit()

	result, err := repo.ApplyProviderPayment(context.Background(), input)
	if err != nil || !result.Duplicate {
		t.Fatalf("event should be deduplicated: result=%+v err=%v", result, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
