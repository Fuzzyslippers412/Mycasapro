package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

const projectStartSelect = `
	select id, property_id, work_request_id, contractor_org_id, title, status, created_at, started_at
	from projects
	where id=$1
	for update
`

func (s *PostgresStore) StartProjectWork(ctx context.Context, input StartProjectWorkInput) (domain.Project, error) {
	input.ContractorUserID = strings.TrimSpace(input.ContractorUserID)
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	if input.ContractorUserID == "" || input.ProjectID == "" {
		return domain.Project{}, ErrInvalidInput
	}
	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Project{}, err
	}
	defer rollback(tx)
	project, err := scanStartProject(tx.QueryRowContext(ctx, projectStartSelect, input.ProjectID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Project{}, ErrProjectNotFound
	}
	if err != nil {
		return domain.Project{}, err
	}
	var member bool
	if err := tx.QueryRowContext(ctx, `select exists(select 1 from organization_members where organization_id=$1 and user_id=$2)`, project.ContractorOrgID, input.ContractorUserID).Scan(&member); err != nil {
		return domain.Project{}, err
	}
	if !member {
		return domain.Project{}, ErrForbidden
	}
	approved, err := hasApprovedEstimateUsing(ctx, tx, project.ID)
	if err != nil {
		return domain.Project{}, err
	}
	project, err = startProjectWork(&project, approved, now)
	if err != nil {
		return domain.Project{}, err
	}
	if _, err := tx.ExecContext(ctx, `update projects set status=$2, started_at=coalesce(started_at,$3) where id=$1`, project.ID, string(project.Status), now); err != nil {
		return domain.Project{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Project{}, err
	}
	return project, nil
}

func (s *PostgresStore) StartGuestProjectWork(ctx context.Context, input StartGuestProjectWorkInput) (domain.Project, error) {
	input.TokenHash = strings.TrimSpace(input.TokenHash)
	if input.TokenHash == "" {
		return domain.Project{}, ErrInvalidInput
	}
	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.Project{}, err
	}
	defer rollback(tx)
	invite, err := getInviteByTokenHashUsing(ctx, tx, input.TokenHash, now)
	if err != nil {
		return domain.Project{}, err
	}
	project, err := scanStartProject(tx.QueryRowContext(ctx, `
		select pr.id, pr.property_id, pr.work_request_id, pr.contractor_org_id, pr.title, pr.status, pr.created_at, pr.started_at
		from guest_estimates ge
		join projects pr on pr.id=ge.awarded_project_id
		where ge.invite_id=$1 and ge.status=$2 and ge.awarded_project_id is not null
		for update of pr
	`, invite.ID, string(domain.GuestEstimateStatusApproved)))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Project{}, ErrProjectUnavailable
	}
	if err != nil {
		return domain.Project{}, err
	}
	approved, err := hasApprovedEstimateUsing(ctx, tx, project.ID)
	if err != nil {
		return domain.Project{}, err
	}
	project, err = startProjectWork(&project, approved, now)
	if err != nil {
		return domain.Project{}, err
	}
	if _, err := tx.ExecContext(ctx, `update projects set status=$2, started_at=coalesce(started_at,$3) where id=$1`, project.ID, string(project.Status), now); err != nil {
		return domain.Project{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Project{}, err
	}
	return project, nil
}

func scanStartProject(scanner interface{ Scan(...any) error }) (domain.Project, error) {
	var project domain.Project
	var status string
	err := scanner.Scan(&project.ID, &project.PropertyID, &project.WorkRequestID, &project.ContractorOrgID, &project.Title, &status, &project.CreatedAt, &project.StartedAt)
	project.Status = domain.ProjectStatus(status)
	return project, err
}
