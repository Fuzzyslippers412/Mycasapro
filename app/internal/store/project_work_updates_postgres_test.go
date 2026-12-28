package store

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestPostgresStoreBlocksContractorProject(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)
	now := time.Date(2026, time.September, 20, 20, 0, 0, 0, time.UTC)

	mock.ExpectBegin()
	mock.ExpectQuery("select id, property_id, work_request_id, contractor_org_id, title, status, created_at, started_at").
		WithArgs("proj-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "property_id", "work_request_id", "contractor_org_id", "title", "status", "created_at", "started_at"}).
			AddRow("proj-1", "prop-1", "req-1", "org-1", "Replace locks", string(domain.ProjectStatusInProgress), now.Add(-time.Hour), now.Add(-30*time.Minute)))
	mock.ExpectQuery("select exists").WithArgs("org-1", "contractor-1").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectExec("insert into project_work_updates").
		WithArgs(sqlmock.AnyArg(), "proj-1", "org-1", string(domain.ProjectWorkUpdateBlocked), "Waiting for the correct through-bolt.", now).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("update projects set status").WithArgs("proj-1", string(domain.ProjectStatusBlocked)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	update, err := repo.CreateProjectWorkUpdate(context.Background(), CreateProjectWorkUpdateInput{
		ContractorUserID: "contractor-1", ProjectID: "proj-1", Kind: domain.ProjectWorkUpdateBlocked,
		Summary: "Waiting for the correct through-bolt.", Now: now,
	})
	if err != nil || update.Kind != domain.ProjectWorkUpdateBlocked {
		t.Fatalf("block update: %+v err=%v", update, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPostgresStoreResumesGuestProject(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)
	now := time.Date(2026, time.September, 20, 20, 0, 0, 0, time.UTC)

	mock.ExpectBegin()
	mock.ExpectQuery("select id, work_request_id, homeowner_user_id").WithArgs("token-hash").WillReturnRows(sqlmock.NewRows([]string{
		"id", "work_request_id", "homeowner_user_id", "recipient_name", "recipient_email", "delivery_status", "expires_at", "revoked_at", "created_at",
	}).AddRow("invite-1", "req-1", "homeowner-1", "Bodhan", "", "link_created", now.Add(time.Hour), nil, now.Add(-time.Hour)))
	mock.ExpectQuery("select pr.id, pr.property_id").WithArgs("invite-1", string(domain.GuestEstimateStatusApproved)).WillReturnRows(sqlmock.NewRows([]string{
		"id", "property_id", "work_request_id", "contractor_org_id", "title", "status", "created_at", "started_at",
	}).AddRow("proj-1", "prop-1", "req-1", "org-1", "Replace locks", string(domain.ProjectStatusBlocked), now.Add(-time.Hour), now.Add(-30*time.Minute)))
	mock.ExpectExec("insert into project_work_updates").
		WithArgs(sqlmock.AnyArg(), "proj-1", "org-1", string(domain.ProjectWorkUpdateResumed), "Homeowner provided access; work resumed.", now).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("update projects set status").WithArgs("proj-1", string(domain.ProjectStatusInProgress)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	update, err := repo.CreateGuestProjectWorkUpdate(context.Background(), CreateGuestProjectWorkUpdateInput{
		TokenHash: "token-hash", Kind: domain.ProjectWorkUpdateResumed, Summary: "Homeowner provided access; work resumed.", Now: now,
	})
	if err != nil || update.Kind != domain.ProjectWorkUpdateResumed {
		t.Fatalf("resume update: %+v err=%v", update, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
