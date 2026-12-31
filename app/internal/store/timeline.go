package store

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func buildSyntheticTimeline(item domain.ProjectWorkspaceItem, estimates []domain.Estimate, appointments []domain.Appointment, invoices []domain.Invoice, messages []domain.ProjectMessage, completionClaims []domain.ProjectCompletionClaim, workUpdates []domain.ProjectWorkUpdate, changeOrders []domain.ChangeOrder, warranties []domain.ProjectWarranty) []domain.ProjectTimelineEvent {
	events := make([]domain.ProjectTimelineEvent, 0, 3+len(estimates)*2+len(appointments)+len(invoices)*2+len(messages)+len(completionClaims)*2+len(workUpdates)+len(changeOrders)*2+len(warranties))

	if item.WorkRequest != nil {
		events = append(events, domain.ProjectTimelineEvent{
			ID:          item.WorkRequest.ID + "-opened",
			EventType:   "work_request_opened",
			Title:       "Repair request opened",
			Description: item.WorkRequest.Title,
			CreatedAt:   item.WorkRequest.CreatedAt,
		})
	}

	events = append(events, domain.ProjectTimelineEvent{
		ID:          item.Project.ID + "-created",
		EventType:   "project_created",
		Title:       "Project created",
		Description: "The homeowner awarded the work and opened the shared project workspace.",
		CreatedAt:   item.Project.CreatedAt,
	})

	for _, estimate := range estimates {
		sentAt := estimate.CreatedAt
		if estimate.SentAt != nil {
			sentAt = *estimate.SentAt
		}

		events = append(events, domain.ProjectTimelineEvent{
			ID:          estimate.ID + "-sent",
			EventType:   "estimate_sent",
			Title:       "Estimate sent",
			Description: joinTimelineClause(estimate.Summary, formatEstimateMoney(estimate.TotalAmountCents)),
			CreatedAt:   sentAt,
		})

		// A replaced estimate that was approved first keeps its approval on record.
		replaced := estimate.Status == domain.EstimateStatusSuperseded && estimate.DecidedAt != nil
		if estimate.DecidedAt != nil && (estimate.Status == domain.EstimateStatusApproved || replaced && estimate.DecidedAt.Before(estimate.UpdatedAt)) {
			events = append(events, domain.ProjectTimelineEvent{
				ID:          estimate.ID + "-approved",
				EventType:   "estimate_approved",
				Title:       "Estimate approved",
				Description: defaultEstimateDecisionDescription(estimate.Notes, "Homeowner approved the estimate so scheduling and work can proceed."),
				CreatedAt:   *estimate.DecidedAt,
			})
		}

		if replaced {
			events = append(events, domain.ProjectTimelineEvent{
				ID:          estimate.ID + "-superseded",
				EventType:   "estimate_superseded",
				Title:       "Estimate replaced",
				Description: "Homeowner approved a different estimate for this project.",
				CreatedAt:   estimate.UpdatedAt,
			})
		}

		if estimate.Status == domain.EstimateStatusRejected && estimate.DecidedAt != nil {
			events = append(events, domain.ProjectTimelineEvent{
				ID:          estimate.ID + "-rejected",
				EventType:   "estimate_rejected",
				Title:       "Estimate declined",
				Description: defaultEstimateDecisionDescription(estimate.Notes, "Homeowner declined the estimate and the project needs a revised quote."),
				CreatedAt:   *estimate.DecidedAt,
			})
		}
	}

	for _, appointment := range appointments {
		proposalTitle := "Visit proposed"
		proposalType := "appointment_proposed"
		if appointment.Status == domain.AppointmentStatusScheduled && appointment.DecidedAt == nil {
			proposalTitle = "Visit scheduled"
			proposalType = "appointment_scheduled"
		}
		events = append(events, domain.ProjectTimelineEvent{
			ID:          appointment.ID + "-proposed",
			EventType:   proposalType,
			Title:       proposalTitle,
			Description: appointmentWindowDescription(appointment),
			CreatedAt:   appointment.CreatedAt,
		})
		if appointment.DecidedAt != nil && appointment.Status == domain.AppointmentStatusScheduled {
			events = append(events, domain.ProjectTimelineEvent{
				ID:          appointment.ID + "-confirmed",
				EventType:   "appointment_confirmed",
				Title:       "Visit confirmed",
				Description: defaultAppointmentDecisionDescription(appointment.DecisionNote, appointmentWindowDescription(appointment)),
				CreatedAt:   *appointment.DecidedAt,
			})
		}
		if appointment.DecidedAt != nil && appointment.Status == domain.AppointmentStatusDeclined {
			events = append(events, domain.ProjectTimelineEvent{
				ID:          appointment.ID + "-declined",
				EventType:   "appointment_declined",
				Title:       "Visit declined",
				Description: defaultAppointmentDecisionDescription(appointment.DecisionNote, "The homeowner asked for another time."),
				CreatedAt:   *appointment.DecidedAt,
			})
		}
		if appointment.CancelledAt != nil && appointment.Status == domain.AppointmentStatusCancelled {
			events = append(events, domain.ProjectTimelineEvent{
				ID:          appointment.ID + "-cancelled",
				EventType:   "appointment_cancelled",
				Title:       "Visit cancelled",
				Description: defaultAppointmentDecisionDescription(appointment.CancellationNote, "The visit was cancelled and needs a new time."),
				CreatedAt:   *appointment.CancelledAt,
			})
		}
	}

	for _, invoice := range invoices {
		events = append(events, domain.ProjectTimelineEvent{
			ID:          invoice.ID + "-issued",
			EventType:   "invoice_issued",
			Title:       "Invoice sent",
			Description: joinTimelineClause(invoice.Summary, formatEstimateMoney(invoice.AmountCents)),
			CreatedAt:   invoice.IssuedAt,
		})

		for _, payment := range invoice.Payments {
			events = append(events, domain.ProjectTimelineEvent{
				ID:          payment.ID + "-recorded",
				EventType:   "payment_recorded",
				Title:       "Payment recorded",
				Description: paymentTimelineDescription(payment),
				CreatedAt:   payment.PaidAt,
			})
		}

		if invoice.Status == domain.InvoiceStatusPaid && invoice.PaidAt != nil {
			events = append(events, domain.ProjectTimelineEvent{
				ID:          invoice.ID + "-paid",
				EventType:   "invoice_paid",
				Title:       "Invoice fully paid",
				Description: invoice.Summary + " is now settled in full.",
				CreatedAt:   *invoice.PaidAt,
			})
		}
	}

	for _, message := range messages {
		events = append(events, domain.ProjectTimelineEvent{
			ID:          message.ID + "-posted",
			EventType:   messageTimelineType(message),
			Title:       messageTimelineTitle(message),
			Description: timelineSnippet(message.Body),
			CreatedAt:   message.CreatedAt,
		})
	}

	for _, claim := range completionClaims {
		events = append(events, domain.ProjectTimelineEvent{
			ID:          claim.ID + "-submitted",
			EventType:   "completion_submitted",
			Title:       "Work submitted for review",
			Description: completionSubmissionDescription(claim),
			CreatedAt:   claim.CreatedAt,
		})
		if claim.DecidedAt == nil {
			continue
		}
		if claim.Status == domain.CompletionClaimStatusAccepted {
			events = append(events, domain.ProjectTimelineEvent{
				ID:          claim.ID + "-accepted",
				EventType:   "completion_accepted",
				Title:       "Work accepted",
				Description: defaultCompletionDecisionDescription(claim.DecisionNote, "The homeowner accepted the completed work."),
				CreatedAt:   *claim.DecidedAt,
			})
		}
		if claim.Status == domain.CompletionClaimStatusRejected {
			events = append(events, domain.ProjectTimelineEvent{
				ID:          claim.ID + "-rejected",
				EventType:   "completion_rejected",
				Title:       "More work requested",
				Description: defaultCompletionDecisionDescription(claim.DecisionNote, "The homeowner returned the project for follow-up work."),
				CreatedAt:   *claim.DecidedAt,
			})
		}
	}

	if item.Project.StartedAt != nil {
		events = append(events, domain.ProjectTimelineEvent{
			ID:          item.Project.ID + "-started",
			EventType:   "work_started",
			Title:       "Work started",
			Description: "The contractor marked the approved work as in progress.",
			CreatedAt:   *item.Project.StartedAt,
		})
	}

	for _, update := range workUpdates {
		title := "Progress update"
		eventType := "work_progress"
		if update.Kind == domain.ProjectWorkUpdateBlocked {
			title = "Work blocked"
			eventType = "work_blocked"
		}
		if update.Kind == domain.ProjectWorkUpdateResumed {
			title = "Work resumed"
			eventType = "work_resumed"
		}
		events = append(events, domain.ProjectTimelineEvent{
			ID: update.ID + "-recorded", EventType: eventType, Title: title,
			Description: update.Summary, CreatedAt: update.CreatedAt,
		})
	}

	for _, changeOrder := range changeOrders {
		events = append(events, domain.ProjectTimelineEvent{
			ID: changeOrder.ID + "-proposed", EventType: "change_order_proposed", Title: "Change order proposed",
			Description: joinTimelineClause(changeOrder.Summary, formatEstimateMoney(changeOrder.TotalDeltaCents)), CreatedAt: changeOrder.CreatedAt,
		})
		if changeOrder.DecidedAt == nil {
			continue
		}
		if changeOrder.Status == domain.ChangeOrderStatusApproved {
			events = append(events, domain.ProjectTimelineEvent{
				ID: changeOrder.ID + "-approved", EventType: "change_order_approved", Title: "Change order approved",
				Description: defaultChangeOrderDecisionDescription(changeOrder.DecisionNote, "The added scope was approved."), CreatedAt: *changeOrder.DecidedAt,
			})
		}
		if changeOrder.Status == domain.ChangeOrderStatusRejected {
			events = append(events, domain.ProjectTimelineEvent{
				ID: changeOrder.ID + "-rejected", EventType: "change_order_rejected", Title: "Change order declined",
				Description: defaultChangeOrderDecisionDescription(changeOrder.DecisionNote, "The added scope was declined."), CreatedAt: *changeOrder.DecidedAt,
			})
		}
	}

	for _, warranty := range warranties {
		description := strings.TrimSpace(warranty.Terms)
		if warranty.ExpiresAt != nil {
			description = joinTimelineClause(warranty.Terms, "coverage ends "+warranty.ExpiresAt.Local().Format("Jan 2, 2006"))
		}
		events = append(events, domain.ProjectTimelineEvent{
			ID: warranty.ID + "-issued", EventType: "warranty_issued", Title: warranty.Title,
			Description: description, CreatedAt: warranty.CreatedAt,
		})
	}

	events = append(events, domain.ProjectTimelineEvent{
		ID:          item.Project.ID + "-status",
		EventType:   "project_status",
		Title:       "Current status",
		Description: strings.ReplaceAll(string(item.Project.Status), "_", " "),
		CreatedAt:   inferProjectStatusTime(item, estimates, workUpdates),
	})

	slices.SortFunc(events, func(a, b domain.ProjectTimelineEvent) int {
		if compare := a.CreatedAt.Compare(b.CreatedAt); compare != 0 {
			return compare
		}
		return strings.Compare(a.ID, b.ID)
	})

	return events
}

