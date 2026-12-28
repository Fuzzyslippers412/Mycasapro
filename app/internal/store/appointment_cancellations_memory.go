package store

import (
	"context"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) CancelAppointment(_ context.Context, input CancelAppointmentInput) (domain.Appointment, error) {
	input.ActorUserID = strings.TrimSpace(input.ActorUserID)
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.AppointmentID = strings.TrimSpace(input.AppointmentID)
	input.Note = strings.TrimSpace(input.Note)
	if input.ActorUserID == "" || input.ProjectID == "" || input.AppointmentID == "" || !canCancelAppointmentAs(input.ActorRole) {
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
		if s.projects[index].ID == input.ProjectID {
			projectIndex = index
			break
		}
	}
	if projectIndex < 0 {
		return domain.Appointment{}, ErrProjectNotFound
	}
	project := s.projects[projectIndex]
	if input.ActorRole == domain.RoleHomeowner {
		property, ok := s.propertyByIDLocked(project.PropertyID)
		if !ok || property.HomeownerUserID != input.ActorUserID {
			return domain.Appointment{}, ErrProjectNotFound
		}
	} else if !s.userBelongsToOrganizationLocked(input.ActorUserID, project.ContractorOrgID) {
		return domain.Appointment{}, ErrProjectNotFound
	}

	appointmentIndex := -1
	for index := range s.appointments {
		if s.appointments[index].ID == input.AppointmentID && s.appointments[index].ProjectID == input.ProjectID {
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
	if previousStatus == domain.AppointmentStatusScheduled && s.projects[projectIndex].Status == domain.ProjectStatusScheduled {
		hasAnotherVisit := false
		for index := range s.appointments {
			candidate := s.appointments[index]
			if index != appointmentIndex && candidate.ProjectID == input.ProjectID &&
				candidate.Status == domain.AppointmentStatusScheduled && !candidate.EndsAt.Before(now) {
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

func canCancelAppointmentAs(role domain.Role) bool {
	return role == domain.RoleHomeowner || role == domain.RoleContractor || role == domain.RoleContractorAdmin || role == domain.RoleCrewMember
}
