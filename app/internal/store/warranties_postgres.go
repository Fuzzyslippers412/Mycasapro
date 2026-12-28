package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *PostgresStore) CreateProjectWarranty(ctx context.Context, input CreateProjectWarrantyInput) (domain.ProjectWarranty, error) {
	input.ContractorUserID = strings.TrimSpace(input.ContractorUserID)
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	title, terms, startsAt, expiresAt, now, ok := normalizeWarranty(input.Title, input.Terms, input.StartsAt, input.ExpiresAt, input.Now)
	if input.ContractorUserID == "" || input.ProjectID == "" || !ok {
		return domain.ProjectWarranty{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.ProjectWarranty{}, err
	}
	defer rollback(tx)
	project, err := scanStartProject(tx.QueryRowContext(ctx, projectStartSelect, input.ProjectID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ProjectWarranty{}, ErrProjectNotFound
	}
	if err != nil {
		return domain.ProjectWarranty{}, err
	}
	var member bool
	if err := tx.QueryRowContext(ctx, `select exists(select 1 from organization_members where organization_id=$1 and user_id=$2)`, project.ContractorOrgID, input.ContractorUserID).Scan(&member); err != nil {
		return domain.ProjectWarranty{}, err
	}
	if !member {
		return domain.ProjectWarranty{}, ErrForbidden
	}
	return createProjectWarrantyPostgres(ctx, tx, project, title, terms, startsAt, expiresAt, now)
}

func (s *PostgresStore) CreateGuestProjectWarranty(ctx context.Context, input CreateGuestProjectWarrantyInput) (domain.ProjectWarranty, error) {
	input.TokenHash = strings.TrimSpace(input.TokenHash)
	title, terms, startsAt, expiresAt, now, ok := normalizeWarranty(input.Title, input.Terms, input.StartsAt, input.ExpiresAt, input.Now)
	if input.TokenHash == "" || !ok {
		return domain.ProjectWarranty{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.ProjectWarranty{}, err
	}
	defer rollback(tx)
	invite, err := getInviteByTokenHashUsing(ctx, tx, input.TokenHash, now)
	if err != nil {
		return domain.ProjectWarranty{}, err
	}
	project, err := scanStartProject(tx.QueryRowContext(ctx, `
		select pr.id, pr.property_id, pr.work_request_id, pr.contractor_org_id, pr.title, pr.status, pr.created_at, pr.started_at
		from guest_estimates ge
		join projects pr on pr.id=ge.awarded_project_id
		where ge.invite_id=$1 and ge.status=$2 and ge.awarded_project_id is not null
		for update of pr
	`, invite.ID, string(domain.GuestEstimateStatusApproved)))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ProjectWarranty{}, ErrWarrantyUnavailable
	}
	if err != nil {
		return domain.ProjectWarranty{}, err
	}
	return createProjectWarrantyPostgres(ctx, tx, project, title, terms, startsAt, expiresAt, now)
}

func createProjectWarrantyPostgres(ctx context.Context, tx *sql.Tx, project domain.Project, title, terms string, startsAt time.Time, expiresAt *time.Time, now time.Time) (domain.ProjectWarranty, error) {
	if project.Status != domain.ProjectStatusCompleted {
		return domain.ProjectWarranty{}, ErrWarrantyUnavailable
	}
	warranty := domain.ProjectWarranty{
		ID: newID("war"), ProjectID: project.ID, ContractorOrgID: project.ContractorOrgID,
		Title: title, Terms: terms, StartsAt: startsAt, ExpiresAt: expiresAt, CreatedAt: now,
	}
	if _, err := tx.ExecContext(ctx, `
		insert into project_warranties (id, project_id, contractor_org_id, title, terms, starts_at, expires_at, created_at)
		values ($1,$2,$3,$4,$5,$6,$7,$8)
	`, warranty.ID, warranty.ProjectID, warranty.ContractorOrgID, warranty.Title, warranty.Terms, warranty.StartsAt, warranty.ExpiresAt, warranty.CreatedAt); err != nil {
		return domain.ProjectWarranty{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.ProjectWarranty{}, err
	}
	return warranty, nil
}

func (s *PostgresStore) ListProjectWarranties(ctx context.Context, projectID string) ([]domain.ProjectWarranty, error) {
	rows, err := s.db.QueryContext(ctx, `
		select id, project_id, contractor_org_id, title, terms, starts_at, expires_at, created_at
		from project_warranties where project_id=$1 order by starts_at desc, created_at desc, id desc
	`, strings.TrimSpace(projectID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.ProjectWarranty, 0)
	for rows.Next() {
		warranty, scanErr := scanProjectWarranty(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, warranty)
	}
	return out, rows.Err()
}

func scanProjectWarranty(scanner interface{ Scan(...any) error }) (domain.ProjectWarranty, error) {
	var warranty domain.ProjectWarranty
	var expiresAt sql.NullTime
	err := scanner.Scan(&warranty.ID, &warranty.ProjectID, &warranty.ContractorOrgID, &warranty.Title, &warranty.Terms, &warranty.StartsAt, &expiresAt, &warranty.CreatedAt)
	if expiresAt.Valid {
		warranty.ExpiresAt = &expiresAt.Time
	}
	return warranty, err
}