func inferProjectStatusTime(item domain.ProjectWorkspaceItem, estimates []domain.Estimate, workUpdates []domain.ProjectWorkUpdate) time.Time {
	if len(workUpdates) > 0 && (item.Project.Status == domain.ProjectStatusInProgress || item.Project.Status == domain.ProjectStatusBlocked) {
		return workUpdates[0].CreatedAt
	}
	if item.Project.StartedAt != nil && item.Project.Status == domain.ProjectStatusInProgress {
		return *item.Project.StartedAt
	}
	if item.Project.Status == domain.ProjectStatusApproved {
		for _, estimate := range estimates {
			if estimate.Status == domain.EstimateStatusApproved && estimate.DecidedAt != nil {
				return *estimate.DecidedAt
			}
		}
	}
	return item.Project.CreatedAt
}

func defaultEstimateDecisionDescription(notes string, fallback string) string {
	notes = strings.TrimSpace(notes)
	if notes == "" {
		return fallback
	}
	return notes
}

func formatEstimateMoney(cents int64) string {
	return fmt.Sprintf("$%.2f", float64(cents)/100)
}

func paymentTimelineDescription(payment domain.Payment) string {
	base := "Homeowner payment recorded for " + formatEstimateMoney(payment.AmountCents) + "."
	if strings.TrimSpace(payment.Note) == "" {
		return base
	}
	return base + " " + strings.TrimSpace(payment.Note)
}

