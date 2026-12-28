package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestMemoryStoreOrganizationPaymentAccountLifecycle(t *testing.T) {
	repo := NewMemoryStore()
	organization, err := repo.CreateOrganization(context.Background(), CreateOrganizationInput{
		ContractorUserID: "contractor-payments",
		Name:             "Bodhan Home Services",
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.September, 20, 12, 0, 0, 0, time.UTC)
	organization, err = repo.UpdateOrganizationPaymentAccount(context.Background(), UpdateOrganizationPaymentAccountInput{
		ContractorUserID:  "contractor-payments",
		OrganizationID:    organization.ID,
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
	if !organization.PaymentReady || organization.PaymentAccountUpdatedAt == nil || !organization.PaymentAccountUpdatedAt.Equal(now) {
		t.Fatalf("expected ready payment account, got %+v", organization)
	}
	loaded, err := repo.GetOrganizationForContractor(context.Background(), "contractor-payments", organization.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.PaymentAccountID != "acct_bodhan" || !loaded.PaymentReady {
		t.Fatalf("payment account did not persist: %+v", loaded)
	}
	_, err = repo.UpdateOrganizationPaymentAccount(context.Background(), UpdateOrganizationPaymentAccountInput{
		ContractorUserID:  "contractor-payments",
		OrganizationID:    organization.ID,
		Provider:          "stripe",
		ProviderAccountID: "acct_other",
		Now:               now.Add(time.Minute),
	})
	if !errors.Is(err, ErrPaymentAccountConflict) {
		t.Fatalf("expected payment account conflict, got %v", err)
	}
	if _, err := repo.GetOrganizationForContractor(context.Background(), "other-contractor", organization.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected membership enforcement, got %v", err)
	}
}
