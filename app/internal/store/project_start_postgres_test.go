package store

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestPostgresStoreStartsContractorProject(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)
	now := time.Date(2026, time.September, 20, 19, 0, 0, 0, time.UTC)

	mock.ExpectBegin()
	mock.ExpectQuery("select id, property_id, work_request_id, contractor_org_id, title, status, created_at, started_at").
		WithArgs("proj-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "property_id", "work_request_id", "contractor_org_id", "title", "status", "created_at", "started_at"}).
			AddRow("proj-1", "prop-1", "req-1", "org-1", "Replace locks", string(domain.ProjectStatusScheduled), now.Add(-time.Hour), nil))
	mock.ExpectQuery("select exists").WithArgs("org-1", "contractor-1").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("select exists\\(select 1 from estimates").WithArgs("proj-1", string(domain.EstimateStatusApproved)).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectExec("update projects set status").WithArgs("proj-1", string(domain.ProjectStatusInProgress), now).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	project, err := repo.StartProjectWork(context.Background(), StartProjectWorkInput{ContractorUserID: "contractor-1", ProjectID: "proj-1", Now: now})
	if err != nil {
		t.Fatalf("start project: %v", err)
	}
	if project.Status != domain.ProjectStatusInProgress || project.StartedAt == nil || !project.StartedAt.Equal(now) {
		t.Fatalf("started project mismatch: %+v", project)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPostgresStoreStartsGuestProject(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)
	now := time.Date(2026, time.September, 20, 19, 0, 0, 0, time.UTC)

	mock.ExpectBegin()
	mock.ExpectQuery("select id, work_request_id, homeowner_user_id").WithArgs("token-hash").WillReturnRows(sqlmock.NewRows([]string{
		"id", "work_request_id", "homeowner_user_id", "recipient_name", "recipient_email", "delivery_status", "expires_at", "revoked_at", "created_at",
	}).AddRow("invite-1", "req-1", "homeowner-1", "Bodhan", "", "link_created", now.Add(time.Hour), nil, now.Add(-time.Hour)))
	mock.ExpectQuery("select pr.id, pr.property_id").WithArgs("invite-1", string(domain.GuestEstimateStatusApproved)).WillReturnRows(sqlmock.NewRows([]string{
		"id", "property_id", "work_request_id", "contractor_org_id", "title", "status", "created_at", "started_at",
	}).AddRow("proj-1", "prop-1", "req-1", "org-1", "Replace locks", string(domain.ProjectStatusApproved), now.Add(-time.Hour), nil))
	mock.ExpectQuery("select exists\\(select 1 from estimates").WithArgs("proj-1", string(domain.EstimateStatusApproved)).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectExec("update projects set status").WithArgs("proj-1", string(domain.ProjectStatusInProgress), now).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	project, err := repo.StartGuestProjectWork(context.Background(), StartGuestProjectWorkInput{TokenHash: "token-hash", Now: now})
	if err != nil {
		t.Fatalf("start guest project: %v", err)
	}
	if project.Status != domain.ProjectStatusInProgress || project.StartedAt == nil || !project.StartedAt.Equal(now) {
		t.Fatalf("started guest project mismatch: %+v", project)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
