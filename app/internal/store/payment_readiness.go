package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

// OrganizationPaymentReady reports whether a contractor can receive online payments.
func (s *MemoryStore) OrganizationPaymentReady(_ context.Context, organizationID string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	organization, found := s.organizationByIDLocked(strings.TrimSpace(organizationID))
	return found && finalizeOrganizationPaymentState(organization).PaymentReady, nil
}

func (s *PostgresStore) OrganizationPaymentReady(ctx context.Context, organizationID string) (bool, error) {
	var organization domain.Organization
	err := s.db.QueryRowContext(ctx, `
		select payment_provider, payment_account_id, payment_details_submitted, payment_charges_enabled, payment_payouts_enabled
		from organizations where id=$1
	`, strings.TrimSpace(organizationID)).Scan(
		&organization.PaymentProvider, &organization.PaymentAccountID, &organization.PaymentDetailsSubmitted,
		&organization.PaymentChargesEnabled, &organization.PaymentPayoutsEnabled,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && finalizeOrganizationPaymentState(organization).PaymentReady, err
}
