package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/database"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/testdb"
)

const lastReleasedMigration = "000009_email_outbox.up.sql"

// v020Data has the shape of records written by the released v0.2.0.
const v020Data = `
insert into users (id, email, display_name, role, password_hash) values
	('u_home','home@x.test','Home','homeowner','h'), ('u_pro','pro@x.test','Pro','contractor','h');
insert into organizations (id, name, kind) values ('org','Org','contractor');
insert into organization_members (organization_id, user_id, role) values ('org','u_pro','contractor_admin');
insert into properties (id, homeowner_user_id, label, address_line_1, address_line_2, city, region, postal_code)
	values ('prop','u_home','Home','1 Test St','','Oakland','CA','94607');
insert into work_requests (id, property_id, requested_by_user_id, title, category, area, urgency, description, preferred_timing, status) values
	('wr_open','prop','u_home','Open','plumbing','Kitchen','soon','d','','new'),
	('wr_invited','prop','u_home','Invited','plumbing','Bath','soon','d','','quoted'),
	('wr_project','prop','u_home','Project','plumbing','Hall','soon','d','','converted');
insert into projects (id, property_id, work_request_id, contractor_org_id, title, status) values ('proj','prop','wr_project','org','Project','approved');
insert into estimates (id, project_id, contractor_org_id, summary, total_amount_cents, status, sent_at, decided_at)
	values ('est','proj','org','Quote',10000,'approved',now(),now());
insert into estimate_line_items (id, estimate_id, label, amount_cents) values ('eli','est','Labor',10000);
insert into appointments (id, project_id, contractor_org_id, title, starts_at, ends_at, status)
	values ('apt','proj','org','Visit',now()+interval '1 day',now()+interval '26 hours','scheduled');
insert into invoices (id, project_id, contractor_org_id, summary, amount_cents, amount_paid_cents, outstanding_amount_cents, status, due_at)
	values ('invc','proj','org','Bill',10000,4000,6000,'partially_paid',now());
insert into invoice_payments (id, invoice_id, payer_user_id, amount_cents, paid_at) values ('pay','invc','u_home',4000,now());
insert into project_messages (id, project_id, author_user_id, author_role, visibility, body) values ('msg','proj','u_home','homeowner','shared','Hello');
insert into attachments (id, work_request_id, uploaded_by_user_id, file_name, content_type, size_bytes, sha256, storage_key)
	values ('att','wr_open','u_home','a.jpg','image/jpeg',3,'x','file_a');
insert into work_request_invites (id, work_request_id, homeowner_user_id, token_hash, expires_at, created_at)
	values ('inv','wr_invited','u_home',repeat('a',64),now()+interval '1 day',now());
insert into guest_estimates (id, invite_id, work_request_id, contractor_name, email, summary, total_amount_cents, created_at)
	values ('gest','inv','wr_invited','Guest','guest@x.test','Quote',5000,now());
`

func TestUpgradeFromV020KeepsEveryRecord(t *testing.T) {
	db := testdb.OpenEmpty(t)
	ctx := context.Background()

	released := t.TempDir()
	entries, err := os.ReadDir(testdb.MigrationsDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".sql" || entry.Name() > lastReleasedMigration {
			continue
		}
		body, err := os.ReadFile(filepath.Join(testdb.MigrationsDir(), entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(released, entry.Name()), body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.RunMigrations(ctx, db, released); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, v020Data); err != nil {
		t.Fatalf("insert v0.2.0 data: %v", err)
	}
	tables := []string{"users", "organizations", "organization_members", "properties", "work_requests", "projects", "estimates",
		"estimate_line_items", "appointments", "invoices", "invoice_payments", "project_messages", "attachments", "work_request_invites", "guest_estimates"}
	before := countRows(t, db, tables)

	// Startup migrates every time, so a second run must also be safe.
	for range 2 {
		if err := database.RunMigrations(ctx, db, testdb.MigrationsDir()); err != nil {
			t.Fatalf("upgrade: %v", err)
		}
	}
	after := countRows(t, db, tables)
	for _, table := range tables {
		if before[table] != after[table] {
			t.Errorf("%s: %d rows before upgrade, %d after", table, before[table], after[table])
		}
	}

	store := NewPostgresStore(db)
	requests, err := store.ListWorkRequests(ctx, "u_home")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]domain.WorkRequestVisibility{
		"wr_open": domain.WorkRequestVisibilityPrivate, "wr_invited": domain.WorkRequestVisibilityInviteOnly, "wr_project": domain.WorkRequestVisibilityAwarded,
	}
	for _, request := range requests {
		if request.Visibility != want[request.ID] {
			t.Errorf("%s visibility = %q, want %q", request.ID, request.Visibility, want[request.ID])
		}
	}
	detail, err := store.GetProjectDetailForHomeowner(ctx, "u_home", "proj")
	if err != nil {
		t.Fatal(err)
	}
	if len(detail.Estimates) != 1 || len(detail.Appointments) != 1 || len(detail.Messages) != 1 || len(detail.Invoices) != 1 {
		t.Fatalf("project records missing after upgrade: %+v", detail)
	}
	if invoice := detail.Invoices[0]; invoice.OutstandingAmountCents != 6000 || len(invoice.Payments) != 1 || len(invoice.Allocations) != 1 {
		t.Fatalf("invoice changed by upgrade: %+v", invoice)
	}
}
