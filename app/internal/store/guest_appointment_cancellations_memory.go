package store

import (
	"context"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) CancelGuestAppointment(_ context.Context, input CancelGuestAppointmentInput) (domain.Appointment, error) {
	input.TokenHash = strings.TrimSpace(input.TokenHash)
	input.AppointmentID = strings.TrimSpace(input.AppointmentID)
	input.Note = strings.TrimSpace(input.Note)
	if input.TokenHash == "" || input.AppointmentID == "" {
		return domain.Appointment{}, ErrInvalidInput
	}
	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	stored, err := s.activeInviteByHashLocked(input.TokenHash, now)
	if err != nil {
		return domain.Appointment{}, err
	}
	projectIndex := -1
	for _, estimate := range s.guestEstimates {
		if estimate.InviteID != stored.Invite.ID || estimate.Status != domain.GuestEstimateStatusApproved || estimate.AwardedProjectID == "" {
			continue
		}
		for index := range s.projects {
			if s.projects[index].ID == estimate.AwardedProjectID {
				projectIndex = index
				break
			}
		}
		break
	}
	if projectIndex < 0 {
		return domain.Appointment{}, ErrAppointmentUnavailable
	}
	project := s.projects[projectIndex]
	appointmentIndex := -1
	for index := range s.appointments {
		if s.appointments[index].ID == input.AppointmentID && s.appointments[index].ProjectID == project.ID {
			appointmentIndex = index
			break
		}
	}
	if appointmentIndex < 0 {
		return domain.Appointment{}, ErrAppointmentNotFound
	}
	previousStatus := s.appointments[appointmentIndex].Status
	if previousStatus != domain.AppointmentStatusProposed && previousStatus != domain.AppointmentStatusScheduled {
		return domain.Appointment{}, ErrAppointmentUnavailable
	}

	s.appointments[appointmentIndex].Status = domain.AppointmentStatusCancelled
	s.appointments[appointmentIndex].CancellationNote = input.Note
	s.appointments[appointmentIndex].UpdatedAt = now
	s.appointments[appointmentIndex].CancelledAt = &now
	if previousStatus == domain.AppointmentStatusScheduled && project.Status == domain.ProjectStatusScheduled {
		hasAnotherVisit := false
		for index, candidate := range s.appointments {
			if index != appointmentIndex && candidate.ProjectID == project.ID && candidate.Status == domain.AppointmentStatusScheduled && !candidate.EndsAt.Before(now) {
				hasAnotherVisit = true
				break
			}
		}
		if !hasAnotherVisit {
			s.projects[projectIndex].Status = domain.ProjectStatusApproved
		}
	}
	return s.appointments[appointmentIndex], nil
}
