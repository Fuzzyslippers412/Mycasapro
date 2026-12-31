package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) GetHomeownerDashboard(ctx context.Context, homeownerUserID string) (domain.HomeownerDashboard, error) {
	properties, err := s.ListProperties(ctx, homeownerUserID)
	if err != nil {
		return domain.HomeownerDashboard{}, err
	}
	workRequests, err := s.ListWorkRequests(ctx, homeownerUserID)
	if err != nil {
		return domain.HomeownerDashboard{}, err
	}
	projects, err := s.ListProjectsForHomeowner(ctx, homeownerUserID)
	if err != nil {
		return domain.HomeownerDashboard{}, err
	}
	activeProjects, projectHistory := partitionProjectWorkspace(projects)

	summary := domain.DashboardSummary{
		PropertyCount:           len(properties),
		ScheduledVisitCount:     0,
		ActiveProjectCount:      len(activeProjects),
		CompletedProjectCount:   completedProjectCount(projectHistory),
		OutstandingInvoiceCount: 0,
		OutstandingAmountCents:  0,
		RequestsByStatus:        map[string]int{},
		OpenRepairCount:         len(activeProjects),
	}
	upcomingVisits := make([]domain.DashboardUpcomingVisit, 0)
	openInvoices := make([]domain.DashboardOpenInvoice, 0)
	pendingApprovals := make([]domain.DashboardPendingApproval, 0)

	for _, workRequest := range workRequests {
		summary.RequestsByStatus[string(workRequest.Status)]++
		switch workRequest.Status {
		case domain.WorkRequestStatusQuoted:
			summary.PendingApprovalCount++
			summary.OpenRepairCount++
			pendingApprovals = append(pendingApprovals, domain.DashboardPendingApproval{
				Kind:          "guest_estimate",
				PropertyID:    workRequest.PropertyID,
				WorkRequestID: workRequest.ID,
				Title:         workRequest.Title,
			})
		case domain.WorkRequestStatusDeclined, domain.WorkRequestStatusConverted:
		default:
			summary.OpenRepairCount++
		}
	}

	s.mu.RLock()
	now := time.Now().UTC()
	for _, project := range activeProjects {
		latest, ok := s.latestEstimateForProjectLocked(project.Project.ID)
		if ok && latest.Status == domain.EstimateStatusSent {
			summary.PendingApprovalCount++
			pendingApprovals = append(pendingApprovals, domain.DashboardPendingApproval{
				Kind:       "estimate",
				PropertyID: project.Project.PropertyID,
				ProjectID:  project.Project.ID,
				Title:      project.Project.Title,
			})
		}
		for _, changeOrder := range s.listChangeOrdersForProjectLocked(project.Project.ID) {
			if changeOrder.Status == domain.ChangeOrderStatusProposed {
				summary.PendingApprovalCount++
				pendingApprovals = append(pendingApprovals, domain.DashboardPendingApproval{
					Kind:       "change_order",
					PropertyID: project.Project.PropertyID,
					ProjectID:  project.Project.ID,
					Title:      changeOrder.Summary,
				})
			}
		}
		for _, appointment := range s.listAppointmentsForProjectLocked(project.Project.ID) {
			switch appointment.Status {
			case domain.AppointmentStatusProposed:
				summary.PendingApprovalCount++
				pendingApprovals = append(pendingApprovals, domain.DashboardPendingApproval{
					Kind:       "appointment",
					PropertyID: project.Project.PropertyID,
					ProjectID:  project.Project.ID,
					Title:      appointment.Title,
				})
			case domain.AppointmentStatusScheduled:
				if appointment.EndsAt.Before(now) {
					continue
				}
				summary.ScheduledVisitCount++
				upcomingVisits = append(upcomingVisits, domain.DashboardUpcomingVisit{
					AppointmentID: appointment.ID,
					ProjectID:     project.Project.ID,
					PropertyID:    project.Project.PropertyID,
					ProjectTitle:  project.Project.Title,
					Title:         appointment.Title,
					StartsAt:      appointment.StartsAt,
					EndsAt:        appointment.EndsAt,
				})
			}
		}
		for _, invoice := range s.listInvoicesForProjectLocked(project.Project.ID) {
			if invoice.OutstandingAmountCents > 0 {
				summary.OutstandingInvoiceCount++
				summary.OutstandingAmountCents += invoice.OutstandingAmountCents
				openInvoices = append(openInvoices, domain.DashboardOpenInvoice{
					InvoiceID:              invoice.ID,
					ProjectID:              project.Project.ID,
					PropertyID:             project.Project.PropertyID,
					ProjectTitle:           project.Project.Title,
					Summary:                invoice.Summary,
					OutstandingAmountCents: invoice.OutstandingAmountCents,
					DueAt:                  invoice.DueAt,
				})
			}
		}
		if project.Project.Status == domain.ProjectStatusCompletionReview {
			summary.PendingApprovalCount++
			pendingApprovals = append(pendingApprovals, domain.DashboardPendingApproval{
				Kind:       "completion",
				PropertyID: project.Project.PropertyID,
				ProjectID:  project.Project.ID,
				Title:      project.Project.Title,
			})
		}
	}
	for _, project := range projectHistory {
		for _, invoice := range s.listInvoicesForProjectLocked(project.Project.ID) {
			if invoice.OutstandingAmountCents > 0 {
				summary.OutstandingInvoiceCount++
				summary.OutstandingAmountCents += invoice.OutstandingAmountCents
				openInvoices = append(openInvoices, domain.DashboardOpenInvoice{
					InvoiceID:              invoice.ID,
					ProjectID:              project.Project.ID,
					PropertyID:             project.Project.PropertyID,
					ProjectTitle:           project.Project.Title,
					Summary:                invoice.Summary,
					OutstandingAmountCents: invoice.OutstandingAmountCents,
					DueAt:                  invoice.DueAt,
				})
			}
		}
	}
	s.mu.RUnlock()

	sortDashboardDetails(upcomingVisits, openInvoices)

	return domain.HomeownerDashboard{
		HomeownerUserID:  homeownerUserID,
		Summary:          summary,
		Properties:       properties,
		WorkRequests:     workRequests,
		ActiveProjects:   activeProjects,
		ProjectHistory:   projectHistory,
		UpcomingVisits:   upcomingVisits,
		OpenInvoices:     openInvoices,
		PendingApprovals: pendingApprovals,
	}, nil
}

