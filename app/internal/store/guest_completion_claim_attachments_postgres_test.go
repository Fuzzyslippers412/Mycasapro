package store

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestPostgresStoreCreatesGuestCompletionEvidence(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)
	now := time.Date(2026, time.September, 20, 18, 0, 0, 0, time.UTC)

	mock.ExpectBegin()
	mock.ExpectQuery("select id, work_request_id, homeowner_user_id").
		WithArgs("token-hash").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "work_request_id", "homeowner_user_id", "recipient_name", "recipient_email", "delivery_status", "expires_at", "revoked_at", "created_at",
		}).AddRow("invite-1", "req-1", "homeowner-1", "Bodhan", "bodhan@example.test", "link_created", now.Add(90*24*time.Hour), nil, now.Add(-time.Hour)))
	mock.ExpectQuery("select pr.id").
		WithArgs("invite-1", string(domain.GuestEstimateStatusApproved)).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("proj-1"))
	mock.ExpectQuery("select status from project_completion_claims").
		WithArgs("claim-1", "proj-1").
		WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow(string(domain.CompletionClaimStatusSubmitted)))
	mock.ExpectQuery("select count\\(\\*\\) from completion_claim_attachments").
		WithArgs("claim-1").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectExec("insert into attachments").
		WithArgs(sqlmock.AnyArg(), "proj-1", "finished-locks.png", "image/png", int64(128), "sha-256", "completion/key", now).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("insert into completion_claim_attachments").
		WithArgs("claim-1", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	attachment, err := repo.CreateGuestCompletionClaimAttachment(context.Background(), CreateGuestCompletionClaimAttachmentInput{
		TokenHash: "token-hash", ClaimID: "claim-1", StorageKey: "completion/key",
		FileName: "finished-locks.png", ContentType: "image/png", SizeBytes: 128, SHA256: "sha-256", Now: now,
	})
	if err != nil {
		t.Fatalf("create guest completion evidence: %v", err)
	}
	if attachment.ProjectID != "proj-1" || attachment.CompletionClaimID != "claim-1" || attachment.UploadedByUserID != "" {
		t.Fatalf("guest completion evidence mismatch: %+v", attachment)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
