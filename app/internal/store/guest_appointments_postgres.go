package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *PostgresStore) CreateGuestAppointment(ctx context.Context, input CreateGuestAppointmentInput) (domain.Appointment, error) {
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

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Appointment{}, err
	}
	defer rollback(tx)
	invite, err := getInviteByTokenHashUsing(ctx, tx, input.TokenHash, now)
	if err != nil {
		return domain.Appointment{}, err
	}

	var projectID, contractorOrgID string
	if err := tx.QueryRowContext(ctx, `
		select pr.id, pr.contractor_org_id
		from guest_estimates ge
		join projects pr on pr.id=ge.awarded_project_id
		where ge.invite_id=$1 and ge.status=$2
		for update of pr
	`, invite.ID, string(domain.GuestEstimateStatusApproved)).Scan(&projectID, &contractorOrgID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Appointment{}, ErrAppointmentUnavailable
		}
		return domain.Appointment{}, err
	}
	var pendingExists bool
	if err := tx.QueryRowContext(ctx, `
		select exists(select 1 from appointments where project_id=$1 and status=$2)
	`, projectID, string(domain.AppointmentStatusProposed)).Scan(&pendingExists); err != nil {
		return domain.Appointment{}, err
	}
	if pendingExists {
		return domain.Appointment{}, ErrAppointmentUnavailable
	}

	appointment := domain.Appointment{
		ID: newID("apt"), ProjectID: projectID, ContractorOrgID: contractorOrgID,
		Title: input.Title, Notes: input.Notes, StartsAt: input.StartsAt.UTC(), EndsAt: input.EndsAt.UTC(),
		Status: domain.AppointmentStatusProposed, CreatedAt: now, UpdatedAt: now,
	}
	if _, err := tx.ExecContext(ctx, `
		insert into appointments (id, project_id, contractor_org_id, title, notes, starts_at, ends_at, status, created_at, updated_at)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
	`, appointment.ID, appointment.ProjectID, appointment.ContractorOrgID, appointment.Title, appointment.Notes,
		appointment.StartsAt, appointment.EndsAt, string(appointment.Status), appointment.CreatedAt, appointment.UpdatedAt); err != nil {
		return domain.Appointment{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Appointment{}, err
	}
	return appointment, nil
}
