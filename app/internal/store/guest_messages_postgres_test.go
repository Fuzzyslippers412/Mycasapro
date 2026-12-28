package store

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestPostgresStoreCreatesGuestProjectMessageForApprovedInvite(t *testing.T) {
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
	mock.ExpectQuery("select pr.id, ge.contractor_name, ge.business_name").
		WithArgs("invite-1", string(domain.GuestEstimateStatusApproved)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "contractor_name", "business_name"}).AddRow("proj-1", "Bodhan", "Bodhan Home Repair"))
	mock.ExpectExec("insert into project_messages").
		WithArgs(sqlmock.AnyArg(), "proj-1", "Bodhan Home Repair", string(domain.RoleContractor), string(domain.MessageVisibilityShared), "The replacement locks arrive tomorrow.", now).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	message, err := repo.CreateGuestProjectMessage(context.Background(), CreateGuestProjectMessageInput{
		TokenHash: "token-hash", Body: "The replacement locks arrive tomorrow.", Now: now,
	})
	if err != nil {
		t.Fatalf("create guest project message: %v", err)
	}
	if message.ProjectID != "proj-1" || message.AuthorLabel != "Bodhan Home Repair" || message.AuthorUserID != "" || message.Visibility != domain.MessageVisibilityShared {
		t.Fatalf("guest project message mismatch: %+v", message)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
