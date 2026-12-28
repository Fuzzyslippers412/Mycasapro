package store

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestPostgresStoreCompletionClaimLifecycle(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)
	submittedAt := time.Date(2026, time.September, 20, 18, 0, 0, 0, time.UTC)
	decidedAt := submittedAt.Add(30 * time.Minute)

	mock.ExpectBegin()
	mock.ExpectQuery("select contractor_org_id, status from projects").
		WithArgs("proj-1").
		WillReturnRows(sqlmock.NewRows([]string{"contractor_org_id", "status"}).AddRow("org-1", string(domain.ProjectStatusInProgress)))
	mock.ExpectQuery("select exists").
		WithArgs("org-1", "contractor-1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("select exists").
		WithArgs("proj-1", string(domain.ChangeOrderStatusProposed)).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectQuery("select exists").
		WithArgs("proj-1", string(domain.CompletionClaimStatusSubmitted)).
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectExec("insert into project_completion_claims").
		WithArgs(sqlmock.AnyArg(), "proj-1", "org-1", "Installed and tested all seven locks.", string(domain.CompletionClaimStatusSubmitted), submittedAt, submittedAt).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("update projects set status").
		WithArgs("proj-1", string(domain.ProjectStatusCompletionReview)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	claim, err := repo.CreateCompletionClaim(context.Background(), CreateCompletionClaimInput{
		ContractorUserID: "contractor-1",
		ProjectID:        "proj-1",
		Summary:          "Installed and tested all seven locks.",
		Now:              submittedAt,
	})
	if err != nil {
		t.Fatalf("create completion claim: %v", err)
	}
	if claim.Status != domain.CompletionClaimStatusSubmitted || claim.ContractorOrgID != "org-1" {
		t.Fatalf("created completion claim mismatch: %+v", claim)
	}

	mock.ExpectBegin()
	mock.ExpectQuery("select p.homeowner_user_id from projects").
		WithArgs("proj-1").
		WillReturnRows(sqlmock.NewRows([]string{"homeowner_user_id"}).AddRow("homeowner-1"))
	mock.ExpectQuery("select id, project_id, contractor_org_id").
		WithArgs(claim.ID, "proj-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "project_id", "contractor_org_id", "summary", "status", "decision_note", "created_at", "updated_at", "decided_at",
		}).AddRow(claim.ID, "proj-1", "org-1", claim.Summary, string(domain.CompletionClaimStatusSubmitted), "", submittedAt, submittedAt, nil))
	mock.ExpectExec("update project_completion_claims set status").
		WithArgs(claim.ID, string(domain.CompletionClaimStatusAccepted), "Checked and accepted.", decidedAt).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("update projects set status").
		WithArgs("proj-1", string(domain.ProjectStatusCompleted)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	claim, err = repo.DecideCompletionClaim(context.Background(), DecideCompletionClaimInput{
		HomeownerUserID: "homeowner-1",
		ProjectID:       "proj-1",
		ClaimID:         claim.ID,
		Decision:        domain.CompletionClaimStatusAccepted,
		DecisionNote:    "Checked and accepted.",
		Now:             decidedAt,
	})
	if err != nil {
		t.Fatalf("accept completion claim: %v", err)
	}
	if claim.Status != domain.CompletionClaimStatusAccepted || claim.DecidedAt == nil || claim.DecisionNote != "Checked and accepted." {
		t.Fatalf("accepted completion claim mismatch: %+v", claim)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
