package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *PostgresStore) CreateChangeOrder(ctx context.Context, input CreateChangeOrderInput) (domain.ChangeOrder, error) {
	input.ContractorUserID = strings.TrimSpace(input.ContractorUserID)
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	summary, reason, items, total, ok := normalizeChangeOrder(input.Summary, input.Reason, input.LineItems)
	if input.ContractorUserID == "" || input.ProjectID == "" || !ok {
		return domain.ChangeOrder{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.ChangeOrder{}, err
	}
	defer rollback(tx)
	project, err := scanStartProject(tx.QueryRowContext(ctx, projectStartSelect, input.ProjectID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ChangeOrder{}, ErrProjectNotFound
	}
	if err != nil {
		return domain.ChangeOrder{}, err
	}
	var member bool
	if err := tx.QueryRowContext(ctx, `select exists(select 1 from organization_members where organization_id=$1 and user_id=$2)`, project.ContractorOrgID, input.ContractorUserID).Scan(&member); err != nil {
		return domain.ChangeOrder{}, err
	}
	if !member {
		return domain.ChangeOrder{}, ErrForbidden
	}
	return createChangeOrderPostgres(ctx, tx, project, summary, reason, items, total, normalizedStoreTime(input.Now))
}

func (s *PostgresStore) CreateGuestChangeOrder(ctx context.Context, input CreateGuestChangeOrderInput) (domain.ChangeOrder, error) {
	input.TokenHash = strings.TrimSpace(input.TokenHash)
	summary, reason, items, total, ok := normalizeChangeOrder(input.Summary, input.Reason, input.LineItems)
	if input.TokenHash == "" || !ok {
		return domain.ChangeOrder{}, ErrInvalidInput
	}
	now := normalizedStoreTime(input.Now)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.ChangeOrder{}, err
	}
	defer rollback(tx)
	invite, err := getInviteByTokenHashUsing(ctx, tx, input.TokenHash, now)
	if err != nil {
		return domain.ChangeOrder{}, err
	}
	project, err := scanStartProject(tx.QueryRowContext(ctx, `
		select pr.id, pr.property_id, pr.work_request_id, pr.contractor_org_id, pr.title, pr.status, pr.created_at, pr.started_at
		from guest_estimates ge
		join projects pr on pr.id=ge.awarded_project_id
		where ge.invite_id=$1 and ge.status=$2 and ge.awarded_project_id is not null
		for update of pr
	`, invite.ID, string(domain.GuestEstimateStatusApproved)))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ChangeOrder{}, ErrProjectUnavailable
	}
	if err != nil {
		return domain.ChangeOrder{}, err
	}
	return createChangeOrderPostgres(ctx, tx, project, summary, reason, items, total, now)
}

func createChangeOrderPostgres(ctx context.Context, tx *sql.Tx, project domain.Project, summary, reason string, items []ChangeOrderLineItemInput, total int64, now time.Time) (domain.ChangeOrder, error) {
	if !projectAcceptsChangeOrder(project.Status) {
		return domain.ChangeOrder{}, ErrChangeOrderUnavailable
	}
	var pending bool
	if err := tx.QueryRowContext(ctx, `select exists(select 1 from change_orders where project_id=$1 and status=$2)`, project.ID, string(domain.ChangeOrderStatusProposed)).Scan(&pending); err != nil {
		return domain.ChangeOrder{}, err
	}
	if pending {
		return domain.ChangeOrder{}, ErrChangeOrderUnavailable
	}
	changeOrder := domain.ChangeOrder{
		ID: newID("chg"), ProjectID: project.ID, ContractorOrgID: project.ContractorOrgID,
		Summary: summary, Reason: reason, TotalDeltaCents: total, Status: domain.ChangeOrderStatusProposed,
		LineItems: make([]domain.ChangeOrderLineItem, 0, len(items)), CreatedAt: now, UpdatedAt: now,
	}
	if _, err := tx.ExecContext(ctx, `
		insert into change_orders (id, project_id, contractor_org_id, summary, reason, total_delta_cents, status, created_at, updated_at)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9)
	`, changeOrder.ID, changeOrder.ProjectID, changeOrder.ContractorOrgID, changeOrder.Summary, changeOrder.Reason,
		changeOrder.TotalDeltaCents, string(changeOrder.Status), changeOrder.CreatedAt, changeOrder.UpdatedAt); err != nil {
		return domain.ChangeOrder{}, err
	}
	for position, item := range items {
		lineItem := domain.ChangeOrderLineItem{
			ID: newID("cli"), ChangeOrderID: changeOrder.ID, Label: item.Label,
			AmountCents: item.AmountCents, Position: position,
		}
		if _, err := tx.ExecContext(ctx, `
			insert into change_order_line_items (id, change_order_id, label, amount_cents, position)
			values ($1,$2,$3,$4,$5)
		`, lineItem.ID, lineItem.ChangeOrderID, lineItem.Label, lineItem.AmountCents, lineItem.Position); err != nil {
			return domain.ChangeOrder{}, err
		}
		changeOrder.LineItems = append(changeOrder.LineItems, lineItem)
	}
	if err := tx.Commit(); err != nil {
		return domain.ChangeOrder{}, err
	}
	return changeOrder, nil
}

