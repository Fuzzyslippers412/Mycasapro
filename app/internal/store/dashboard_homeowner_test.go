package store

import (
	"context"
	"testing"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/testdb"
)

func TestHomeownerDashboardDetailsPerProperty(t *testing.T) {
	var repo Store
	if testdb.Enabled() {
		db := testdb.Open(t)
		testdb.DropUserForeignKeys(t, db)
		repo = NewPostgresStore(db)
	} else {
		repo = NewMemoryStore()
	}
	ctx := context.Background()

	homeowner, err := repo.CreateUser(ctx, CreateUserInput{
		Email: "multi-home@example.test", DisplayName: "Multi Home", Role: domain.RoleHomeowner, PasswordHash: "hash",
	})
	if err != nil {
		t.Fatalf("create homeowner: %v", err)
	}
	contractor, err := repo.CreateUser(ctx, CreateUserInput{
		Email: "pro-detail@example.test", DisplayName: "Cedar Pro", Role: domain.RoleContractor, PasswordHash: "hash",
	})
	if err != nil {
		t.Fatalf("create contractor: %v", err)
	}
	org, err := repo.CreateOrganization(ctx, CreateOrganizationInput{ContractorUserID: contractor.ID, Name: "Cedar Plumbing"})
	if err != nil {
		t.Fatalf("create org: %v", err)
	}

	homeA, err := repo.CreateProperty(ctx, CreatePropertyInput{
		HomeownerUserID: homeowner.ID, Label: "Main House", AddressLine1: "100 Main St", City: "Seattle", Region: "WA", PostalCode: "98101",
	})
	if err != nil {
		t.Fatalf("create homeA: %v", err)
	}
	homeB, err := repo.CreateProperty(ctx, CreatePropertyInput{
		HomeownerUserID: homeowner.ID, Label: "Cabin", AddressLine1: "200 Pine Rd", City: "Leavenworth", Region: "WA", PostalCode: "98826",
	})
	if err != nil {
		t.Fatalf("create homeB: %v", err)
	}

	reqA, err := repo.CreateWorkRequest(ctx, CreateWorkRequestInput{
		HomeownerUserID: homeowner.ID, PropertyID: homeA.ID, Title: "Water heater check", Category: "plumbing", Area: "Basement", Urgency: "medium", Description: "Inspect anode rod.", Visibility: domain.WorkRequestVisibilityQualifiedMarketplace,
	})
	if err != nil {
		t.Fatalf("create reqA: %v", err)
	}
	interest, err := repo.CreateOpportunityInterest(ctx, CreateOpportunityInterestInput{
		ContractorUserID: contractor.ID, OrganizationID: org.ID, WorkRequestID: reqA.ID,
	})
	if err != nil {
		t.Fatalf("create interest: %v", err)
	}
	projA, err := repo.AwardOpportunityInterest(ctx, AwardOpportunityInterestInput{
		HomeownerUserID: homeowner.ID, WorkRequestID: reqA.ID, InterestID: interest.ID,
	})
	if err != nil {
		t.Fatalf("award projA: %v", err)
	}

	est, err := repo.CreateEstimate(ctx, CreateEstimateInput{
		ContractorUserID: contractor.ID, ProjectID: projA.ID, Summary: "Anode service",
		LineItems: []EstimateLineItemInput{{Label: "Labor and rod", AmountCents: 32500}},
	})
	if err != nil {
		t.Fatalf("create estimate: %v", err)
	}
	if _, err := repo.ApproveEstimate(ctx, homeowner.ID, projA.ID, est.ID); err != nil {
		t.Fatalf("approve estimate: %v", err)
	}

	starts := time.Now().UTC().Add(24 * time.Hour)
	apt, err := repo.CreateAppointment(ctx, CreateAppointmentInput{
		ContractorUserID: contractor.ID, ProjectID: projA.ID, Title: "Morning service visit",
		StartsAt: starts, EndsAt: starts.Add(2 * time.Hour),
	})
	if err != nil {
		t.Fatalf("create appointment: %v", err)
	}
	if _, err := repo.DecideAppointment(ctx, DecideAppointmentInput{
		HomeownerUserID: homeowner.ID, ProjectID: projA.ID, AppointmentID: apt.ID, Decision: domain.AppointmentStatusScheduled,
	}); err != nil {
		t.Fatalf("confirm appointment: %v", err)
	}

	if _, err := repo.CreateInvoice(ctx, CreateInvoiceInput{
		ContractorUserID: contractor.ID, ProjectID: projA.ID, Summary: "Service invoice",
		AmountCents: 32500, DueAt: starts.Add(48 * time.Hour),
		Allocations: []InvoiceAllocationInput{{SourceType: domain.InvoiceScopeEstimate, SourceID: est.ID, AmountCents: 32500}},
	}); err != nil {
		t.Fatalf("create invoice: %v", err)
	}

	dashboard, err := repo.GetHomeownerDashboard(ctx, homeowner.ID)
	if err != nil {
		t.Fatalf("get dashboard: %v", err)
	}
	if dashboard.Summary.OutstandingAmountCents != 32500 {
		t.Fatalf("expected 32500 outstanding cents, got %d", dashboard.Summary.OutstandingAmountCents)
	}
	if len(dashboard.UpcomingVisits) != 1 || dashboard.UpcomingVisits[0].PropertyID != homeA.ID || dashboard.UpcomingVisits[0].ProjectID != projA.ID {
		t.Fatalf("unexpected upcoming visits: %+v", dashboard.UpcomingVisits)
	}
	if len(dashboard.OpenInvoices) != 1 || dashboard.OpenInvoices[0].PropertyID != homeA.ID || dashboard.OpenInvoices[0].OutstandingAmountCents != 32500 {
		t.Fatalf("unexpected open invoices: %+v", dashboard.OpenInvoices)
	}
	for _, visit := range dashboard.UpcomingVisits {
		if visit.PropertyID == homeB.ID {
			t.Fatalf("homeB should have zero visits, got %+v", visit)
		}
	}
	if len(dashboard.ActiveProjects) != 1 || dashboard.ActiveProjects[0].ContractorName != "Cedar Plumbing" || dashboard.ActiveProjects[0].ContractorEmail != "pro-detail@example.test" {
		t.Fatalf("expected contractor name/email on active project, got %+v", dashboard.ActiveProjects)
	}
	homeProjects, err := repo.ListProjectsForHomeowner(ctx, homeowner.ID)
	if err != nil || len(homeProjects) != 1 || homeProjects[0].ContractorName != "Cedar Plumbing" || homeProjects[0].ContractorEmail != "pro-detail@example.test" {
		t.Fatalf("expected contractor enrichment on ListProjectsForHomeowner, got err=%v items=%+v", err, homeProjects)
	}
	contractorProjects, err := repo.ListProjectsForContractor(ctx, contractor.ID)
	if err != nil || len(contractorProjects) != 1 || contractorProjects[0].ContractorName != "Cedar Plumbing" || contractorProjects[0].ContractorEmail != "pro-detail@example.test" {
		t.Fatalf("expected contractor enrichment on ListProjectsForContractor, got err=%v items=%+v", err, contractorProjects)
	}
	contractorDash, err := repo.GetContractorDashboard(ctx, contractor.ID)
	if err != nil || len(contractorDash.ActiveProjects) != 1 || contractorDash.ActiveProjects[0].ContractorName != "Cedar Plumbing" {
		t.Fatalf("expected contractor enrichment on GetContractorDashboard, got err=%v items=%+v", err, contractorDash.ActiveProjects)
	}

	if _, err := repo.StartProjectWork(ctx, StartProjectWorkInput{ContractorUserID: contractor.ID, ProjectID: projA.ID}); err != nil {
		t.Fatalf("start project work: %v", err)
	}
	if _, err := repo.CreateChangeOrder(ctx, CreateChangeOrderInput{
		ContractorUserID: contractor.ID, ProjectID: projA.ID, Summary: "Replace shutoff valve",
		Reason: "Existing valve seizes.", LineItems: []ChangeOrderLineItemInput{{Label: "Valve and labor", AmountCents: 9500}},
	}); err != nil {
		t.Fatalf("create change order: %v", err)
	}
	dashboardAfterChange, err := repo.GetHomeownerDashboard(ctx, homeowner.ID)
	if err != nil {
		t.Fatalf("get dashboard after change order: %v", err)
	}
	if dashboardAfterChange.Summary.PendingApprovalCount != 1 || len(dashboardAfterChange.PendingApprovals) != 1 || dashboardAfterChange.PendingApprovals[0].Kind != "change_order" {
		t.Fatalf("expected proposed change order in pending approvals, got count=%d items=%+v", dashboardAfterChange.Summary.PendingApprovalCount, dashboardAfterChange.PendingApprovals)
	}
}