func (s *PostgresStore) GetHomeownerDashboard(ctx context.Context, homeownerUserID string) (domain.HomeownerDashboard, error) {
	properties, err := s.ListProperties(ctx, homeownerUserID)
	if err != nil {
		return domain.HomeownerDashboard{}, err
	}
	workRequests, err := s.ListWorkRequests(ctx, homeownerUserID)
	if err != nil {
		return domain.HomeownerDashboard{}, err
	}
	projects, err := s.ListProjectsForHomeowner(ctx, homeownerUserID)
	if err != nil {
		return domain.HomeownerDashboard{}, err
	}
	activeProjects, projectHistory := partitionProjectWorkspace(projects)

	summary := domain.DashboardSummary{
		PropertyCount:           len(properties),
		ScheduledVisitCount:     0,
		ActiveProjectCount:      len(activeProjects),
		CompletedProjectCount:   completedProjectCount(projectHistory),
		OutstandingInvoiceCount: 0,
		OutstandingAmountCents:  0,
		RequestsByStatus:        map[string]int{},
		OpenRepairCount:         len(activeProjects),
	}
	upcomingVisits := make([]domain.DashboardUpcomingVisit, 0)
	openInvoices := make([]domain.DashboardOpenInvoice, 0)
	pendingApprovals := make([]domain.DashboardPendingApproval, 0)

	for _, workRequest := range workRequests {
		summary.RequestsByStatus[string(workRequest.Status)]++
		switch workRequest.Status {
		case domain.WorkRequestStatusQuoted:
			summary.PendingApprovalCount++
			summary.OpenRepairCount++
			pendingApprovals = append(pendingApprovals, domain.DashboardPendingApproval{
				Kind:          "guest_estimate",
				PropertyID:    workRequest.PropertyID,
				WorkRequestID: workRequest.ID,
				Title:         workRequest.Title,
			})
		case domain.WorkRequestStatusDeclined, domain.WorkRequestStatusConverted:
		default:
			summary.OpenRepairCount++
		}
	}

	now := time.Now().UTC()
	for _, project := range activeProjects {
		latest, ok, err := s.latestEstimateForProject(ctx, project.Project.ID)
		if err != nil {
			return domain.HomeownerDashboard{}, err
		}
		if ok && latest.Status == domain.EstimateStatusSent {
			summary.PendingApprovalCount++
			pendingApprovals = append(pendingApprovals, domain.DashboardPendingApproval{
				Kind:       "estimate",
				PropertyID: project.Project.PropertyID,
				ProjectID:  project.Project.ID,
				Title:      project.Project.Title,
			})
		}
		changeOrders, err := s.ListChangeOrdersForProject(ctx, project.Project.ID)
		if err != nil {
			return domain.HomeownerDashboard{}, err
		}
		for _, changeOrder := range changeOrders {
			if changeOrder.Status == domain.ChangeOrderStatusProposed {
				summary.PendingApprovalCount++
				pendingApprovals = append(pendingApprovals, domain.DashboardPendingApproval{
					Kind:       "change_order",
					PropertyID: project.Project.PropertyID,
					ProjectID:  project.Project.ID,
					Title:      changeOrder.Summary,
				})
			}
		}
		appointments, err := s.ListAppointmentsForProject(ctx, project.Project.ID)
		if err != nil {
			return domain.HomeownerDashboard{}, err
		}
		for _, appointment := range appointments {
			switch appointment.Status {
			case domain.AppointmentStatusProposed:
				summary.PendingApprovalCount++
				pendingApprovals = append(pendingApprovals, domain.DashboardPendingApproval{
					Kind:       "appointment",
					PropertyID: project.Project.PropertyID,
					ProjectID:  project.Project.ID,
					Title:      appointment.Title,
				})
			case domain.AppointmentStatusScheduled:
				if appointment.EndsAt.Before(now) {
					continue
				}
				summary.ScheduledVisitCount++
				upcomingVisits = append(upcomingVisits, domain.DashboardUpcomingVisit{
					AppointmentID: appointment.ID,
					ProjectID:     project.Project.ID,
					PropertyID:    project.Project.PropertyID,
					ProjectTitle:  project.Project.Title,
					Title:         appointment.Title,
					StartsAt:      appointment.StartsAt,
					EndsAt:        appointment.EndsAt,
				})
			}
		}
		invoices, err := s.ListInvoicesForProject(ctx, project.Project.ID)
		if err != nil {
			return domain.HomeownerDashboard{}, err
		}
		for _, invoice := range invoices {
			if invoice.OutstandingAmountCents > 0 {
				summary.OutstandingInvoiceCount++
				summary.OutstandingAmountCents += invoice.OutstandingAmountCents
				openInvoices = append(openInvoices, domain.DashboardOpenInvoice{
					InvoiceID:              invoice.ID,
					ProjectID:              project.Project.ID,
					PropertyID:             project.Project.PropertyID,
					ProjectTitle:           project.Project.Title,
					Summary:                invoice.Summary,
					OutstandingAmountCents: invoice.OutstandingAmountCents,
					DueAt:                  invoice.DueAt,
				})
			}
		}
		if project.Project.Status == domain.ProjectStatusCompletionReview {
			summary.PendingApprovalCount++
			pendingApprovals = append(pendingApprovals, domain.DashboardPendingApproval{
				Kind:       "completion",
				PropertyID: project.Project.PropertyID,
				ProjectID:  project.Project.ID,
				Title:      project.Project.Title,
			})
		}
	}
	for _, project := range projectHistory {
		invoices, err := s.ListInvoicesForProject(ctx, project.Project.ID)
		if err != nil {
			return domain.HomeownerDashboard{}, err
		}
		for _, invoice := range invoices {
			if invoice.OutstandingAmountCents > 0 {
				summary.OutstandingInvoiceCount++
				summary.OutstandingAmountCents += invoice.OutstandingAmountCents
				openInvoices = append(openInvoices, domain.DashboardOpenInvoice{
					InvoiceID:              invoice.ID,
					ProjectID:              project.Project.ID,
					PropertyID:             project.Project.PropertyID,
					ProjectTitle:           project.Project.Title,
					Summary:                invoice.Summary,
					OutstandingAmountCents: invoice.OutstandingAmountCents,
					DueAt:                  invoice.DueAt,
				})
			}
		}
	}

	sortDashboardDetails(upcomingVisits, openInvoices)

	return domain.HomeownerDashboard{
		HomeownerUserID:  homeownerUserID,
		Summary:          summary,
		Properties:       properties,
		WorkRequests:     workRequests,
		ActiveProjects:   activeProjects,
		ProjectHistory:   projectHistory,
		UpcomingVisits:   upcomingVisits,
		OpenInvoices:     openInvoices,
		PendingApprovals: pendingApprovals,
	}, nil
}

