package store

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestPostgresStoreGuestCancelsConfirmedAppointment(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)
	createdAt := time.Date(2026, time.September, 20, 15, 0, 0, 0, time.UTC)
	decidedAt := createdAt.Add(10 * time.Minute)
	cancelledAt := createdAt.Add(20 * time.Minute)
	startsAt := createdAt.Add(24 * time.Hour)
	endsAt := startsAt.Add(2 * time.Hour)

	mock.ExpectBegin()
	mock.ExpectQuery("select id, work_request_id, homeowner_user_id").
		WithArgs("token-hash").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "work_request_id", "homeowner_user_id", "recipient_name", "recipient_email", "delivery_status", "expires_at", "revoked_at", "created_at",
		}).AddRow("invite-1", "req-1", "homeowner-1", "Bodhan", "bodhan@example.test", "link_created", cancelledAt.Add(90*24*time.Hour), nil, createdAt.Add(-time.Hour)))
	mock.ExpectQuery("select pr.id, pr.status").
		WithArgs("invite-1", string(domain.GuestEstimateStatusApproved)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "status"}).AddRow("proj-1", string(domain.ProjectStatusScheduled)))
	mock.ExpectQuery("select id, project_id, contractor_org_id").
		WithArgs("apt-1", "proj-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "project_id", "contractor_org_id", "title", "notes", "starts_at", "ends_at", "status", "decision_note", "cancellation_note", "created_at", "updated_at", "decided_at", "cancelled_at",
		}).AddRow("apt-1", "proj-1", "org-1", "Install locks", "", startsAt, endsAt, string(domain.AppointmentStatusScheduled), "Confirmed.", "", createdAt, decidedAt, decidedAt, nil))
	mock.ExpectExec("update appointments").
		WithArgs("apt-1", string(domain.AppointmentStatusCancelled), "Parts delayed.", cancelledAt).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("select exists").
		WithArgs("proj-1", "apt-1", string(domain.AppointmentStatusScheduled), cancelledAt).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectExec("update projects set status").
		WithArgs("proj-1", string(domain.ProjectStatusApproved)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	appointment, err := repo.CancelGuestAppointment(context.Background(), CancelGuestAppointmentInput{
		TokenHash: "token-hash", AppointmentID: "apt-1", Note: "Parts delayed.", Now: cancelledAt,
	})
	if err != nil {
		t.Fatalf("cancel guest appointment: %v", err)
	}
	if appointment.Status != domain.AppointmentStatusCancelled || appointment.CancelledAt == nil || appointment.CancellationNote != "Parts delayed." {
		t.Fatalf("cancelled appointment mismatch: %+v", appointment)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
