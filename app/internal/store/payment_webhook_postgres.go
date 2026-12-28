package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *PostgresStore) ApplyProviderPayment(ctx context.Context, input ApplyProviderPaymentInput) (ApplyProviderPaymentResult, error) {
	if !validProviderWebhookEnvelope(input) {
		return ApplyProviderPaymentResult{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ApplyProviderPaymentResult{}, err
	}
	defer rollback(tx)

	insertResult, err := tx.ExecContext(ctx, `
		insert into payment_webhook_events (
			provider_event_id, provider, event_type, payload_sha256, status, created_at
		) values ($1,$2,$3,$4,'received',$5)
		on conflict (provider_event_id) do nothing
	`, strings.TrimSpace(input.ProviderEventID), strings.TrimSpace(input.Provider), strings.TrimSpace(input.EventType),
		strings.TrimSpace(input.PayloadSHA256), input.Now.UTC())
	if err != nil {
		return ApplyProviderPaymentResult{}, err
	}
	inserted, err := insertResult.RowsAffected()
	if err != nil {
		return ApplyProviderPaymentResult{}, err
	}
	if inserted == 0 {
		var payloadSHA256, provider, eventType string
		if err := tx.QueryRowContext(ctx, `
			select payload_sha256, provider, event_type
			from payment_webhook_events
			where provider_event_id = $1
		`, strings.TrimSpace(input.ProviderEventID)).Scan(&payloadSHA256, &provider, &eventType); err != nil {
			return ApplyProviderPaymentResult{}, err
		}
		if payloadSHA256 != strings.TrimSpace(input.PayloadSHA256) || provider != strings.TrimSpace(input.Provider) || eventType != strings.TrimSpace(input.EventType) {
			return ApplyProviderPaymentResult{}, ErrInvalidInput
		}
		if err := tx.Commit(); err != nil {
			return ApplyProviderPaymentResult{}, err
		}
		return ApplyProviderPaymentResult{Duplicate: true}, nil
	}

	reject := func(reason string) (ApplyProviderPaymentResult, error) {
		if _, err := tx.ExecContext(ctx, `
			update payment_webhook_events
			set status = 'rejected', rejection_reason = $2, processed_at = $3
			where provider_event_id = $1
		`, strings.TrimSpace(input.ProviderEventID), reason, input.Now.UTC()); err != nil {
			return ApplyProviderPaymentResult{}, err
		}
		if err := tx.Commit(); err != nil {
			return ApplyProviderPaymentResult{}, err
		}
		return ApplyProviderPaymentResult{Rejected: true}, nil
	}

	if !validProviderPaymentDetails(input) {
		return reject("invalid_payment_details")
	}
	attempt, err := scanPaymentAttempt(tx.QueryRowContext(ctx, `select `+paymentAttemptColumns+`
		from invoice_payment_attempts
		where id = $1
		for update
	`, strings.TrimSpace(input.AttemptID)))
	if errors.Is(err, sql.ErrNoRows) {
		return reject("attempt_not_found")
	}
	if err != nil {
		return ApplyProviderPaymentResult{}, err
	}
	currency := strings.ToLower(strings.TrimSpace(input.Currency))
	if attempt.Status != domain.PaymentAttemptPending || attempt.Provider != strings.TrimSpace(input.Provider) ||
		attempt.InvoiceID != strings.TrimSpace(input.InvoiceID) || attempt.ProjectID != strings.TrimSpace(input.ProjectID) ||
		attempt.HomeownerUserID != strings.TrimSpace(input.HomeownerUserID) || attempt.AmountCents != input.AmountCents ||
		attempt.Currency != currency {
		return reject("attempt_mismatch")
	}

	var duplicatePayment bool
	if err := tx.QueryRowContext(ctx, `
		select exists(select 1 from invoice_payments where provider_payment_id = $1)
	`, strings.TrimSpace(input.ProviderPaymentID)).Scan(&duplicatePayment); err != nil {
		return ApplyProviderPaymentResult{}, err
	}
	if duplicatePayment {
		return reject("provider_payment_already_recorded")
	}

	var totalAmount, paidAmount, outstandingAmount int64
	var projectID, status string
	if err := tx.QueryRowContext(ctx, `
		select project_id, amount_cents, amount_paid_cents, outstanding_amount_cents, status
		from invoices
		where id = $1
		for update
	`, strings.TrimSpace(input.InvoiceID)).Scan(&projectID, &totalAmount, &paidAmount, &outstandingAmount, &status); errors.Is(err, sql.ErrNoRows) {
		return reject("invoice_not_found")
	} else if err != nil {
		return ApplyProviderPaymentResult{}, err
	}
	if projectID != strings.TrimSpace(input.ProjectID) || outstandingAmount != input.AmountCents ||
		outstandingAmount <= 0 || domain.InvoiceStatus(status) == domain.InvoiceStatusPaid || paidAmount+input.AmountCents != totalAmount {
		return reject("invoice_balance_mismatch")
	}

	now := input.Now.UTC()
	paidAt := input.OccurredAt.UTC()
	if _, err := tx.ExecContext(ctx, `
		insert into invoice_payments (
			id, invoice_id, payer_user_id, amount_cents, source, method, reference,
			provider_payment_id, note, paid_at, created_at
		) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
	`, newID("pay"), strings.TrimSpace(input.InvoiceID), strings.TrimSpace(input.HomeownerUserID), input.AmountCents,
		"stripe", "card", "", strings.TrimSpace(input.ProviderPaymentID), "Online payment confirmed by provider.", paidAt, now); err != nil {
		return ApplyProviderPaymentResult{}, err
	}
	newPaid := paidAmount + input.AmountCents
	if _, err := tx.ExecContext(ctx, `
		update invoices
		set amount_paid_cents = $2, outstanding_amount_cents = 0, status = $3, paid_at = $4, updated_at = $5
		where id = $1
	`, strings.TrimSpace(input.InvoiceID), newPaid, string(domain.InvoiceStatusPaid), paidAt, now); err != nil {
		return ApplyProviderPaymentResult{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		update invoice_payment_attempts
		set status = $2, provider_payment_id = $3, updated_at = $4
		where id = $1 and status = $5
	`, attempt.ID, string(domain.PaymentAttemptSucceeded), strings.TrimSpace(input.ProviderPaymentID), now, string(domain.PaymentAttemptPending)); err != nil {
		return ApplyProviderPaymentResult{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		update payment_webhook_events
		set status = 'processed', processed_at = $2
		where provider_event_id = $1
	`, strings.TrimSpace(input.ProviderEventID), now); err != nil {
		return ApplyProviderPaymentResult{}, err
	}
	invoice, err := s.getInvoiceByIDUsing(ctx, tx, strings.TrimSpace(input.InvoiceID))
	if err != nil {
		return ApplyProviderPaymentResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return ApplyProviderPaymentResult{}, err
	}
	return ApplyProviderPaymentResult{Invoice: &invoice}, nil
}
