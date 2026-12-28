package store

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestPostgresStoreCreatesProjectWarranty(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)
	now := time.Date(2026, time.September, 20, 22, 0, 0, 0, time.UTC)
	expiresAt := now.AddDate(1, 0, 0)

	mock.ExpectBegin()
	mock.ExpectQuery("select id, property_id, work_request_id, contractor_org_id, title, status, created_at, started_at").
		WithArgs("proj-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "property_id", "work_request_id", "contractor_org_id", "title", "status", "created_at", "started_at"}).
			AddRow("proj-1", "prop-1", "req-1", "org-1", "Replace locks", string(domain.ProjectStatusCompleted), now.Add(-time.Hour), now.Add(-2*time.Hour)))
	mock.ExpectQuery("select exists").WithArgs("org-1", "contractor-1").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectExec("insert into project_warranties").
		WithArgs(sqlmock.AnyArg(), "proj-1", "org-1", "Labor warranty", "Covers installation workmanship.", now, &expiresAt, now).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	warranty, err := repo.CreateProjectWarranty(context.Background(), CreateProjectWarrantyInput{
		ContractorUserID: "contractor-1", ProjectID: "proj-1", Title: "Labor warranty",
		Terms: "Covers installation workmanship.", StartsAt: now, ExpiresAt: &expiresAt, Now: now,
	})
	if err != nil {
		t.Fatalf("create warranty: %v", err)
	}
	if warranty.ProjectID != "proj-1" || warranty.ExpiresAt == nil || !warranty.ExpiresAt.Equal(expiresAt) {
		t.Fatalf("unexpected warranty: %+v", warranty)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPostgresStoreRejectsWarrantyBeforeCompletion(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)
	now := time.Date(2026, time.September, 20, 22, 0, 0, 0, time.UTC)

	mock.ExpectBegin()
	mock.ExpectQuery("select id, property_id, work_request_id, contractor_org_id, title, status, created_at, started_at").
		WithArgs("proj-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "property_id", "work_request_id", "contractor_org_id", "title", "status", "created_at", "started_at"}).
			AddRow("proj-1", "prop-1", "req-1", "org-1", "Replace locks", string(domain.ProjectStatusInProgress), now.Add(-time.Hour), now.Add(-2*time.Hour)))
	mock.ExpectQuery("select exists").WithArgs("org-1", "contractor-1").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectRollback()

	_, err = repo.CreateProjectWarranty(context.Background(), CreateProjectWarrantyInput{
		ContractorUserID: "contractor-1", ProjectID: "proj-1", Title: "Labor warranty", Terms: "Coverage.", Now: now,
	})
	if err != ErrWarrantyUnavailable {
		t.Fatalf("expected incomplete project rejection, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
