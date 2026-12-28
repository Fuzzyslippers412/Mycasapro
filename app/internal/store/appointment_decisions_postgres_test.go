package store

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestPostgresStoreDecideAppointmentConfirmsProposal(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewPostgresStore(db)
	createdAt := time.Date(2026, time.August, 1, 16, 0, 0, 0, time.UTC)
	startsAt := createdAt.Add(time.Hour)
	endsAt := startsAt.Add(time.Hour)
	decidedAt := createdAt.Add(10 * time.Minute)

	mock.ExpectBegin()
	mock.ExpectQuery("select p.homeowner_user_id, pr.status").
		WithArgs("proj-1").
		WillReturnRows(sqlmock.NewRows([]string{"homeowner_user_id", "status"}).AddRow("homeowner-1", string(domain.ProjectStatusApproved)))
	mock.ExpectQuery("select id, project_id, contractor_org_id").
		WithArgs("apt-1", "proj-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "project_id", "contractor_org_id", "title", "notes", "starts_at", "ends_at", "status", "decision_note", "cancellation_note", "created_at", "updated_at", "decided_at", "cancelled_at",
		}).AddRow("apt-1", "proj-1", "org-1", "Install locks", "Bring brass hardware.", startsAt, endsAt, string(domain.AppointmentStatusProposed), "", "", createdAt, createdAt, nil, nil))
	mock.ExpectExec("update appointments").
		WithArgs("apt-1", string(domain.AppointmentStatusScheduled), "Gate will be open.", decidedAt).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("update projects set status").
		WithArgs("proj-1", string(domain.ProjectStatusScheduled)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	appointment, err := repo.DecideAppointment(context.Background(), DecideAppointmentInput{
		HomeownerUserID: "homeowner-1",
		ProjectID:       "proj-1",
		AppointmentID:   "apt-1",
		Decision:        domain.AppointmentStatusScheduled,
		DecisionNote:    "Gate will be open.",
		Now:             decidedAt,
	})
	if err != nil {
		t.Fatalf("confirm appointment: %v", err)
	}
	if appointment.Status != domain.AppointmentStatusScheduled || appointment.DecidedAt == nil {
		t.Fatalf("confirmed appointment mismatch: %+v", appointment)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
