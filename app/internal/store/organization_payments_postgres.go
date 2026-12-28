package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

type organizationScanner interface {
	Scan(...any) error
}

func scanOrganization(scanner organizationScanner) (domain.Organization, error) {
	var organization domain.Organization
	var paymentUpdatedAt sql.NullTime
	err := scanner.Scan(
		&organization.ID,
		&organization.Name,
		&organization.Kind,
		&organization.PaymentProvider,
		&organization.PaymentAccountID,
		&organization.PaymentDetailsSubmitted,
		&organization.PaymentChargesEnabled,
		&organization.PaymentPayoutsEnabled,
		&paymentUpdatedAt,
		&organization.CreatedAt,
	)
	if err != nil {
		return domain.Organization{}, err
	}
	if paymentUpdatedAt.Valid {
		updatedAt := paymentUpdatedAt.Time
		organization.PaymentAccountUpdatedAt = &updatedAt
	}
	return finalizeOrganizationPaymentState(organization), nil
}

func (s *PostgresStore) GetOrganizationForContractor(ctx context.Context, contractorUserID string, organizationID string) (domain.Organization, error) {
	organization, err := scanOrganization(s.db.QueryRowContext(ctx, `
		select o.id, o.name, o.kind, o.payment_provider, o.payment_account_id,
			o.payment_details_submitted, o.payment_charges_enabled, o.payment_payouts_enabled,
			o.payment_account_updated_at, o.created_at
		from organizations o
		join organization_members om on om.organization_id = o.id
		where o.id = $1 and om.user_id = $2
	`, strings.TrimSpace(organizationID), strings.TrimSpace(contractorUserID)))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Organization{}, ErrForbidden
	}
	return organization, err
}

func (s *PostgresStore) UpdateOrganizationPaymentAccount(ctx context.Context, input UpdateOrganizationPaymentAccountInput) (domain.Organization, error) {
	if !validateOrganizationPaymentAccountInput(input) {
		return domain.Organization{}, ErrInvalidInput
	}
	organization, err := scanOrganization(s.db.QueryRowContext(ctx, `
		update organizations o
		set payment_provider = $3,
			payment_account_id = $4,
			payment_details_submitted = $5,
			payment_charges_enabled = $6,
			payment_payouts_enabled = $7,
			payment_account_updated_at = $8
		where o.id = $1
			and exists (
				select 1 from organization_members om
				where om.organization_id = o.id and om.user_id = $2
			)
			and (o.payment_account_id = '' or (o.payment_provider = $3 and o.payment_account_id = $4))
		returning o.id, o.name, o.kind, o.payment_provider, o.payment_account_id,
			o.payment_details_submitted, o.payment_charges_enabled, o.payment_payouts_enabled,
			o.payment_account_updated_at, o.created_at
	`,
		strings.TrimSpace(input.OrganizationID),
		strings.TrimSpace(input.ContractorUserID),
		strings.TrimSpace(input.Provider),
		strings.TrimSpace(input.ProviderAccountID),
		input.DetailsSubmitted,
		input.ChargesEnabled,
		input.PayoutsEnabled,
		input.Now.UTC(),
	))
	if errors.Is(err, sql.ErrNoRows) {
		existing, lookupErr := s.GetOrganizationForContractor(ctx, input.ContractorUserID, input.OrganizationID)
		if lookupErr != nil {
			return domain.Organization{}, lookupErr
		}
		if existing.PaymentAccountID != "" {
			return domain.Organization{}, ErrPaymentAccountConflict
		}
		return domain.Organization{}, ErrPaymentAccountUnavailable
	}
	return organization, err
}
