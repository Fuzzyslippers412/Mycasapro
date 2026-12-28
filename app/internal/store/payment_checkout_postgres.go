package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

type paymentAttemptScanner interface {
	Scan(...any) error
}

func scanPaymentAttempt(scanner paymentAttemptScanner) (domain.PaymentAttempt, error) {
	var attempt domain.PaymentAttempt
	var providerSessionID, providerPaymentID sql.NullString
	var checkoutExpiresAt sql.NullTime
	err := scanner.Scan(
		&attempt.ID, &attempt.InvoiceID, &attempt.ProjectID, &attempt.HomeownerUserID, &attempt.ContractorOrgID,
		&attempt.Provider, &providerSessionID, &providerPaymentID, &attempt.AmountCents, &attempt.Currency,
		&attempt.Status, &attempt.CheckoutURL, &checkoutExpiresAt, &attempt.CreatedAt, &attempt.UpdatedAt,
	)
	if err != nil {
		return domain.PaymentAttempt{}, err
	}
	if providerSessionID.Valid {
		attempt.ProviderSessionID = providerSessionID.String
	}
	if providerPaymentID.Valid {
		attempt.ProviderPaymentID = providerPaymentID.String
	}
	if checkoutExpiresAt.Valid {
		expiresAt := checkoutExpiresAt.Time
		attempt.CheckoutExpiresAt = &expiresAt
	}
	return attempt, nil
}

const paymentAttemptColumns = `id, invoice_id, project_id, homeowner_user_id, contractor_org_id,
	provider, provider_session_id, provider_payment_id, amount_cents, currency, status,
	checkout_url, checkout_expires_at, created_at, updated_at`

