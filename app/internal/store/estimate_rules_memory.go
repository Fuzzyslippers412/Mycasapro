package store

import (
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) supersedeEstimatesLocked(projectID string, keepEstimateID string, now time.Time) {
	for index := range s.estimates {
		estimate := &s.estimates[index]
		if estimate.ProjectID != projectID || estimate.ID == keepEstimateID ||
			(estimate.Status != domain.EstimateStatusSent && estimate.Status != domain.EstimateStatusApproved) {
			continue
		}
		estimate.Status = domain.EstimateStatusSuperseded
		estimate.UpdatedAt = now
		if estimate.DecidedAt == nil {
			decidedAt := now
			estimate.DecidedAt = &decidedAt
		}
	}
}

func (s *MemoryStore) hasApprovedEstimateLocked(projectID string) bool {
	for _, estimate := range s.estimates {
		if estimate.ProjectID == projectID && estimate.Status == domain.EstimateStatusApproved {
			return true
		}
	}
	return false
}

func (s *MemoryStore) hasUpcomingVisitLocked(projectID string, now time.Time) bool {
	for _, appointment := range s.appointments {
		if appointment.ProjectID == projectID && appointment.Status == domain.AppointmentStatusScheduled && !appointment.EndsAt.Before(now) {
			return true
		}
	}
	return false
}
