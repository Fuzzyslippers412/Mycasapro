package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *PostgresStore) CreateGuestProjectMessage(ctx context.Context, input CreateGuestProjectMessageInput) (domain.ProjectMessage, error) {
	input.TokenHash = strings.TrimSpace(input.TokenHash)
	input.Body = strings.TrimSpace(input.Body)
	if input.TokenHash == "" || input.Body == "" || len(input.Body) > 5000 {
		return domain.ProjectMessage{}, ErrInvalidInput
	}
	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.ProjectMessage{}, err
	}
	defer rollback(tx)
	invite, err := getInviteByTokenHashUsing(ctx, tx, input.TokenHash, now)
	if err != nil {
		return domain.ProjectMessage{}, err
	}
	var projectID, contractorName, businessName string
	if err := tx.QueryRowContext(ctx, `
		select pr.id, ge.contractor_name, ge.business_name
		from guest_estimates ge
		join projects pr on pr.id=ge.awarded_project_id
		where ge.invite_id=$1 and ge.status=$2
	`, invite.ID, string(domain.GuestEstimateStatusApproved)).Scan(&projectID, &contractorName, &businessName); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ProjectMessage{}, ErrProjectNotFound
		}
		return domain.ProjectMessage{}, err
	}
	authorLabel := strings.TrimSpace(businessName)
	if authorLabel == "" {
		authorLabel = strings.TrimSpace(contractorName)
	}
	message := domain.ProjectMessage{
		ID: newID("msg"), ProjectID: projectID, AuthorLabel: authorLabel,
		AuthorRole: domain.RoleContractor, Visibility: domain.MessageVisibilityShared,
		Body: input.Body, CreatedAt: now,
	}
	if _, err := tx.ExecContext(ctx, `
		insert into project_messages (id, project_id, author_user_id, author_label, author_role, visibility, body, created_at)
		values ($1,$2,null,$3,$4,$5,$6,$7)
	`, message.ID, message.ProjectID, message.AuthorLabel, string(message.AuthorRole), string(message.Visibility), message.Body, message.CreatedAt); err != nil {
		return domain.ProjectMessage{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.ProjectMessage{}, err
	}
	return message, nil
}
