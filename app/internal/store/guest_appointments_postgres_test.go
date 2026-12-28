package store

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestPostgresStoreCreatesGuestAppointmentForApprovedInvite(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)
	now := time.Date(2026, 9, 20, 18, 0, 0, 0, time.UTC)
	startsAt := now.Add(24 * time.Hour)
	endsAt := startsAt.Add(2 * time.Hour)

	mock.ExpectBegin()
	mock.ExpectQuery("select id, work_request_id, homeowner_user_id").
		WithArgs("token-hash").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "work_request_id", "homeowner_user_id", "recipient_name", "recipient_email", "delivery_status", "expires_at", "revoked_at", "created_at",
		}).AddRow("invite-1", "req-1", "homeowner-1", "Bodhan", "bodhan@example.test", "link_created", now.Add(24*time.Hour), nil, now.Add(-time.Hour)))
	mock.ExpectQuery("select pr.id, pr.contractor_org_id").
		WithArgs("invite-1", string(domain.GuestEstimateStatusApproved)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "contractor_org_id"}).AddRow("proj-1", "org-1"))
	mock.ExpectQuery("select exists").
		WithArgs("proj-1", string(domain.AppointmentStatusProposed)).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectExec("insert into appointments").
		WithArgs(sqlmock.AnyArg(), "proj-1", "org-1", "Install locks", "Bring brass hardware.", startsAt, endsAt, string(domain.AppointmentStatusProposed), now, now).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	appointment, err := repo.CreateGuestAppointment(context.Background(), CreateGuestAppointmentInput{
		TokenHash: "token-hash", Title: "Install locks", Notes: "Bring brass hardware.",
		StartsAt: startsAt, EndsAt: endsAt, Now: now,
	})
	if err != nil {
		t.Fatalf("create guest appointment: %v", err)
	}
	if appointment.ProjectID != "proj-1" || appointment.Status != domain.AppointmentStatusProposed {
		t.Fatalf("unexpected appointment: %+v", appointment)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