func (s *PostgresStore) enrichProjectList(ctx context.Context, items []domain.ProjectWorkspaceItem) ([]domain.ProjectWorkspaceItem, error) {
	for index := range items {
		if err := s.enrichProjectContractor(ctx, &items[index]); err != nil {
			return nil, err
		}
	}
	return items, nil
}

func (s *PostgresStore) enrichProjectContractor(ctx context.Context, item *domain.ProjectWorkspaceItem) error {
	if item == nil || strings.TrimSpace(item.Project.ContractorOrgID) == "" {
		return nil
	}
	var name string
	var email string
	err := s.db.QueryRowContext(ctx, `
		select
			o.name,
			coalesce(
				(select ge.email from guest_estimates ge where ge.awarded_project_id = $2 and ge.email <> '' limit 1),
				(select u.email from organization_members om join users u on u.id = om.user_id where om.organization_id = o.id limit 1),
				''
			)
		from organizations o
		where o.id = $1
	`, item.Project.ContractorOrgID, item.Project.ID).Scan(&name, &email)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	item.ContractorName = name
	item.ContractorEmail = email
	return nil
}

func sortDashboardDetails(visits []domain.DashboardUpcomingVisit, invoices []domain.DashboardOpenInvoice) {
	slices.SortFunc(visits, func(a, b domain.DashboardUpcomingVisit) int {
		return a.StartsAt.Compare(b.StartsAt)
	})
	slices.SortFunc(invoices, func(a, b domain.DashboardOpenInvoice) int {
		return a.DueAt.Compare(b.DueAt)
	})
}