func (s *PostgresStore) DecideChangeOrder(ctx context.Context, input DecideChangeOrderInput) (domain.ChangeOrder, error) {
	input.HomeownerUserID = strings.TrimSpace(input.HomeownerUserID)
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.ChangeOrderID = strings.TrimSpace(input.ChangeOrderID)
	input.DecisionNote = strings.TrimSpace(input.DecisionNote)
	if input.HomeownerUserID == "" || input.ProjectID == "" || input.ChangeOrderID == "" ||
		!validChangeOrderDecision(input.Decision, input.DecisionNote) {
		return domain.ChangeOrder{}, ErrInvalidInput
	}
	now := normalizedStoreTime(input.Now)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.ChangeOrder{}, err
	}
	defer rollback(tx)
	var ownerID string
	if err := tx.QueryRowContext(ctx, `
		select p.homeowner_user_id from projects pr join properties p on p.id=pr.property_id
		where pr.id=$1 for update of pr
	`, input.ProjectID).Scan(&ownerID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ChangeOrder{}, ErrProjectNotFound
		}
		return domain.ChangeOrder{}, err
	}
	if ownerID != input.HomeownerUserID {
		return domain.ChangeOrder{}, ErrProjectNotFound
	}
	changeOrder, err := scanChangeOrder(tx.QueryRowContext(ctx, changeOrderSelect+` where co.id=$1 and co.project_id=$2 for update`, input.ChangeOrderID, input.ProjectID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ChangeOrder{}, ErrChangeOrderNotFound
	}
	if err != nil {
		return domain.ChangeOrder{}, err
	}
	if changeOrder.Status != domain.ChangeOrderStatusProposed {
		return domain.ChangeOrder{}, ErrChangeOrderUnavailable
	}
	if _, err := tx.ExecContext(ctx, `
		update change_orders set status=$2, decision_note=$3, updated_at=$4, decided_at=$4 where id=$1
	`, changeOrder.ID, string(input.Decision), input.DecisionNote, now); err != nil {
		return domain.ChangeOrder{}, err
	}
	changeOrder.Status = input.Decision
	changeOrder.DecisionNote = input.DecisionNote
	changeOrder.UpdatedAt = now
	changeOrder.DecidedAt = &now
	changeOrder.LineItems, err = listChangeOrderLineItemsUsing(ctx, tx, changeOrder.ID)
	if err != nil {
		return domain.ChangeOrder{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.ChangeOrder{}, err
	}
	return changeOrder, nil
}

func (s *PostgresStore) ListChangeOrdersForProject(ctx context.Context, projectID string) ([]domain.ChangeOrder, error) {
	rows, err := s.db.QueryContext(ctx, changeOrderSelect+` where co.project_id=$1 order by co.created_at desc, co.id desc`, strings.TrimSpace(projectID))
	if err != nil {
		return nil, err
	}
	out := make([]domain.ChangeOrder, 0)
	for rows.Next() {
		changeOrder, scanErr := scanChangeOrder(rows)
		if scanErr != nil {
			_ = rows.Close()
			return nil, scanErr
		}
		out = append(out, changeOrder)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for index := range out {
		out[index].LineItems, err = listChangeOrderLineItemsUsing(ctx, s.db, out[index].ID)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

const changeOrderSelect = `
	select co.id, co.project_id, co.contractor_org_id, co.summary, co.reason, co.total_delta_cents,
	       co.status, co.decision_note, co.created_at, co.updated_at, co.decided_at
	from change_orders co`

func scanChangeOrder(scanner interface{ Scan(...any) error }) (domain.ChangeOrder, error) {
	var changeOrder domain.ChangeOrder
	var status string
	var decidedAt sql.NullTime
	err := scanner.Scan(
		&changeOrder.ID, &changeOrder.ProjectID, &changeOrder.ContractorOrgID, &changeOrder.Summary,
		&changeOrder.Reason, &changeOrder.TotalDeltaCents, &status, &changeOrder.DecisionNote,
		&changeOrder.CreatedAt, &changeOrder.UpdatedAt, &decidedAt,
	)
	changeOrder.Status = domain.ChangeOrderStatus(status)
	changeOrder.LineItems = []domain.ChangeOrderLineItem{}
	if decidedAt.Valid {
		changeOrder.DecidedAt = &decidedAt.Time
	}
	return changeOrder, err
}

func listChangeOrderLineItemsUsing(ctx context.Context, queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, changeOrderID string) ([]domain.ChangeOrderLineItem, error) {
	rows, err := queryer.QueryContext(ctx, `
		select id, change_order_id, label, amount_cents, position
		from change_order_line_items where change_order_id=$1 order by position asc, id asc
	`, changeOrderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.ChangeOrderLineItem, 0)
	for rows.Next() {
		var item domain.ChangeOrderLineItem
		if err := rows.Scan(&item.ID, &item.ChangeOrderID, &item.Label, &item.AmountCents, &item.Position); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