func (s *PostgresStore) PrepareInvoiceCheckout(ctx context.Context, input PrepareInvoiceCheckoutInput) (InvoiceCheckoutPreparation, error) {
	if strings.TrimSpace(input.HomeownerUserID) == "" || strings.TrimSpace(input.ProjectID) == "" ||
		strings.TrimSpace(input.InvoiceID) == "" || strings.TrimSpace(input.Provider) != "stripe" ||
		len(strings.TrimSpace(input.Currency)) != 3 || input.Now.IsZero() {
		return InvoiceCheckoutPreparation{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return InvoiceCheckoutPreparation{}, err
	}
	defer rollback(tx)

	var invoice domain.Invoice
	var homeownerUserID string
	var organization domain.Organization
	var paymentUpdatedAt sql.NullTime
	err = tx.QueryRowContext(ctx, `
		select i.id, i.project_id, i.contractor_org_id, i.summary, i.amount_cents,
			i.amount_paid_cents, i.outstanding_amount_cents, i.status,
			p.homeowner_user_id,
			o.id, o.name, o.kind, o.payment_provider, o.payment_account_id,
			o.payment_details_submitted, o.payment_charges_enabled, o.payment_payouts_enabled,
			o.payment_account_updated_at, o.created_at
		from invoices i
		join projects pr on pr.id = i.project_id
		join properties p on p.id = pr.property_id
		join organizations o on o.id = i.contractor_org_id
		where i.id = $1 and i.project_id = $2
		for update of i
	`, strings.TrimSpace(input.InvoiceID), strings.TrimSpace(input.ProjectID)).Scan(
		&invoice.ID, &invoice.ProjectID, &invoice.ContractorOrgID, &invoice.Summary, &invoice.AmountCents,
		&invoice.AmountPaidCents, &invoice.OutstandingAmountCents, &invoice.Status,
		&homeownerUserID,
		&organization.ID, &organization.Name, &organization.Kind, &organization.PaymentProvider, &organization.PaymentAccountID,
		&organization.PaymentDetailsSubmitted, &organization.PaymentChargesEnabled, &organization.PaymentPayoutsEnabled,
		&paymentUpdatedAt, &organization.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return InvoiceCheckoutPreparation{}, ErrInvoiceNotFound
	}
	if err != nil {
		return InvoiceCheckoutPreparation{}, err
	}
	if homeownerUserID != strings.TrimSpace(input.HomeownerUserID) {
		return InvoiceCheckoutPreparation{}, ErrForbidden
	}
	if invoice.OutstandingAmountCents <= 0 || invoice.Status == domain.InvoiceStatusPaid {
		return InvoiceCheckoutPreparation{}, ErrInvoiceUnavailable
	}
	if paymentUpdatedAt.Valid {
		updatedAt := paymentUpdatedAt.Time
		organization.PaymentAccountUpdatedAt = &updatedAt
	}
	organization = finalizeOrganizationPaymentState(organization)
	if !organization.PaymentReady {
		return InvoiceCheckoutPreparation{}, ErrPaymentAccountUnavailable
	}

	provider := strings.TrimSpace(input.Provider)
	currency := strings.ToLower(strings.TrimSpace(input.Currency))
	attempt, lookupErr := scanPaymentAttempt(tx.QueryRowContext(ctx, `select `+paymentAttemptColumns+`
		from invoice_payment_attempts
		where invoice_id = $1 and provider = $2 and status = $3
	`, invoice.ID, provider, string(domain.PaymentAttemptPending)))
	if lookupErr == nil {
		if attempt.CheckoutExpiresAt != nil && !attempt.CheckoutExpiresAt.After(input.Now) {
			if _, err := tx.ExecContext(ctx, `
				update invoice_payment_attempts
				set status = $2, updated_at = $3
				where id = $1 and status = $4
			`, attempt.ID, string(domain.PaymentAttemptCanceled), input.Now.UTC(), string(domain.PaymentAttemptPending)); err != nil {
				return InvoiceCheckoutPreparation{}, err
			}
		} else {
			if attempt.AmountCents != invoice.OutstandingAmountCents || attempt.Currency != currency {
				return InvoiceCheckoutPreparation{}, ErrPaymentCheckoutUnavailable
			}
			if err := tx.Commit(); err != nil {
				return InvoiceCheckoutPreparation{}, err
			}
			return InvoiceCheckoutPreparation{Attempt: attempt, Invoice: invoice, Organization: organization}, nil
		}
	}
	if lookupErr != nil && !errors.Is(lookupErr, sql.ErrNoRows) {
		return InvoiceCheckoutPreparation{}, lookupErr
	}
	now := input.Now.UTC()
	attempt = domain.PaymentAttempt{
		ID: newID("pat"), InvoiceID: invoice.ID, ProjectID: invoice.ProjectID,
		HomeownerUserID: homeownerUserID, ContractorOrgID: invoice.ContractorOrgID,
		Provider: provider, AmountCents: invoice.OutstandingAmountCents, Currency: currency,
		Status: domain.PaymentAttemptPending, CreatedAt: now, UpdatedAt: now,
	}
	_, err = tx.ExecContext(ctx, `
		insert into invoice_payment_attempts (
			id, invoice_id, project_id, homeowner_user_id, contractor_org_id, provider,
			amount_cents, currency, status, created_at, updated_at
		) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
	`, attempt.ID, attempt.InvoiceID, attempt.ProjectID, attempt.HomeownerUserID, attempt.ContractorOrgID,
		attempt.Provider, attempt.AmountCents, attempt.Currency, string(attempt.Status), attempt.CreatedAt, attempt.UpdatedAt)
	if err != nil {
		return InvoiceCheckoutPreparation{}, err
	}
	if err := tx.Commit(); err != nil {
		return InvoiceCheckoutPreparation{}, err
	}
	return InvoiceCheckoutPreparation{Attempt: attempt, Invoice: invoice, Organization: organization}, nil
}

func (s *PostgresStore) AttachInvoiceCheckoutSession(ctx context.Context, input AttachInvoiceCheckoutSessionInput) (domain.PaymentAttempt, error) {
	if strings.TrimSpace(input.AttemptID) == "" || strings.TrimSpace(input.ProviderSessionID) == "" ||
		strings.TrimSpace(input.CheckoutURL) == "" || input.ExpiresAt.IsZero() || input.Now.IsZero() {
		return domain.PaymentAttempt{}, ErrInvalidInput
	}
	attempt, err := scanPaymentAttempt(s.db.QueryRowContext(ctx, `
		update invoice_payment_attempts
		set provider_session_id = $2, checkout_url = $3, checkout_expires_at = $4, updated_at = $5
		where id = $1 and status = $6 and (provider_session_id is null or provider_session_id = $2)
		returning `+paymentAttemptColumns,
		strings.TrimSpace(input.AttemptID), strings.TrimSpace(input.ProviderSessionID), strings.TrimSpace(input.CheckoutURL),
		input.ExpiresAt.UTC(), input.Now.UTC(), string(domain.PaymentAttemptPending),
	))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.PaymentAttempt{}, ErrPaymentCheckoutUnavailable
	}
	return attempt, err
}
