package store

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestPostgresStoreClaimsApprovedGuestProject(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)
	now := time.Date(2026, 9, 20, 18, 0, 0, 0, time.UTC)
	createdAt := now.Add(-time.Hour)

	mock.ExpectBegin()
	mock.ExpectQuery("select id, work_request_id, homeowner_user_id").
		WithArgs("token-hash").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "work_request_id", "homeowner_user_id", "recipient_name", "recipient_email", "delivery_status", "expires_at", "revoked_at", "created_at",
		}).AddRow("invite-1", "req-1", "homeowner-1", "Bodhan", "bodhan@example.test", "link_created", now.Add(24*time.Hour), nil, createdAt))
	mock.ExpectQuery("select pr.id, pr.property_id").
		WithArgs("invite-1", string(domain.GuestEstimateStatusApproved)).
		WillReturnRows(sqlmock.NewRows([]string{
			"project_id", "property_id", "work_request_id", "contractor_org_id", "project_title", "project_status", "project_created_at", "project_started_at",
			"organization_id", "organization_name", "organization_kind", "organization_created_at",
		}).AddRow("proj-1", "prop-1", "req-1", "org-1", "Replace locks", "approved", createdAt, nil,
			"org-1", "Bodhan Handyman", "external_contractor", createdAt))
	mock.ExpectQuery("select user_id from organization_members").
		WithArgs("org-1").
		WillReturnRows(sqlmock.NewRows([]string{"user_id"}))
	mock.ExpectExec("insert into organization_members").
		WithArgs("org-1", "contractor-1", string(domain.RoleContractorAdmin), now).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("update organizations set kind").
		WithArgs("org-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	claim, err := repo.ClaimGuestProject(context.Background(), ClaimGuestProjectInput{
		ContractorUserID: "contractor-1", TokenHash: "token-hash", Now: now,
	})
	if err != nil {
		t.Fatalf("claim guest project: %v", err)
	}
	if claim.Project.ID != "proj-1" || claim.Organization.ID != "org-1" || claim.Organization.Kind != "contractor" {
		t.Fatalf("unexpected claim: %+v", claim)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
