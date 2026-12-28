package store

import (
	"context"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) DecideAppointment(_ context.Context, input DecideAppointmentInput) (domain.Appointment, error) {
	if strings.TrimSpace(input.HomeownerUserID) == "" || strings.TrimSpace(input.ProjectID) == "" ||
		strings.TrimSpace(input.AppointmentID) == "" || !validAppointmentDecision(input.Decision) {
		return domain.Appointment{}, ErrInvalidInput
	}

	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	projectIndex := -1
	for index := range s.projects {
		if s.projects[index].ID == strings.TrimSpace(input.ProjectID) {
			projectIndex = index
			break
		}
	}
	if projectIndex < 0 {
		return domain.Appointment{}, ErrProjectNotFound
	}
	property, ok := s.propertyByIDLocked(s.projects[projectIndex].PropertyID)
	if !ok || property.HomeownerUserID != strings.TrimSpace(input.HomeownerUserID) {
		return domain.Appointment{}, ErrProjectNotFound
	}

	appointmentIndex := -1
	for index := range s.appointments {
		if s.appointments[index].ID == strings.TrimSpace(input.AppointmentID) && s.appointments[index].ProjectID == strings.TrimSpace(input.ProjectID) {
			appointmentIndex = index
			break
		}
	}
	if appointmentIndex < 0 {
		return domain.Appointment{}, ErrAppointmentNotFound
	}
	if s.appointments[appointmentIndex].Status != domain.AppointmentStatusProposed {
		return domain.Appointment{}, ErrAppointmentUnavailable
	}

	s.appointments[appointmentIndex].Status = input.Decision
	s.appointments[appointmentIndex].DecisionNote = strings.TrimSpace(input.DecisionNote)
	s.appointments[appointmentIndex].UpdatedAt = now
	s.appointments[appointmentIndex].DecidedAt = &now
	// A visit before the quote is approved leaves the project a draft, so work cannot start.
	if input.Decision == domain.AppointmentStatusScheduled && s.projects[projectIndex].Status == domain.ProjectStatusApproved {
		s.projects[projectIndex].Status = domain.ProjectStatusScheduled
	}

	return s.appointments[appointmentIndex], nil
}

func validAppointmentDecision(status domain.AppointmentStatus) bool {
	return status == domain.AppointmentStatusScheduled || status == domain.AppointmentStatusDeclined
}
