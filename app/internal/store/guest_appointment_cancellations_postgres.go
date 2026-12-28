package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *PostgresStore) CancelGuestAppointment(ctx context.Context, input CancelGuestAppointmentInput) (domain.Appointment, error) {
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

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Appointment{}, err
	}
	defer rollback(tx)
	invite, err := getInviteByTokenHashUsing(ctx, tx, input.TokenHash, now)
	if err != nil {
		return domain.Appointment{}, err
	}
	var projectID, projectStatus string
	if err := tx.QueryRowContext(ctx, `
		select pr.id, pr.status
		from guest_estimates ge
		join projects pr on pr.id=ge.awarded_project_id
		where ge.invite_id=$1 and ge.status=$2
		for update of pr
	`, invite.ID, string(domain.GuestEstimateStatusApproved)).Scan(&projectID, &projectStatus); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Appointment{}, ErrAppointmentUnavailable
		}
		return domain.Appointment{}, err
	}
	appointment, err := scanAppointment(tx.QueryRowContext(ctx, `
		select id, project_id, contractor_org_id, title, notes, starts_at, ends_at, status, decision_note, cancellation_note, created_at, updated_at, decided_at, cancelled_at
		from appointments where id=$1 and project_id=$2 for update
	`, input.AppointmentID, projectID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Appointment{}, ErrAppointmentNotFound
		}
		return domain.Appointment{}, err
	}
	previousStatus := appointment.Status
	if previousStatus != domain.AppointmentStatusProposed && previousStatus != domain.AppointmentStatusScheduled {
		return domain.Appointment{}, ErrAppointmentUnavailable
	}
	if _, err := tx.ExecContext(ctx, `
		update appointments
		set status=$2, cancellation_note=$3, updated_at=$4, cancelled_at=$4
		where id=$1
	`, appointment.ID, string(domain.AppointmentStatusCancelled), input.Note, now); err != nil {
		return domain.Appointment{}, err
	}
	if previousStatus == domain.AppointmentStatusScheduled && domain.ProjectStatus(projectStatus) == domain.ProjectStatusScheduled {
		var hasAnotherVisit bool
		if err := tx.QueryRowContext(ctx, `
			select exists(
				select 1 from appointments
				where project_id=$1 and id<>$2 and status=$3 and ends_at >= $4
			)
		`, projectID, appointment.ID, string(domain.AppointmentStatusScheduled), now).Scan(&hasAnotherVisit); err != nil {
			return domain.Appointment{}, err
		}
		if !hasAnotherVisit {
			if _, err := tx.ExecContext(ctx, `update projects set status=$2 where id=$1`, projectID, string(domain.ProjectStatusApproved)); err != nil {
				return domain.Appointment{}, err
			}
		}
	}
	appointment.Status = domain.AppointmentStatusCancelled
	appointment.CancellationNote = input.Note
	appointment.UpdatedAt = now
	appointment.CancelledAt = &now
	if err := tx.Commit(); err != nil {
		return domain.Appointment{}, err
	}
	return appointment, nil
}
