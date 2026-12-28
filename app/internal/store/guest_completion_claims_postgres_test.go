package store

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestPostgresStoreCreatesGuestCompletionClaimForApprovedInvite(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)
	now := time.Date(2026, 9, 20, 18, 0, 0, 0, time.UTC)

	mock.ExpectBegin()
	mock.ExpectQuery("select id, work_request_id, homeowner_user_id").
		WithArgs("token-hash").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "work_request_id", "homeowner_user_id", "recipient_name", "recipient_email", "delivery_status", "expires_at", "revoked_at", "created_at",
		}).AddRow("invite-1", "req-1", "homeowner-1", "Bodhan", "bodhan@example.test", "link_created", now.Add(24*time.Hour), nil, now.Add(-time.Hour)))
	mock.ExpectQuery("select pr.id, pr.contractor_org_id, pr.status").
		WithArgs("invite-1", string(domain.GuestEstimateStatusApproved)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "contractor_org_id", "status"}).AddRow("proj-1", "org-1", string(domain.ProjectStatusInProgress)))
	mock.ExpectQuery("select exists").
		WithArgs("proj-1", string(domain.ChangeOrderStatusProposed)).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectQuery("select exists").
		WithArgs("proj-1", string(domain.CompletionClaimStatusSubmitted)).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectExec("insert into project_completion_claims").
		WithArgs(sqlmock.AnyArg(), "proj-1", "org-1", "Installed and tested all seven locks.", string(domain.CompletionClaimStatusSubmitted), now, now).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("update projects set status").
		WithArgs("proj-1", string(domain.ProjectStatusCompletionReview)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	claim, err := repo.CreateGuestCompletionClaim(context.Background(), CreateGuestCompletionClaimInput{
		TokenHash: "token-hash",
		Summary:   "Installed and tested all seven locks.",
		Now:       now,
	})
	if err != nil {
		t.Fatalf("create guest completion claim: %v", err)
	}
	if claim.ProjectID != "proj-1" || claim.ContractorOrgID != "org-1" || claim.Status != domain.CompletionClaimStatusSubmitted {
		t.Fatalf("unexpected guest completion claim: %+v", claim)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
