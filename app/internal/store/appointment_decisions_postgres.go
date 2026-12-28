package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *PostgresStore) DecideAppointment(ctx context.Context, input DecideAppointmentInput) (domain.Appointment, error) {
	if strings.TrimSpace(input.HomeownerUserID) == "" || strings.TrimSpace(input.ProjectID) == "" ||
		strings.TrimSpace(input.AppointmentID) == "" || !validAppointmentDecision(input.Decision) {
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

	var ownerID string
	var projectStatus string
	if err := tx.QueryRowContext(ctx, `
		select p.homeowner_user_id, pr.status
		from projects pr
		join properties p on p.id = pr.property_id
		where pr.id = $1
		for update of pr
	`, strings.TrimSpace(input.ProjectID)).Scan(&ownerID, &projectStatus); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Appointment{}, ErrProjectNotFound
		}
		return domain.Appointment{}, err
	}
	if ownerID != strings.TrimSpace(input.HomeownerUserID) {
		return domain.Appointment{}, ErrProjectNotFound
	}

	appointment, err := scanAppointment(tx.QueryRowContext(ctx, `
		select id, project_id, contractor_org_id, title, notes, starts_at, ends_at, status, decision_note, cancellation_note, created_at, updated_at, decided_at, cancelled_at
		from appointments
		where id = $1 and project_id = $2
		for update
	`, strings.TrimSpace(input.AppointmentID), strings.TrimSpace(input.ProjectID)))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Appointment{}, ErrAppointmentNotFound
		}
		return domain.Appointment{}, err
	}
	if appointment.Status != domain.AppointmentStatusProposed {
		return domain.Appointment{}, ErrAppointmentUnavailable
	}

	if _, err := tx.ExecContext(ctx, `
		update appointments
		set status = $2, decision_note = $3, updated_at = $4, decided_at = $4
		where id = $1
	`, appointment.ID, string(input.Decision), strings.TrimSpace(input.DecisionNote), now); err != nil {
		return domain.Appointment{}, err
	}
	// A visit before the quote is approved leaves the project a draft, so work cannot start.
	if input.Decision == domain.AppointmentStatusScheduled && domain.ProjectStatus(projectStatus) == domain.ProjectStatusApproved {
		if _, err := tx.ExecContext(ctx, `update projects set status=$2 where id=$1`, strings.TrimSpace(input.ProjectID), string(domain.ProjectStatusScheduled)); err != nil {
			return domain.Appointment{}, err
		}
	}

	appointment.Status = input.Decision
	appointment.DecisionNote = strings.TrimSpace(input.DecisionNote)
	appointment.UpdatedAt = now
	appointment.DecidedAt = &now
	if err := tx.Commit(); err != nil {
		return domain.Appointment{}, err
	}
	return appointment, nil
}
