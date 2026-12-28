package store

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func TestPostgresStoreCreatesAndApprovesChangeOrder(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	defer db.Close()
	repo := NewPostgresStore(db)
	now := time.Date(2026, time.September, 20, 21, 0, 0, 0, time.UTC)
	decidedAt := now.Add(time.Minute)

	mock.ExpectBegin()
	mock.ExpectQuery("select id, property_id, work_request_id, contractor_org_id, title, status, created_at, started_at").
		WithArgs("proj-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "property_id", "work_request_id", "contractor_org_id", "title", "status", "created_at", "started_at"}).
			AddRow("proj-1", "prop-1", "req-1", "org-1", "Replace locks", string(domain.ProjectStatusInProgress), now.Add(-time.Hour), now.Add(-30*time.Minute)))
	mock.ExpectQuery("select exists").WithArgs("org-1", "contractor-1").WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery("select exists").WithArgs("proj-1", string(domain.ChangeOrderStatusProposed)).WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
	mock.ExpectExec("insert into change_orders").
		WithArgs(sqlmock.AnyArg(), "proj-1", "org-1", "Replace damaged strike plate", "Hidden framing damage was found.", int64(16000), string(domain.ChangeOrderStatusProposed), now, now).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("insert into change_order_line_items").WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), "Labor", int64(12500), 0).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("insert into change_order_line_items").WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), "Materials", int64(3500), 1).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	changeOrder, err := repo.CreateChangeOrder(context.Background(), CreateChangeOrderInput{
		ContractorUserID: "contractor-1", ProjectID: "proj-1", Summary: "Replace damaged strike plate",
		Reason: "Hidden framing damage was found.", LineItems: []ChangeOrderLineItemInput{{Label: "Labor", AmountCents: 12500}, {Label: "Materials", AmountCents: 3500}}, Now: now,
	})
	if err != nil || changeOrder.TotalDeltaCents != 16000 {
		t.Fatalf("create change order: %+v err=%v", changeOrder, err)
	}

	mock.ExpectBegin()
	mock.ExpectQuery("select p.homeowner_user_id from projects").WithArgs("proj-1").WillReturnRows(sqlmock.NewRows([]string{"homeowner_user_id"}).AddRow("homeowner-1"))
	mock.ExpectQuery("select co.id, co.project_id").WithArgs(changeOrder.ID, "proj-1").WillReturnRows(sqlmock.NewRows([]string{
		"id", "project_id", "contractor_org_id", "summary", "reason", "total_delta_cents", "status", "decision_note", "created_at", "updated_at", "decided_at",
	}).AddRow(changeOrder.ID, "proj-1", "org-1", changeOrder.Summary, changeOrder.Reason, int64(16000), string(domain.ChangeOrderStatusProposed), "", now, now, nil))
	mock.ExpectExec("update change_orders set status").WithArgs(changeOrder.ID, string(domain.ChangeOrderStatusApproved), "Proceed.", decidedAt).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("select id, change_order_id, label").WithArgs(changeOrder.ID).WillReturnRows(sqlmock.NewRows([]string{"id", "change_order_id", "label", "amount_cents", "position"}).AddRow("cli-1", changeOrder.ID, "Labor", int64(12500), 0).AddRow("cli-2", changeOrder.ID, "Materials", int64(3500), 1))
	mock.ExpectCommit()

	approved, err := repo.DecideChangeOrder(context.Background(), DecideChangeOrderInput{
		HomeownerUserID: "homeowner-1", ProjectID: "proj-1", ChangeOrderID: changeOrder.ID,
		Decision: domain.ChangeOrderStatusApproved, DecisionNote: "Proceed.", Now: decidedAt,
	})
	if err != nil || approved.Status != domain.ChangeOrderStatusApproved || len(approved.LineItems) != 2 {
		t.Fatalf("approve change order: %+v err=%v", approved, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("expectations: %v", err)
	}
}
