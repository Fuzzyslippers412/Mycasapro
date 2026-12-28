package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *PostgresStore) CreateCompletionClaim(ctx context.Context, input CreateCompletionClaimInput) (domain.ProjectCompletionClaim, error) {
	input.ContractorUserID = strings.TrimSpace(input.ContractorUserID)
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.Summary = strings.TrimSpace(input.Summary)
	if input.ContractorUserID == "" || input.ProjectID == "" || input.Summary == "" {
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
	var orgID, projectStatus string
	if err := tx.QueryRowContext(ctx, `select contractor_org_id, status from projects where id=$1 for update`, input.ProjectID).Scan(&orgID, &projectStatus); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ProjectCompletionClaim{}, ErrProjectNotFound
		}
		return domain.ProjectCompletionClaim{}, err
	}
	var member bool
	if err := tx.QueryRowContext(ctx, `select exists(select 1 from organization_members where organization_id=$1 and user_id=$2)`, orgID, input.ContractorUserID).Scan(&member); err != nil {
		return domain.ProjectCompletionClaim{}, err
	}
	if !member {
		return domain.ProjectCompletionClaim{}, ErrForbidden
	}
	if !projectAcceptsCompletionClaim(domain.ProjectStatus(projectStatus)) {
		return domain.ProjectCompletionClaim{}, ErrCompletionClaimUnavailable
	}
	var pendingChangeOrder bool
	if err := tx.QueryRowContext(ctx, `select exists(select 1 from change_orders where project_id=$1 and status=$2)`, input.ProjectID, string(domain.ChangeOrderStatusProposed)).Scan(&pendingChangeOrder); err != nil {
		return domain.ProjectCompletionClaim{}, err
	}
	if pendingChangeOrder {
		return domain.ProjectCompletionClaim{}, ErrCompletionClaimUnavailable
	}
	var pending bool
	if err := tx.QueryRowContext(ctx, `select exists(select 1 from project_completion_claims where project_id=$1 and status=$2)`, input.ProjectID, string(domain.CompletionClaimStatusSubmitted)).Scan(&pending); err != nil {
		return domain.ProjectCompletionClaim{}, err
	}
	if pending {
		return domain.ProjectCompletionClaim{}, ErrCompletionClaimUnavailable
	}
	claim := domain.ProjectCompletionClaim{
		ID: newID("claim"), ProjectID: input.ProjectID, ContractorOrgID: orgID, Summary: input.Summary,
		Status: domain.CompletionClaimStatusSubmitted, CreatedAt: now, UpdatedAt: now, Attachments: []domain.Attachment{},
	}
	if _, err := tx.ExecContext(ctx, `
		insert into project_completion_claims (id, project_id, contractor_org_id, summary, status, created_at, updated_at)
		values ($1,$2,$3,$4,$5,$6,$7)
	`, claim.ID, claim.ProjectID, claim.ContractorOrgID, claim.Summary, string(claim.Status), claim.CreatedAt, claim.UpdatedAt); err != nil {
		return domain.ProjectCompletionClaim{}, err
	}
	if _, err := tx.ExecContext(ctx, `update projects set status=$2 where id=$1`, input.ProjectID, string(domain.ProjectStatusCompletionReview)); err != nil {
		return domain.ProjectCompletionClaim{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.ProjectCompletionClaim{}, err
	}
	return claim, nil
}

func (s *PostgresStore) DecideCompletionClaim(ctx context.Context, input DecideCompletionClaimInput) (domain.ProjectCompletionClaim, error) {
	input.HomeownerUserID = strings.TrimSpace(input.HomeownerUserID)
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.ClaimID = strings.TrimSpace(input.ClaimID)
	input.DecisionNote = strings.TrimSpace(input.DecisionNote)
	if input.HomeownerUserID == "" || input.ProjectID == "" || input.ClaimID == "" || !validCompletionDecision(input.Decision) {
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
	var ownerID string
	if err := tx.QueryRowContext(ctx, `
		select p.homeowner_user_id from projects pr join properties p on p.id=pr.property_id
		where pr.id=$1 for update of pr
	`, input.ProjectID).Scan(&ownerID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ProjectCompletionClaim{}, ErrProjectNotFound
		}
		return domain.ProjectCompletionClaim{}, err
	}
	if ownerID != input.HomeownerUserID {
		return domain.ProjectCompletionClaim{}, ErrProjectNotFound
	}
	claim, err := scanCompletionClaim(tx.QueryRowContext(ctx, `
		select id, project_id, contractor_org_id, summary, status, decision_note, created_at, updated_at, decided_at
		from project_completion_claims where id=$1 and project_id=$2 for update
	`, input.ClaimID, input.ProjectID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ProjectCompletionClaim{}, ErrCompletionClaimNotFound
		}
		return domain.ProjectCompletionClaim{}, err
	}
	if claim.Status != domain.CompletionClaimStatusSubmitted {
		return domain.ProjectCompletionClaim{}, ErrCompletionClaimUnavailable
	}
	if _, err := tx.ExecContext(ctx, `
		update project_completion_claims set status=$2, decision_note=$3, updated_at=$4, decided_at=$4 where id=$1
	`, claim.ID, string(input.Decision), input.DecisionNote, now); err != nil {
		return domain.ProjectCompletionClaim{}, err
	}
	nextStatus := domain.ProjectStatusInProgress
	if input.Decision == domain.CompletionClaimStatusAccepted {
		nextStatus = domain.ProjectStatusCompleted
	}
	if _, err := tx.ExecContext(ctx, `update projects set status=$2 where id=$1`, input.ProjectID, string(nextStatus)); err != nil {
		return domain.ProjectCompletionClaim{}, err
	}
	claim.Status = input.Decision
	claim.DecisionNote = input.DecisionNote
	claim.UpdatedAt = now
	claim.DecidedAt = &now
	if err := tx.Commit(); err != nil {
		return domain.ProjectCompletionClaim{}, err
	}
	return claim, nil
}

func (s *PostgresStore) ListCompletionClaimsForProject(ctx context.Context, projectID string) ([]domain.ProjectCompletionClaim, error) {
	rows, err := s.db.QueryContext(ctx, `
		select id, project_id, contractor_org_id, summary, status, decision_note, created_at, updated_at, decided_at
		from project_completion_claims where project_id=$1 order by created_at desc
	`, strings.TrimSpace(projectID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.ProjectCompletionClaim, 0)
	for rows.Next() {
		claim, err := scanCompletionClaim(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, claim)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for index := range out {
		out[index].Attachments, err = s.ListCompletionClaimAttachments(ctx, out[index].ID)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func scanCompletionClaim(scanner interface{ Scan(...any) error }) (domain.ProjectCompletionClaim, error) {
	var claim domain.ProjectCompletionClaim
	var status string
	var decidedAt sql.NullTime
	err := scanner.Scan(&claim.ID, &claim.ProjectID, &claim.ContractorOrgID, &claim.Summary, &status, &claim.DecisionNote, &claim.CreatedAt, &claim.UpdatedAt, &decidedAt)
	claim.Status = domain.CompletionClaimStatus(status)
	if decidedAt.Valid {
		claim.DecidedAt = &decidedAt.Time
	}
	return claim, err
}
