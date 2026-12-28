package store

import (
	"context"
	"testing"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestMemoryStoreRecordsProgressBlockAndResume(t *testing.T) {
	now := time.Date(2026, time.September, 20, 20, 0, 0, 0, time.UTC)
	repo := NewMemoryStore()
	repo.projects = []domain.Project{{ID: "proj-1", ContractorOrgID: "org-1", Status: domain.ProjectStatusInProgress}}
	repo.memberships = []organizationMembership{{OrganizationID: "org-1", UserID: "contractor-1"}}

	progress, err := repo.CreateProjectWorkUpdate(context.Background(), CreateProjectWorkUpdateInput{
		ContractorUserID: "contractor-1", ProjectID: "proj-1", Kind: domain.ProjectWorkUpdateProgress,
		Summary: "Removed the seven old locksets and confirmed the replacement sizes.", Now: now,
	})
	if err != nil || progress.Kind != domain.ProjectWorkUpdateProgress {
		t.Fatalf("record progress: update=%+v err=%v", progress, err)
	}
	blocked, err := repo.CreateProjectWorkUpdate(context.Background(), CreateProjectWorkUpdateInput{
		ContractorUserID: "contractor-1", ProjectID: "proj-1", Kind: domain.ProjectWorkUpdateBlocked,
		Summary: "One door needs a longer through-bolt before installation can continue.", Now: now.Add(time.Minute),
	})
	if err != nil || blocked.Kind != domain.ProjectWorkUpdateBlocked || repo.projects[0].Status != domain.ProjectStatusBlocked {
		t.Fatalf("block project: update=%+v project=%+v err=%v", blocked, repo.projects[0], err)
	}
	if _, err := repo.CreateCompletionClaim(context.Background(), CreateCompletionClaimInput{
		ContractorUserID: "contractor-1", ProjectID: "proj-1", Summary: "Done", Now: now.Add(2 * time.Minute),
	}); err != ErrCompletionClaimUnavailable {
		t.Fatalf("expected blocked completion rejection, got %v", err)
	}
	resumed, err := repo.CreateProjectWorkUpdate(context.Background(), CreateProjectWorkUpdateInput{
		ContractorUserID: "contractor-1", ProjectID: "proj-1", Kind: domain.ProjectWorkUpdateResumed,
		Summary: "The correct through-bolt arrived and installation resumed.", Now: now.Add(3 * time.Minute),
	})
	if err != nil || resumed.Kind != domain.ProjectWorkUpdateResumed || repo.projects[0].Status != domain.ProjectStatusInProgress {
		t.Fatalf("resume project: update=%+v project=%+v err=%v", resumed, repo.projects[0], err)
	}
	updates, err := repo.ListProjectWorkUpdates(context.Background(), "proj-1")
	if err != nil || len(updates) != 3 || updates[0].Kind != domain.ProjectWorkUpdateResumed {
		t.Fatalf("unexpected updates: %+v err=%v", updates, err)
	}
}

func TestMemoryStoreGuestWorkUpdateRequiresSelectedActiveProject(t *testing.T) {
	now := time.Date(2026, time.September, 20, 20, 0, 0, 0, time.UTC)
	repo := NewMemoryStore()
	repo.projects = []domain.Project{{ID: "proj-1", ContractorOrgID: "org-1", Status: domain.ProjectStatusInProgress}}
	repo.invites = []memoryWorkRequestInvite{{Invite: domain.WorkRequestInvite{ID: "invite-1", ExpiresAt: now.Add(time.Hour)}, TokenHash: "token-hash"}}
	repo.guestEstimates = []domain.GuestEstimate{{InviteID: "invite-1", Status: domain.GuestEstimateStatusApproved, AwardedProjectID: "proj-1"}}

	update, err := repo.CreateGuestProjectWorkUpdate(context.Background(), CreateGuestProjectWorkUpdateInput{
		TokenHash: "token-hash", Kind: domain.ProjectWorkUpdateBlocked, Summary: "Waiting for homeowner access to the garage.", Now: now,
	})
	if err != nil || update.ProjectID != "proj-1" || repo.projects[0].Status != domain.ProjectStatusBlocked {
		t.Fatalf("guest block update failed: update=%+v project=%+v err=%v", update, repo.projects[0], err)
	}
	_, err = repo.CreateGuestProjectWorkUpdate(context.Background(), CreateGuestProjectWorkUpdateInput{
		TokenHash: "token-hash", Kind: domain.ProjectWorkUpdateProgress, Summary: "Should not save while blocked.", Now: now.Add(time.Minute),
	})
	if err != ErrProjectUnavailable {
		t.Fatalf("expected blocked progress rejection, got %v", err)
	}
}
