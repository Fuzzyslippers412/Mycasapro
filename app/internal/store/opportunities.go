package store

import (
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func normalizedWorkRequestVisibility(visibility domain.WorkRequestVisibility) domain.WorkRequestVisibility {
	if visibility == "" {
		return domain.WorkRequestVisibilityPrivate
	}
	return visibility
}

func isHomeownerSelectableVisibility(visibility domain.WorkRequestVisibility) bool {
	switch visibility {
	case domain.WorkRequestVisibilityPrivate,
		domain.WorkRequestVisibilityInviteOnly,
		domain.WorkRequestVisibilityQualifiedMarketplace:
		return true
	default:
		return false
	}
}

func isWorkRequestAvailable(workRequest domain.WorkRequest) bool {
	return workRequest.Status != domain.WorkRequestStatusConverted &&
		workRequest.Status != domain.WorkRequestStatusDeclined &&
		workRequest.Visibility != domain.WorkRequestVisibilityAwarded &&
		workRequest.Visibility != domain.WorkRequestVisibilityClosed
}

func opportunityProperty(property domain.Property) domain.OpportunityProperty {
	return domain.OpportunityProperty{
		Label:       property.Label,
		City:        property.City,
		Region:      property.Region,
		CountryCode: property.CountryCode,
	}
}

func (s *MemoryStore) revokeCompetingInvitesLocked(workRequestID string, keepInviteID string, now time.Time) {
	for index := range s.invites {
		invite := &s.invites[index].Invite
		if invite.WorkRequestID != workRequestID || invite.ID == keepInviteID || invite.RevokedAt != nil {
			continue
		}
		revokedAt := now.UTC()
		invite.RevokedAt = &revokedAt
		if invite.DeliveryStatus == domain.EmailDeliveryQueued || invite.DeliveryStatus == domain.EmailDeliveryProcessing {
			invite.DeliveryStatus = domain.EmailDeliveryCanceled
		}
		for outboxIndex := range s.emailOutbox {
			notification := &s.emailOutbox[outboxIndex]
			if notification.AggregateID == invite.ID && (notification.DeliveryStatus == domain.EmailDeliveryQueued || notification.DeliveryStatus == domain.EmailDeliveryProcessing) {
				notification.DeliveryStatus = domain.EmailDeliveryCanceled
				notification.LockedUntil = nil
				notification.LastError = "another contractor was selected"
				notification.TextBody = ""
				notification.HTMLBody = ""
			}
		}
	}
}
