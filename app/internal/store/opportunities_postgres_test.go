package store

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestPostgresStoreCreatesMarketplaceInterest(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)

	mock.ExpectBegin()
	mock.ExpectQuery("select o.name").
		WithArgs("org-1", "contractor-1").
		WillReturnRows(sqlmock.NewRows([]string{"name"}).AddRow("Northside Repairs"))
	mock.ExpectQuery("select status, visibility from work_requests").
		WithArgs("req-1").
		WillReturnRows(sqlmock.NewRows([]string{"status", "visibility"}).AddRow("new", "qualified_marketplace"))
	mock.ExpectExec("insert into opportunity_interests").
		WithArgs(sqlmock.AnyArg(), "req-1", "org-1", "Ready to inspect.", string(domain.OpportunityInterestStatusInterested), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	interest, err := repo.CreateOpportunityInterest(context.Background(), CreateOpportunityInterestInput{
		ContractorUserID: "contractor-1", OrganizationID: "org-1", WorkRequestID: "req-1", Message: "Ready to inspect.",
	})
	if err != nil {
		t.Fatalf("create interest: %v", err)
	}
	if interest.OrganizationName != "Northside Repairs" || interest.Status != domain.OpportunityInterestStatusInterested {
		t.Fatalf("unexpected interest: %+v", interest)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}

func TestPostgresStoreHomeownerAwardsMarketplaceInterest(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)
	now := time.Now().UTC()

	mock.ExpectBegin()
	mock.ExpectQuery("select id, property_id, requested_by_user_id").
		WithArgs("req-1", "homeowner-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "property_id", "requested_by_user_id", "title", "category", "area", "urgency", "description",
			"preferred_timing", "status", "visibility", "created_at",
		}).AddRow("req-1", "prop-1", "homeowner-1", "Repair front steps", "carpentry", "entry", "medium",
			"Two boards are loose.", "weekday", "new", "qualified_marketplace", now))
	mock.ExpectQuery("select i.id, i.work_request_id").
		WithArgs("interest-1", "req-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "work_request_id", "contractor_org_id", "name", "message", "status", "created_at", "updated_at",
		}).AddRow("interest-1", "req-1", "org-1", "Northside Repairs", "Ready to inspect.", "interested", now, now))
	mock.ExpectQuery(`select exists\(select 1 from projects`).
		WithArgs("req-1").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectExec("insert into projects").
		WithArgs(sqlmock.AnyArg(), "prop-1", "req-1", "org-1", "Repair front steps", string(domain.ProjectStatusDraft), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("update work_requests set status").
		WithArgs("req-1", string(domain.WorkRequestStatusConverted), string(domain.WorkRequestVisibilityAwarded)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("update email_outbox").
		WithArgs("req-1", "").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("update work_request_invites").
		WithArgs("req-1", "", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("update opportunity_interests").
		WithArgs("req-1", "interest-1", string(domain.OpportunityInterestStatusAwarded), string(domain.OpportunityInterestStatusLost), sqlmock.AnyArg(), string(domain.OpportunityInterestStatusInterested)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("insert into property_assignments").
		WithArgs("prop-1", "org-1", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	project, err := repo.AwardOpportunityInterest(context.Background(), AwardOpportunityInterestInput{
		HomeownerUserID: "homeowner-1", WorkRequestID: "req-1", InterestID: "interest-1",
	})
	if err != nil {
		t.Fatalf("award interest: %v", err)
	}
	if project.ContractorOrgID != "org-1" || project.WorkRequestID != "req-1" {
		t.Fatalf("unexpected project: %+v", project)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
