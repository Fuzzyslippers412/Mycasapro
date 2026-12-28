package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *PostgresStore) CreateGuestCompletionClaim(ctx context.Context, input CreateGuestCompletionClaimInput) (domain.ProjectCompletionClaim, error) {
	input.TokenHash = strings.TrimSpace(input.TokenHash)
	input.Summary = strings.TrimSpace(input.Summary)
	if input.TokenHash == "" || input.Summary == "" {
		return domain.ProjectCompletionClaim{}, ErrInvalidInput
	}
	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.ProjectCompletionClaim{}, err
	}
	defer rollback(tx)
	invite, err := getInviteByTokenHashUsing(ctx, tx, input.TokenHash, now)
	if err != nil {
		return domain.ProjectCompletionClaim{}, err
	}

	var projectID, contractorOrgID, projectStatus string
	if err := tx.QueryRowContext(ctx, `
		select pr.id, pr.contractor_org_id, pr.status
		from guest_estimates ge
		join projects pr on pr.id=ge.awarded_project_id
		where ge.invite_id=$1 and ge.status=$2
		for update of pr
	`, invite.ID, string(domain.GuestEstimateStatusApproved)).Scan(&projectID, &contractorOrgID, &projectStatus); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ProjectCompletionClaim{}, ErrCompletionClaimUnavailable
		}
		return domain.ProjectCompletionClaim{}, err
	}
	if !projectAcceptsCompletionClaim(domain.ProjectStatus(projectStatus)) {
		return domain.ProjectCompletionClaim{}, ErrCompletionClaimUnavailable
	}
	var pendingChangeOrder bool
	if err := tx.QueryRowContext(ctx, `select exists(select 1 from change_orders where project_id=$1 and status=$2)`, projectID, string(domain.ChangeOrderStatusProposed)).Scan(&pendingChangeOrder); err != nil {
		return domain.ProjectCompletionClaim{}, err
	}
	if pendingChangeOrder {
		return domain.ProjectCompletionClaim{}, ErrCompletionClaimUnavailable
	}
	var pending bool
	if err := tx.QueryRowContext(ctx, `
		select exists(select 1 from project_completion_claims where project_id=$1 and status=$2)
	`, projectID, string(domain.CompletionClaimStatusSubmitted)).Scan(&pending); err != nil {
		return domain.ProjectCompletionClaim{}, err
	}
	if pending {
		return domain.ProjectCompletionClaim{}, ErrCompletionClaimUnavailable
	}

	claim := domain.ProjectCompletionClaim{
		ID: newID("claim"), ProjectID: projectID, ContractorOrgID: contractorOrgID,
		Summary: input.Summary, Status: domain.CompletionClaimStatusSubmitted, CreatedAt: now, UpdatedAt: now,
		Attachments: []domain.Attachment{},
	}
	if _, err := tx.ExecContext(ctx, `
		insert into project_completion_claims (id, project_id, contractor_org_id, summary, status, created_at, updated_at)
		values ($1,$2,$3,$4,$5,$6,$7)
	`, claim.ID, claim.ProjectID, claim.ContractorOrgID, claim.Summary, string(claim.Status), claim.CreatedAt, claim.UpdatedAt); err != nil {
		return domain.ProjectCompletionClaim{}, err
	}
	if _, err := tx.ExecContext(ctx, `update projects set status=$2 where id=$1`, projectID, string(domain.ProjectStatusCompletionReview)); err != nil {
		return domain.ProjectCompletionClaim{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.ProjectCompletionClaim{}, err
	}
	return claim, nil
}
