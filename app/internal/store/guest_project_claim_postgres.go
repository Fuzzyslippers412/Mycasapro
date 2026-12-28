package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *PostgresStore) RequestGuestProjectClaim(ctx context.Context, input RequestGuestProjectClaimInput) (string, error) {
	if !input.valid() {
		return "", ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer rollback(tx)
	invite, err := getInviteByTokenHashUsing(ctx, tx, input.TokenHash, input.Now)
	if err != nil {
		return "", err
	}
	email, _, organization, err := lockGuestAward(ctx, tx, invite.ID)
	if err != nil {
		return "", err
	}
	claimed, err := organizationHasMembersUsing(ctx, tx, organization.ID)
	if err != nil {
		return "", err
	}
	if claimed {
		return "", ErrForbidden
	}
	now := input.Now.UTC()
	var recent int
	if err := tx.QueryRowContext(ctx, `select count(*) from guest_claim_confirmations where invite_id=$1 and created_at>$2`,
		invite.ID, now.Add(-time.Hour)).Scan(&recent); err != nil {
		return "", err
	}
	if recent >= maxClaimConfirmationsPerHour {
		return "", ErrInviteRateLimited
	}
	confirmationID := newID("gcc")
	if _, err := tx.ExecContext(ctx, `
		insert into guest_claim_confirmations (id, invite_id, contractor_user_id, token_hash, expires_at, created_at)
		values ($1,$2,$3,$4,$5,$6)
	`, confirmationID, invite.ID, input.ContractorUserID, input.ConfirmationTokenHash, input.ExpiresAt.UTC(), now); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `
		insert into email_outbox
			(id, kind, aggregate_id, recipient_email, subject, text_body, html_body, status, attempts, next_attempt_at, created_at)
		values ($1,'guest_claim',$2,$3,$4,$5,$6,'queued',0,$7,$7)
	`, newID("mail"), confirmationID, email, input.EmailSubject, input.EmailTextBody, input.EmailHTMLBody, now); err != nil {
		return "", err
	}
	return email, tx.Commit()
}

func (s *PostgresStore) ConfirmGuestProjectClaim(ctx context.Context, input ConfirmGuestProjectClaimInput) (domain.GuestProjectClaim, error) {
	if !input.valid() {
		return domain.GuestProjectClaim{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.GuestProjectClaim{}, err
	}
	defer rollback(tx)

	var confirmationID, inviteID, contractorUserID string
	var expiresAt time.Time
	var usedAt sql.NullTime
	err = tx.QueryRowContext(ctx, `
		select id, invite_id, contractor_user_id, expires_at, used_at
		from guest_claim_confirmations where token_hash=$1 for update
	`, input.ConfirmationTokenHash).Scan(&confirmationID, &inviteID, &contractorUserID, &expiresAt, &usedAt)
	if errors.Is(err, sql.ErrNoRows) || err == nil && contractorUserID != input.ContractorUserID {
		return domain.GuestProjectClaim{}, ErrClaimConfirmationInvalid
	}
	if err != nil {
		return domain.GuestProjectClaim{}, err
	}
	_, project, organization, err := lockGuestAward(ctx, tx, inviteID)
	if err != nil {
		return domain.GuestProjectClaim{}, err
	}
	if usedAt.Valid {
		var member bool
		if err := tx.QueryRowContext(ctx, `select exists(select 1 from organization_members where organization_id=$1 and user_id=$2)`,
			organization.ID, input.ContractorUserID).Scan(&member); err != nil {
			return domain.GuestProjectClaim{}, err
		}
		if member {
			return domain.GuestProjectClaim{Organization: organization, Project: project}, nil
		}
		return domain.GuestProjectClaim{}, ErrClaimConfirmationInvalid
	}
	now := input.Now.UTC()
	if !expiresAt.After(now) {
		return domain.GuestProjectClaim{}, ErrClaimConfirmationInvalid
	}
	var inviteExpiresAt time.Time
	var inviteRevokedAt sql.NullTime
	if err := tx.QueryRowContext(ctx, `select expires_at, revoked_at from work_request_invites where id=$1 for update`, inviteID).
		Scan(&inviteExpiresAt, &inviteRevokedAt); err != nil {
		return domain.GuestProjectClaim{}, err
	}
	if inviteRevokedAt.Valid {
		return domain.GuestProjectClaim{}, ErrInviteRevoked
	}
	if !inviteExpiresAt.After(now) {
		return domain.GuestProjectClaim{}, ErrInviteExpired
	}
	claimed, err := organizationHasMembersUsing(ctx, tx, organization.ID)
	if err != nil {
		return domain.GuestProjectClaim{}, err
	}
	if claimed {
		return domain.GuestProjectClaim{}, ErrForbidden
	}
	if _, err := tx.ExecContext(ctx, `
		insert into organization_members (organization_id, user_id, role, created_at) values ($1,$2,$3,$4)
	`, organization.ID, input.ContractorUserID, string(domain.RoleContractorAdmin), now); err != nil {
		return domain.GuestProjectClaim{}, err
	}
	if _, err := tx.ExecContext(ctx, `update organizations set kind='contractor' where id=$1`, organization.ID); err != nil {
		return domain.GuestProjectClaim{}, err
	}
	if _, err := tx.ExecContext(ctx, `update guest_claim_confirmations set used_at=$2 where id=$1`, confirmationID, now); err != nil {
		return domain.GuestProjectClaim{}, err
	}
	// The account replaces the private link, so a forwarded copy stops working.
	if _, err := tx.ExecContext(ctx, `update work_request_invites set revoked_at=$2 where id=$1`, inviteID, now); err != nil {
		return domain.GuestProjectClaim{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.GuestProjectClaim{}, err
	}
	organization.Kind = "contractor"
	return domain.GuestProjectClaim{Organization: organization, Project: project}, nil
}

// lockGuestAward returns the estimate email, project, and organization won through an invitation.
func lockGuestAward(ctx context.Context, tx *sql.Tx, inviteID string) (string, domain.Project, domain.Organization, error) {
	var email, status string
	var project domain.Project
	var organization domain.Organization
	err := tx.QueryRowContext(ctx, `
		select ge.email, pr.id, pr.property_id, pr.work_request_id, pr.contractor_org_id, pr.title, pr.status, pr.created_at, pr.started_at,
		       o.id, o.name, o.kind, o.created_at
		from guest_estimates ge
		join projects pr on pr.id=ge.awarded_project_id
		join organizations o on o.id=pr.contractor_org_id
		where ge.invite_id=$1 and ge.status=$2
		for update of pr, o
	`, inviteID, string(domain.GuestEstimateStatusApproved)).Scan(
		&email, &project.ID, &project.PropertyID, &project.WorkRequestID, &project.ContractorOrgID, &project.Title, &status, &project.CreatedAt, &project.StartedAt,
		&organization.ID, &organization.Name, &organization.Kind, &organization.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return "", domain.Project{}, domain.Organization{}, ErrEstimateUnavailable
	}
	project.Status = domain.ProjectStatus(status)
	return email, project, organization, err
}

func organizationHasMembersUsing(ctx context.Context, tx *sql.Tx, organizationID string) (bool, error) {
	var exists bool
	err := tx.QueryRowContext(ctx, `select exists(select 1 from organization_members where organization_id=$1)`, organizationID).Scan(&exists)
	return exists, err
}
