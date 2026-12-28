package store

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStoreUpdatesOrganizationPaymentAccount(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)
	now := time.Date(2026, time.September, 20, 12, 0, 0, 0, time.UTC)
	mock.ExpectQuery("update organizations o").
		WithArgs("org-payments", "contractor-payments", "stripe", "acct_bodhan", true, true, true, now).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "kind", "payment_provider", "payment_account_id", "payment_details_submitted",
			"payment_charges_enabled", "payment_payouts_enabled", "payment_account_updated_at", "created_at",
		}).AddRow("org-payments", "Bodhan Home Services", "contractor", "stripe", "acct_bodhan", true, true, true, now, now.Add(-time.Hour)))

	organization, err := repo.UpdateOrganizationPaymentAccount(context.Background(), UpdateOrganizationPaymentAccountInput{
		ContractorUserID:  "contractor-payments",
		OrganizationID:    "org-payments",
		Provider:          "stripe",
		ProviderAccountID: "acct_bodhan",
		DetailsSubmitted:  true,
		ChargesEnabled:    true,
		PayoutsEnabled:    true,
		Now:               now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !organization.PaymentReady || organization.PaymentAccountID != "acct_bodhan" {
		t.Fatalf("unexpected payment account state: %+v", organization)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