func messageTimelineType(message domain.ProjectMessage) string {
	if message.Visibility == domain.MessageVisibilityInternal {
		return "internal_note_added"
	}
	return "message_posted"
}

func messageTimelineTitle(message domain.ProjectMessage) string {
	if message.Visibility == domain.MessageVisibilityInternal {
		return "Internal note added"
	}
	return roleLabel(message.AuthorRole) + " posted an update"
}

func timelineSnippet(body string) string {
	body = strings.TrimSpace(body)
	runes := []rune(body)
	if len(runes) <= 120 {
		return body
	}
	return string(runes[:117]) + "..."
}

func roleLabel(role domain.Role) string {
	switch role {
	case domain.RoleHomeowner:
		return "Homeowner"
	case domain.RoleContractor, domain.RoleContractorAdmin, domain.RoleCrewMember:
		return "Contractor"
	default:
		return "User"
	}
}

func appointmentWindowDescription(appointment domain.Appointment) string {
	return fmt.Sprintf(
		"%s to %s",
		appointment.StartsAt.Local().Format("Jan 2, 3:04 PM"),
		appointment.EndsAt.Local().Format("Jan 2, 3:04 PM"),
	)
}

func defaultAppointmentDecisionDescription(note string, fallback string) string {
	if value := strings.TrimSpace(note); value != "" {
		return value
	}
	return fallback
}

func defaultCompletionDecisionDescription(note string, fallback string) string {
	if value := strings.TrimSpace(note); value != "" {
		return value
	}
	return fallback
}

func defaultChangeOrderDecisionDescription(note string, fallback string) string {
	if value := strings.TrimSpace(note); value != "" {
		return value
	}
	return fallback
}

func joinTimelineClause(lead string, tail string) string {
	clean := strings.TrimRight(strings.TrimSpace(lead), ".")
	if clean == "" {
		return tail
	}
	return clean + ", " + tail
}

func completionSubmissionDescription(claim domain.ProjectCompletionClaim) string {
	description := strings.TrimSpace(claim.Summary)
	if len(claim.Attachments) == 0 {
		return description
	}
	label := "evidence files attached"
	if len(claim.Attachments) == 1 {
		label = "evidence file attached"
	}
	return joinTimelineClause(description, fmt.Sprintf("%d %s", len(claim.Attachments), label))
}
