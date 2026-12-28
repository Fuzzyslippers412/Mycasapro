package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *PostgresStore) CreateProjectWorkUpdate(ctx context.Context, input CreateProjectWorkUpdateInput) (domain.ProjectWorkUpdate, error) {
	input.ContractorUserID = strings.TrimSpace(input.ContractorUserID)
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.Summary = strings.TrimSpace(input.Summary)
	if input.ContractorUserID == "" || input.ProjectID == "" || !validProjectWorkUpdate(input.Kind, input.Summary) {
		return domain.ProjectWorkUpdate{}, ErrInvalidInput
	}
	now := normalizedStoreTime(input.Now)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.ProjectWorkUpdate{}, err
	}
	defer rollback(tx)
	project, err := scanStartProject(tx.QueryRowContext(ctx, projectStartSelect, input.ProjectID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ProjectWorkUpdate{}, ErrProjectNotFound
	}
	if err != nil {
		return domain.ProjectWorkUpdate{}, err
	}
	var member bool
	if err := tx.QueryRowContext(ctx, `select exists(select 1 from organization_members where organization_id=$1 and user_id=$2)`, project.ContractorOrgID, input.ContractorUserID).Scan(&member); err != nil {
		return domain.ProjectWorkUpdate{}, err
	}
	if !member {
		return domain.ProjectWorkUpdate{}, ErrForbidden
	}
	return createProjectWorkUpdatePostgres(ctx, tx, project, input.Kind, input.Summary, now)
}

func (s *PostgresStore) CreateGuestProjectWorkUpdate(ctx context.Context, input CreateGuestProjectWorkUpdateInput) (domain.ProjectWorkUpdate, error) {
	input.TokenHash = strings.TrimSpace(input.TokenHash)
	input.Summary = strings.TrimSpace(input.Summary)
	if input.TokenHash == "" || !validProjectWorkUpdate(input.Kind, input.Summary) {
		return domain.ProjectWorkUpdate{}, ErrInvalidInput
	}
	now := normalizedStoreTime(input.Now)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.ProjectWorkUpdate{}, err
	}
	defer rollback(tx)
	invite, err := getInviteByTokenHashUsing(ctx, tx, input.TokenHash, now)
	if err != nil {
		return domain.ProjectWorkUpdate{}, err
	}
	project, err := scanStartProject(tx.QueryRowContext(ctx, `
		select pr.id, pr.property_id, pr.work_request_id, pr.contractor_org_id, pr.title, pr.status, pr.created_at, pr.started_at
		from guest_estimates ge
		join projects pr on pr.id=ge.awarded_project_id
		where ge.invite_id=$1 and ge.status=$2 and ge.awarded_project_id is not null
		for update of pr
	`, invite.ID, string(domain.GuestEstimateStatusApproved)))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ProjectWorkUpdate{}, ErrProjectUnavailable
	}
	if err != nil {
		return domain.ProjectWorkUpdate{}, err
	}
	return createProjectWorkUpdatePostgres(ctx, tx, project, input.Kind, input.Summary, now)
}

func createProjectWorkUpdatePostgres(ctx context.Context, tx *sql.Tx, project domain.Project, kind domain.ProjectWorkUpdateKind, summary string, now time.Time) (domain.ProjectWorkUpdate, error) {
	nextStatus, err := projectStatusAfterWorkUpdate(project.Status, kind)
	if err != nil {
		return domain.ProjectWorkUpdate{}, err
	}
	update := domain.ProjectWorkUpdate{
		ID: newID("wrk"), ProjectID: project.ID, ContractorOrgID: project.ContractorOrgID,
		Kind: kind, Summary: summary, CreatedAt: now,
	}
	if _, err := tx.ExecContext(ctx, `
		insert into project_work_updates (id, project_id, contractor_org_id, kind, summary, created_at)
		values ($1,$2,$3,$4,$5,$6)
	`, update.ID, update.ProjectID, update.ContractorOrgID, string(update.Kind), update.Summary, update.CreatedAt); err != nil {
		return domain.ProjectWorkUpdate{}, err
	}
	if nextStatus != project.Status {
		if _, err := tx.ExecContext(ctx, `update projects set status=$2 where id=$1`, project.ID, string(nextStatus)); err != nil {
			return domain.ProjectWorkUpdate{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return domain.ProjectWorkUpdate{}, err
	}
	return update, nil
}

func (s *PostgresStore) ListProjectWorkUpdates(ctx context.Context, projectID string) ([]domain.ProjectWorkUpdate, error) {
	rows, err := s.db.QueryContext(ctx, `
		select id, project_id, contractor_org_id, kind, summary, created_at
		from project_work_updates where project_id=$1 order by created_at desc, id desc
	`, strings.TrimSpace(projectID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.ProjectWorkUpdate, 0)
	for rows.Next() {
		var update domain.ProjectWorkUpdate
		var kind string
		if err := rows.Scan(&update.ID, &update.ProjectID, &update.ContractorOrgID, &kind, &update.Summary, &update.CreatedAt); err != nil {
			return nil, err
		}
		update.Kind = domain.ProjectWorkUpdateKind(kind)
		out = append(out, update)
	}
	return out, rows.Err()
}
