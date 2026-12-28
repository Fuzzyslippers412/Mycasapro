package store

import (
	"context"
	"testing"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestMemoryStoreStartsAccountAndGuestProjects(t *testing.T) {
	now := time.Date(2026, time.September, 20, 19, 0, 0, 0, time.UTC)
	repo := NewMemoryStore()
	repo.projects = []domain.Project{
		{ID: "account-project", ContractorOrgID: "account-org", Status: domain.ProjectStatusScheduled, CreatedAt: now.Add(-time.Hour)},
		{ID: "guest-project", ContractorOrgID: "guest-org", Status: domain.ProjectStatusApproved, CreatedAt: now.Add(-time.Hour)},
	}
	repo.estimates = []domain.Estimate{
		{ID: "account-estimate", ProjectID: "account-project", Status: domain.EstimateStatusApproved},
		{ID: "guest-project-estimate", ProjectID: "guest-project", Status: domain.EstimateStatusApproved},
	}
	repo.memberships = []organizationMembership{{OrganizationID: "account-org", UserID: "contractor-1", Role: string(domain.RoleContractorAdmin)}}
	repo.invites = []memoryWorkRequestInvite{{
		Invite:    domain.WorkRequestInvite{ID: "invite-1", ExpiresAt: now.Add(2 * time.Hour)},
		TokenHash: "guest-token-hash",
	}}
	repo.guestEstimates = []domain.GuestEstimate{{
		ID: "guest-estimate", InviteID: "invite-1", Status: domain.GuestEstimateStatusApproved, AwardedProjectID: "guest-project",
	}}

	accountProject, err := repo.StartProjectWork(context.Background(), StartProjectWorkInput{
		ContractorUserID: "contractor-1", ProjectID: "account-project", Now: now,
	})
	if err != nil {
		t.Fatalf("start account project: %v", err)
	}
	if accountProject.Status != domain.ProjectStatusInProgress || accountProject.StartedAt == nil || !accountProject.StartedAt.Equal(now) {
		t.Fatalf("account project did not start: %+v", accountProject)
	}

	guestProject, err := repo.StartGuestProjectWork(context.Background(), StartGuestProjectWorkInput{TokenHash: "guest-token-hash", Now: now})
	if err != nil {
		t.Fatalf("start guest project: %v", err)
	}
	if guestProject.Status != domain.ProjectStatusInProgress || guestProject.StartedAt == nil || !guestProject.StartedAt.Equal(now) {
		t.Fatalf("guest project did not start: %+v", guestProject)
	}

	later := now.Add(time.Hour)
	repeated, err := repo.StartGuestProjectWork(context.Background(), StartGuestProjectWorkInput{TokenHash: "guest-token-hash", Now: later})
	if err != nil {
		t.Fatalf("repeat guest project start: %v", err)
	}
	if repeated.StartedAt == nil || !repeated.StartedAt.Equal(now) {
		t.Fatalf("repeat start changed original time: %+v", repeated)
	}
}

func TestMemoryStoreRejectsProjectStartBeforeApproval(t *testing.T) {
	repo := NewMemoryStore()
	repo.projects = []domain.Project{{ID: "draft-project", ContractorOrgID: "org-1", Status: domain.ProjectStatusDraft}}
	repo.memberships = []organizationMembership{{OrganizationID: "org-1", UserID: "contractor-1"}}

	_, err := repo.StartProjectWork(context.Background(), StartProjectWorkInput{ContractorUserID: "contractor-1", ProjectID: "draft-project"})
	if err != ErrProjectUnavailable {
		t.Fatalf("expected project unavailable, got %v", err)
	}
}
