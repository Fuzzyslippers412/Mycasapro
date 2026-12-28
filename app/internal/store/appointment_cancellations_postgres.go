package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *PostgresStore) CancelAppointment(ctx context.Context, input CancelAppointmentInput) (domain.Appointment, error) {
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

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Appointment{}, err
	}
	defer rollback(tx)
	var homeownerID, contractorOrgID, projectStatus string
	if err := tx.QueryRowContext(ctx, `
		select p.homeowner_user_id, pr.contractor_org_id, pr.status
		from projects pr join properties p on p.id=pr.property_id
		where pr.id=$1
		for update of pr
	`, input.ProjectID).Scan(&homeownerID, &contractorOrgID, &projectStatus); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.Appointment{}, ErrProjectNotFound
		}
		return domain.Appointment{}, err
	}
	if input.ActorRole == domain.RoleHomeowner {
		if homeownerID != input.ActorUserID {
			return domain.Appointment{}, ErrProjectNotFound
		}
	} else {
		var member bool
		if err := tx.QueryRowContext(ctx, `select exists(select 1 from organization_members where organization_id=$1 and user_id=$2)`, contractorOrgID, input.ActorUserID).Scan(&member); err != nil {
			return domain.Appointment{}, err
		}
		if !member {
			return domain.Appointment{}, ErrProjectNotFound
		}
	}

	appointment, err := scanAppointment(tx.QueryRowContext(ctx, `
		select id, project_id, contractor_org_id, title, notes, starts_at, ends_at, status, decision_note, cancellation_note, created_at, updated_at, decided_at, cancelled_at
		from appointments where id=$1 and project_id=$2 for update
	`, input.AppointmentID, input.ProjectID))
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
		`, input.ProjectID, appointment.ID, string(domain.AppointmentStatusScheduled), now).Scan(&hasAnotherVisit); err != nil {
			return domain.Appointment{}, err
		}
		if !hasAnotherVisit {
			if _, err := tx.ExecContext(ctx, `update projects set status=$2 where id=$1`, input.ProjectID, string(domain.ProjectStatusApproved)); err != nil {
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
