package store

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestPostgresStoreApprovesGuestEstimateIntoProject(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)
	now := time.Date(2026, 9, 20, 18, 0, 0, 0, time.UTC)
	createdAt := now.Add(-time.Hour)

	mock.ExpectBegin()
	mock.ExpectQuery("select id, property_id, requested_by_user_id").
		WithArgs("req-1", "homeowner-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "property_id", "requested_by_user_id", "title", "category", "area", "urgency", "description",
			"preferred_timing", "status", "visibility", "created_at",
		}).AddRow("req-1", "prop-1", "homeowner-1", "Replace seven locks", "security", "doors", "high",
			"Replace seven worn locks.", "Friday", "quoted", "invite_only", createdAt))
	mock.ExpectQuery("select id, invite_id, work_request_id").
		WithArgs("guest-estimate-1", "req-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "invite_id", "work_request_id", "contractor_name", "business_name", "email", "summary", "notes",
			"available_timing", "total_amount_cents", "status", "decision_note", "awarded_project_id", "created_at", "decided_at",
		}).AddRow("guest-estimate-1", "invite-1", "req-1", "Bodhan", "Bodhan Handyman", "bodhan@example.test",
			"Supply and install seven locks.", "", "Thursday", int64(87500), "submitted", "", nil, createdAt, nil))
	mock.ExpectQuery("select id, guest_estimate_id, label").
		WithArgs("guest-estimate-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "guest_estimate_id", "label", "amount_cents", "position"}).
			AddRow("guest-line-1", "guest-estimate-1", "Locks and installation", int64(87500), 0))
	mock.ExpectQuery(`select exists\(select 1 from projects`).
		WithArgs("req-1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectExec("insert into organizations").
		WithArgs(sqlmock.AnyArg(), "Bodhan Handyman", "external_contractor", now).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("insert into projects").
		WithArgs(sqlmock.AnyArg(), "prop-1", "req-1", sqlmock.AnyArg(), "Replace seven locks", string(domain.ProjectStatusApproved), now).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("insert into estimates").
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), "Supply and install seven locks.", "", int64(87500),
			string(domain.EstimateStatusApproved), createdAt, now, sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("insert into estimate_line_items").
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), "Locks and installation", int64(87500), 0).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("insert into property_assignments").
		WithArgs("prop-1", sqlmock.AnyArg(), now).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("update work_requests set status").
		WithArgs("req-1", string(domain.WorkRequestStatusConverted), string(domain.WorkRequestVisibilityAwarded)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("update email_outbox").
		WithArgs("req-1", "invite-1").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("update work_request_invites").
		WithArgs("req-1", "invite-1", now).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("update work_request_invites set expires_at=greatest").
		WithArgs("invite-1", now.Add(guestProjectAccessLifetime)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("update guest_estimates").
		WithArgs("guest-estimate-1", string(domain.GuestEstimateStatusApproved), "Approved for Friday.", sqlmock.AnyArg(), now, string(domain.GuestEstimateStatusSubmitted)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("update guest_estimates").
		WithArgs("req-1", string(domain.GuestEstimateStatusRejected), now, "guest-estimate-1", string(domain.GuestEstimateStatusSubmitted)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("update opportunity_interests").
		WithArgs("req-1", string(domain.OpportunityInterestStatusLost), now, string(domain.OpportunityInterestStatusInterested)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()

	decision, err := repo.DecideGuestEstimate(context.Background(), DecideGuestEstimateInput{
		HomeownerUserID: "homeowner-1", WorkRequestID: "req-1", GuestEstimateID: "guest-estimate-1",
		Decision: domain.GuestEstimateStatusApproved, DecisionNote: "Approved for Friday.", Now: now,
	})
	if err != nil {
		t.Fatalf("approve guest estimate: %v", err)
	}
	if decision.Project == nil || decision.Estimate.Status != domain.GuestEstimateStatusApproved || decision.Estimate.AwardedProjectID != decision.Project.ID {
		t.Fatalf("unexpected decision: %+v", decision)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
