package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *PostgresStore) ClaimGuestProject(ctx context.Context, input ClaimGuestProjectInput) (domain.GuestProjectClaim, error) {
	contractorUserID := strings.TrimSpace(input.ContractorUserID)
	tokenHash := strings.TrimSpace(input.TokenHash)
	if contractorUserID == "" || tokenHash == "" || input.Now.IsZero() {
		return domain.GuestProjectClaim{}, ErrInvalidInput
	}

	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return domain.GuestProjectClaim{}, err
	}
	defer rollback(tx)
	invite, err := getInviteByTokenHashUsing(ctx, tx, tokenHash, input.Now)
	if err != nil {
		return domain.GuestProjectClaim{}, err
	}

	var project domain.Project
	var projectStatus string
	var organization domain.Organization
	err = tx.QueryRowContext(ctx, `
		select pr.id, pr.property_id, pr.work_request_id, pr.contractor_org_id, pr.title, pr.status, pr.created_at, pr.started_at,
		       o.id, o.name, o.kind, o.created_at
		from guest_estimates ge
		join projects pr on pr.id=ge.awarded_project_id
		join organizations o on o.id=pr.contractor_org_id
		where ge.invite_id=$1 and ge.status=$2 and ge.awarded_project_id is not null
		for update of pr, o
	`, invite.ID, string(domain.GuestEstimateStatusApproved)).Scan(
		&project.ID, &project.PropertyID, &project.WorkRequestID, &project.ContractorOrgID, &project.Title, &projectStatus, &project.CreatedAt, &project.StartedAt,
		&organization.ID, &organization.Name, &organization.Kind, &organization.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.GuestProjectClaim{}, ErrEstimateUnavailable
	}
	if err != nil {
		return domain.GuestProjectClaim{}, err
	}
	project.Status = domain.ProjectStatus(projectStatus)

	rows, err := tx.QueryContext(ctx, `select user_id from organization_members where organization_id=$1 for update`, organization.ID)
	if err != nil {
		return domain.GuestProjectClaim{}, err
	}
	memberIDs := make([]string, 0, 1)
	for rows.Next() {
		var memberID string
		if err := rows.Scan(&memberID); err != nil {
			_ = rows.Close()
			return domain.GuestProjectClaim{}, err
		}
		memberIDs = append(memberIDs, memberID)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return domain.GuestProjectClaim{}, err
	}
	if err := rows.Close(); err != nil {
		return domain.GuestProjectClaim{}, err
	}
	if len(memberIDs) > 0 {
		if len(memberIDs) == 1 && memberIDs[0] == contractorUserID {
			if err := tx.Commit(); err != nil {
				return domain.GuestProjectClaim{}, err
			}
			return domain.GuestProjectClaim{Organization: organization, Project: project}, nil
		}
		return domain.GuestProjectClaim{}, ErrForbidden
	}

	if _, err := tx.ExecContext(ctx, `
		insert into organization_members (organization_id, user_id, role, created_at)
		values ($1,$2,$3,$4)
	`, organization.ID, contractorUserID, string(domain.RoleContractorAdmin), input.Now.UTC()); err != nil {
		return domain.GuestProjectClaim{}, err
	}
	if _, err := tx.ExecContext(ctx, `update organizations set kind='contractor' where id=$1`, organization.ID); err != nil {
		return domain.GuestProjectClaim{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.GuestProjectClaim{}, err
	}
	organization.Kind = "contractor"
	return domain.GuestProjectClaim{Organization: organization, Project: project}, nil
}
