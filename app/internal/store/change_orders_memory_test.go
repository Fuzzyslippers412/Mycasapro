package store

import (
	"context"
	"testing"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestMemoryStoreChangeOrderApprovalLifecycle(t *testing.T) {
	now := time.Date(2026, time.September, 20, 21, 0, 0, 0, time.UTC)
	repo := NewMemoryStore()
	repo.properties = []domain.Property{{ID: "prop-1", HomeownerUserID: "homeowner-1"}}
	repo.projects = []domain.Project{{ID: "proj-1", PropertyID: "prop-1", ContractorOrgID: "org-1", Status: domain.ProjectStatusInProgress}}
	repo.memberships = []organizationMembership{{OrganizationID: "org-1", UserID: "contractor-1"}}

	changeOrder, err := repo.CreateChangeOrder(context.Background(), CreateChangeOrderInput{
		ContractorUserID: "contractor-1", ProjectID: "proj-1", Summary: "Replace damaged strike plate",
		Reason:    "The hidden framing damage was discovered after removing the old lock.",
		LineItems: []ChangeOrderLineItemInput{{Label: "Additional labor", AmountCents: 12500}, {Label: "Strike plate", AmountCents: 3500}}, Now: now,
	})
	if err != nil {
		t.Fatalf("create change order: %v", err)
	}
	if changeOrder.Status != domain.ChangeOrderStatusProposed || changeOrder.TotalDeltaCents != 16000 || len(changeOrder.LineItems) != 2 {
		t.Fatalf("unexpected change order: %+v", changeOrder)
	}
	if _, err := repo.CreateChangeOrder(context.Background(), CreateChangeOrderInput{
		ContractorUserID: "contractor-1", ProjectID: "proj-1", Summary: "Another change", Reason: "Should wait.",
		LineItems: []ChangeOrderLineItemInput{{Label: "Labor", AmountCents: 1000}}, Now: now,
	}); err != ErrChangeOrderUnavailable {
		t.Fatalf("expected one pending change order, got %v", err)
	}
	if _, err := repo.CreateCompletionClaim(context.Background(), CreateCompletionClaimInput{
		ContractorUserID: "contractor-1", ProjectID: "proj-1", Summary: "Done", Now: now,
	}); err != ErrCompletionClaimUnavailable {
		t.Fatalf("expected pending change order to block completion, got %v", err)
	}

	approved, err := repo.DecideChangeOrder(context.Background(), DecideChangeOrderInput{
		HomeownerUserID: "homeowner-1", ProjectID: "proj-1", ChangeOrderID: changeOrder.ID,
		Decision: domain.ChangeOrderStatusApproved, DecisionNote: "Proceed.", Now: now.Add(time.Minute),
	})
	if err != nil || approved.Status != domain.ChangeOrderStatusApproved || approved.DecidedAt == nil {
		t.Fatalf("approve change order: %+v err=%v", approved, err)
	}
	if repo.projects[0].Status != domain.ProjectStatusInProgress {
		t.Fatalf("approval should not change project status: %+v", repo.projects[0])
	}
	orders, err := repo.ListChangeOrdersForProject(context.Background(), "proj-1")
	if err != nil || len(orders) != 1 || orders[0].Status != domain.ChangeOrderStatusApproved {
		t.Fatalf("list change orders: %+v err=%v", orders, err)
	}
}

func TestMemoryStoreGuestChangeOrderAndRejectionRules(t *testing.T) {
	now := time.Date(2026, time.September, 20, 21, 0, 0, 0, time.UTC)
	repo := NewMemoryStore()
	repo.properties = []domain.Property{{ID: "prop-1", HomeownerUserID: "homeowner-1"}}
	repo.projects = []domain.Project{{ID: "proj-1", PropertyID: "prop-1", ContractorOrgID: "org-1", Status: domain.ProjectStatusBlocked}}
	repo.invites = []memoryWorkRequestInvite{{Invite: domain.WorkRequestInvite{ID: "invite-1", ExpiresAt: now.Add(time.Hour)}, TokenHash: "token-hash"}}
	repo.guestEstimates = []domain.GuestEstimate{{InviteID: "invite-1", Status: domain.GuestEstimateStatusApproved, AwardedProjectID: "proj-1"}}

	changeOrder, err := repo.CreateGuestChangeOrder(context.Background(), CreateGuestChangeOrderInput{
		TokenHash: "token-hash", Summary: "Repair damaged jamb", Reason: "Damage blocks installation.",
		LineItems: []ChangeOrderLineItemInput{{Label: "Jamb repair", AmountCents: 21000}}, Now: now,
	})
	if err != nil || changeOrder.ProjectID != "proj-1" {
		t.Fatalf("guest change order: %+v err=%v", changeOrder, err)
	}
	if _, err := repo.DecideChangeOrder(context.Background(), DecideChangeOrderInput{
		HomeownerUserID: "homeowner-1", ProjectID: "proj-1", ChangeOrderID: changeOrder.ID,
		Decision: domain.ChangeOrderStatusRejected, Now: now.Add(time.Minute),
	}); err != ErrInvalidInput {
		t.Fatalf("expected rejection note requirement, got %v", err)
	}
	rejected, err := repo.DecideChangeOrder(context.Background(), DecideChangeOrderInput{
		HomeownerUserID: "homeowner-1", ProjectID: "proj-1", ChangeOrderID: changeOrder.ID,
		Decision: domain.ChangeOrderStatusRejected, DecisionNote: "Use the existing reinforced plate instead.", Now: now.Add(time.Minute),
	})
	if err != nil || rejected.Status != domain.ChangeOrderStatusRejected {
		t.Fatalf("reject guest change order: %+v err=%v", rejected, err)
	}
	if repo.projects[0].Status != domain.ProjectStatusBlocked {
		t.Fatalf("change-order decision should not resume work: %+v", repo.projects[0])
	}
}
