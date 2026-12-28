package store

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestPostgresStoreCreateCompletionClaimAttachment(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)

	mock.ExpectBegin()
	mock.ExpectQuery("select contractor_org_id from projects").
		WithArgs("proj-1").
		WillReturnRows(sqlmock.NewRows([]string{"contractor_org_id"}).AddRow("org-1"))
	mock.ExpectQuery("select exists").
		WithArgs("org-1", "contractor-1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("select status from project_completion_claims").
		WithArgs("claim-1", "proj-1").
		WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow(string(domain.CompletionClaimStatusSubmitted)))
	mock.ExpectQuery("select count\\(\\*\\) from completion_claim_attachments").
		WithArgs("claim-1").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectExec("insert into attachments").
		WithArgs(sqlmock.AnyArg(), "proj-1", "contractor-1", "finished-work.png", "image/png", int64(128), "sha-256", "completion/key", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("insert into completion_claim_attachments").
		WithArgs("claim-1", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	attachment, err := repo.CreateCompletionClaimAttachment(context.Background(), CreateCompletionClaimAttachmentInput{
		ContractorUserID: "contractor-1",
		ProjectID:        "proj-1",
		ClaimID:          "claim-1",
		StorageKey:       "completion/key",
		FileName:         "finished-work.png",
		ContentType:      "image/png",
		SizeBytes:        128,
		SHA256:           "sha-256",
	})
	if err != nil {
		t.Fatalf("create completion claim attachment: %v", err)
	}
	if attachment.ID == "" || attachment.ProjectID != "proj-1" || attachment.CompletionClaimID != "claim-1" {
		t.Fatalf("created completion attachment mismatch: %+v", attachment)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPostgresStoreCompletionClaimAttachmentLimit(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)

	mock.ExpectBegin()
	mock.ExpectQuery("select contractor_org_id from projects").
		WithArgs("proj-1").
		WillReturnRows(sqlmock.NewRows([]string{"contractor_org_id"}).AddRow("org-1"))
	mock.ExpectQuery("select exists").
		WithArgs("org-1", "contractor-1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("select status from project_completion_claims").
		WithArgs("claim-1", "proj-1").
		WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow(string(domain.CompletionClaimStatusSubmitted)))
	mock.ExpectQuery("select count\\(\\*\\) from completion_claim_attachments").
		WithArgs("claim-1").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))
	mock.ExpectRollback()

	_, err = repo.CreateCompletionClaimAttachment(context.Background(), CreateCompletionClaimAttachmentInput{
		ContractorUserID: "contractor-1",
		ProjectID:        "proj-1",
		ClaimID:          "claim-1",
		StorageKey:       "completion/key",
		FileName:         "extra.png",
		ContentType:      "image/png",
		SizeBytes:        128,
		SHA256:           "sha-256",
	})
	if !errors.Is(err, ErrAttachmentLimit) {
		t.Fatalf("attachment limit error mismatch: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
