package store

import (
	"context"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *MemoryStore) CreateGuestAppointment(_ context.Context, input CreateGuestAppointmentInput) (domain.Appointment, error) {
	input.TokenHash = strings.TrimSpace(input.TokenHash)
	input.Title = strings.TrimSpace(input.Title)
	input.Notes = strings.TrimSpace(input.Notes)
	if input.TokenHash == "" || input.Title == "" || input.StartsAt.IsZero() || input.EndsAt.IsZero() || !input.EndsAt.After(input.StartsAt) {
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

	var estimate *domain.GuestEstimate
	for index := range s.guestEstimates {
		candidate := &s.guestEstimates[index]
		if candidate.InviteID == stored.Invite.ID && candidate.Status == domain.GuestEstimateStatusApproved && candidate.AwardedProjectID != "" {
			estimate = candidate
			break
		}
	}
	if estimate == nil {
		return domain.Appointment{}, ErrAppointmentUnavailable
	}
	project, ok := s.projectByIDLocked(estimate.AwardedProjectID)
	if !ok {
		return domain.Appointment{}, ErrProjectNotFound
	}
	for _, appointment := range s.appointments {
		if appointment.ProjectID == project.ID && appointment.Status == domain.AppointmentStatusProposed {
			return domain.Appointment{}, ErrAppointmentUnavailable
		}
	}

	appointment := domain.Appointment{
		ID: newID("apt"), ProjectID: project.ID, ContractorOrgID: project.ContractorOrgID,
		Title: input.Title, Notes: input.Notes, StartsAt: input.StartsAt.UTC(), EndsAt: input.EndsAt.UTC(),
		Status: domain.AppointmentStatusProposed, CreatedAt: now, UpdatedAt: now,
	}
	s.appointments = append(s.appointments, appointment)
	return appointment, nil
}
