package store

import (
	"context"
	"testing"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestMemoryStoreProjectWarrantyLifecycle(t *testing.T) {
	now := time.Date(2026, time.September, 20, 22, 0, 0, 0, time.UTC)
	expiresAt := now.AddDate(1, 0, 0)
	repo := NewMemoryStore()
	repo.projects = []domain.Project{{ID: "proj-1", PropertyID: "prop-1", ContractorOrgID: "org-1", Status: domain.ProjectStatusInProgress}}
	repo.memberships = []organizationMembership{{OrganizationID: "org-1", UserID: "contractor-1"}}

	_, err := repo.CreateProjectWarranty(context.Background(), CreateProjectWarrantyInput{
		ContractorUserID: "contractor-1", ProjectID: "proj-1", Title: "Labor warranty",
		Terms: "Covers installation workmanship.", StartsAt: now, ExpiresAt: &expiresAt, Now: now,
	})
	if err != ErrWarrantyUnavailable {
		t.Fatalf("expected incomplete project rejection, got %v", err)
	}

	repo.projects[0].Status = domain.ProjectStatusCompleted
	warranty, err := repo.CreateProjectWarranty(context.Background(), CreateProjectWarrantyInput{
		ContractorUserID: "contractor-1", ProjectID: "proj-1", Title: " Labor warranty ",
		Terms: " Covers installation workmanship for one year. ", StartsAt: now, ExpiresAt: &expiresAt, Now: now,
	})
	if err != nil {
		t.Fatalf("create warranty: %v", err)
	}
	if warranty.ProjectID != "proj-1" || warranty.ContractorOrgID != "org-1" || warranty.Title != "Labor warranty" || warranty.ExpiresAt == nil {
		t.Fatalf("unexpected warranty: %+v", warranty)
	}
	warranties, err := repo.ListProjectWarranties(context.Background(), "proj-1")
	if err != nil || len(warranties) != 1 || warranties[0].ID != warranty.ID {
		t.Fatalf("list warranties: %+v err=%v", warranties, err)
	}

	invalidExpiry := now.Add(-time.Minute)
	if _, err := repo.CreateProjectWarranty(context.Background(), CreateProjectWarrantyInput{
		ContractorUserID: "contractor-1", ProjectID: "proj-1", Title: "Parts", Terms: "Manufacturer coverage.",
		StartsAt: now, ExpiresAt: &invalidExpiry, Now: now,
	}); err != ErrInvalidInput {
		t.Fatalf("expected invalid expiration rejection, got %v", err)
	}
}

func TestMemoryStoreGuestWarrantyRequiresSelectedCompletedProject(t *testing.T) {
	now := time.Date(2026, time.September, 20, 22, 0, 0, 0, time.UTC)
	repo := NewMemoryStore()
	repo.projects = []domain.Project{{ID: "proj-1", PropertyID: "prop-1", ContractorOrgID: "org-1", Status: domain.ProjectStatusCompleted}}
	repo.invites = []memoryWorkRequestInvite{{Invite: domain.WorkRequestInvite{ID: "invite-1", ExpiresAt: now.Add(time.Hour)}, TokenHash: "token-hash"}}
	repo.guestEstimates = []domain.GuestEstimate{{InviteID: "invite-1", Status: domain.GuestEstimateStatusApproved, AwardedProjectID: "proj-1"}}

	warranty, err := repo.CreateGuestProjectWarranty(context.Background(), CreateGuestProjectWarrantyInput{
		TokenHash: "token-hash", Title: "Manufacturer warranty", Terms: "Hardware is covered by the manufacturer.", Now: now,
	})
	if err != nil {
		t.Fatalf("create guest warranty: %v", err)
	}
	if warranty.ProjectID != "proj-1" || !warranty.StartsAt.Equal(now) {
		t.Fatalf("unexpected guest warranty: %+v", warranty)
	}

	if _, err := repo.CreateGuestProjectWarranty(context.Background(), CreateGuestProjectWarrantyInput{
		TokenHash: "missing-token", Title: "Warranty", Terms: "Coverage.", Now: now,
	}); err != ErrInviteNotFound {
		t.Fatalf("expected unknown invite rejection, got %v", err)
	}
}
