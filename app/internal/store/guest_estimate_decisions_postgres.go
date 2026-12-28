package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *PostgresStore) DecideGuestEstimate(ctx context.Context, input DecideGuestEstimateInput) (domain.GuestEstimateDecision, error) {
	homeownerUserID := strings.TrimSpace(input.HomeownerUserID)
	workRequestID := strings.TrimSpace(input.WorkRequestID)
	estimateID := strings.TrimSpace(input.GuestEstimateID)
	note := strings.TrimSpace(input.DecisionNote)
	if homeownerUserID == "" || workRequestID == "" || estimateID == "" || len(note) > 1000 ||
		(input.Decision != domain.GuestEstimateStatusApproved && input.Decision != domain.GuestEstimateStatusRejected) {
		return domain.GuestEstimateDecision{}, ErrInvalidInput
	}
	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return domain.GuestEstimateDecision{}, err
	}
	defer rollback(tx)

	workRequest, err := scanWorkRequest(tx.QueryRowContext(ctx, `
		select id, property_id, requested_by_user_id, title, category, area, urgency, description,
		       preferred_timing, status, visibility, created_at
		from work_requests where id=$1 and requested_by_user_id=$2 for update
	`, workRequestID, homeownerUserID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.GuestEstimateDecision{}, ErrWorkRequestNotFound
	}
	if err != nil {
		return domain.GuestEstimateDecision{}, err
	}

	guestEstimate, err := scanGuestEstimate(tx.QueryRowContext(ctx, `
		select id, invite_id, work_request_id, contractor_name, business_name, email, summary, notes,
		       available_timing, total_amount_cents, status, decision_note, awarded_project_id, created_at, decided_at
		from guest_estimates where id=$1 and work_request_id=$2 for update
	`, estimateID, workRequestID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.GuestEstimateDecision{}, ErrEstimateNotFound
	}
	if err != nil {
		return domain.GuestEstimateDecision{}, err
	}
	if guestEstimate.Status != domain.GuestEstimateStatusSubmitted {
		return domain.GuestEstimateDecision{}, ErrEstimateUnavailable
	}
	guestEstimate.LineItems, err = listGuestEstimateLineItemsUsing(ctx, tx, guestEstimate.ID)
	if err != nil {
		return domain.GuestEstimateDecision{}, err
	}

	if input.Decision == domain.GuestEstimateStatusRejected {
		if _, err := tx.ExecContext(ctx, `
			update guest_estimates set status=$2, decision_note=$3, decided_at=$4 where id=$1 and status=$5
		`, guestEstimate.ID, string(domain.GuestEstimateStatusRejected), note, now, string(domain.GuestEstimateStatusSubmitted)); err != nil {
			return domain.GuestEstimateDecision{}, err
		}
		if _, err := tx.ExecContext(ctx, `
			update work_requests set status=$2
			where id=$1 and status=$3
			  and not exists (select 1 from guest_estimates where work_request_id=$1 and status=$4)
		`, workRequest.ID, string(domain.WorkRequestStatusReviewing), string(domain.WorkRequestStatusQuoted), string(domain.GuestEstimateStatusSubmitted)); err != nil {
			return domain.GuestEstimateDecision{}, err
		}
		if err := tx.Commit(); err != nil {
			return domain.GuestEstimateDecision{}, err
		}
		guestEstimate.Status = domain.GuestEstimateStatusRejected
		guestEstimate.DecisionNote = note
		guestEstimate.DecidedAt = &now
		return domain.GuestEstimateDecision{Estimate: guestEstimate}, nil
	}

	if !isWorkRequestAvailable(workRequest) {
		return domain.GuestEstimateDecision{}, ErrWorkRequestUnavailable
	}
	var alreadyAwarded bool
	if err := tx.QueryRowContext(ctx, `select exists(select 1 from projects where work_request_id=$1)`, workRequest.ID).Scan(&alreadyAwarded); err != nil {
		return domain.GuestEstimateDecision{}, err
	}
	if alreadyAwarded {
		return domain.GuestEstimateDecision{}, ErrWorkRequestUnavailable
	}

	organizationName := strings.TrimSpace(guestEstimate.BusinessName)
	if organizationName == "" {
		organizationName = guestEstimate.ContractorName
	}
	organization := domain.Organization{
		ID: newID("org"), Name: organizationName, Kind: "external_contractor", CreatedAt: now,
	}
	if _, err := tx.ExecContext(ctx, `
		insert into organizations (id, name, kind, created_at) values ($1,$2,$3,$4)
	`, organization.ID, organization.Name, organization.Kind, organization.CreatedAt); err != nil {
		return domain.GuestEstimateDecision{}, err
	}

	project := domain.Project{
		ID: newID("proj"), PropertyID: workRequest.PropertyID, WorkRequestID: workRequest.ID,
		ContractorOrgID: organization.ID, Title: workRequest.Title, Status: domain.ProjectStatusApproved, CreatedAt: now,
	}
	if _, err := tx.ExecContext(ctx, `
		insert into projects (id, property_id, work_request_id, contractor_org_id, title, status, created_at)
		values ($1,$2,$3,$4,$5,$6,$7)
	`, project.ID, project.PropertyID, project.WorkRequestID, project.ContractorOrgID, project.Title, string(project.Status), project.CreatedAt); err != nil {
		return domain.GuestEstimateDecision{}, err
	}

	canonicalEstimate := domain.Estimate{
		ID: newID("est"), ProjectID: project.ID, ContractorOrgID: organization.ID,
		Summary: guestEstimate.Summary, Notes: guestEstimate.Notes, TotalAmountCents: guestEstimate.TotalAmountCents,
		Status: domain.EstimateStatusApproved, CreatedAt: guestEstimate.CreatedAt, UpdatedAt: now,
		SentAt: &guestEstimate.CreatedAt, DecidedAt: &now,
	}
	if _, err := tx.ExecContext(ctx, `
		insert into estimates
			(id, project_id, contractor_org_id, summary, notes, deposit_amount_cents, total_amount_cents, status, created_at, updated_at, sent_at, decided_at)
		values ($1,$2,$3,$4,$5,0,$6,$7,$8,$9,$10,$11)
	`, canonicalEstimate.ID, canonicalEstimate.ProjectID, canonicalEstimate.ContractorOrgID, canonicalEstimate.Summary,
		canonicalEstimate.Notes, canonicalEstimate.TotalAmountCents, string(canonicalEstimate.Status), canonicalEstimate.CreatedAt,
		canonicalEstimate.UpdatedAt, canonicalEstimate.SentAt, canonicalEstimate.DecidedAt); err != nil {
		return domain.GuestEstimateDecision{}, err
	}
	for _, item := range guestEstimate.LineItems {
		if _, err := tx.ExecContext(ctx, `
			insert into estimate_line_items (id, estimate_id, label, amount_cents, position) values ($1,$2,$3,$4,$5)
		`, newID("eli"), canonicalEstimate.ID, item.Label, item.AmountCents, item.Position); err != nil {
			return domain.GuestEstimateDecision{}, err
		}
	}

	if _, err := tx.ExecContext(ctx, `
		insert into property_assignments (property_id, organization_id, relationship_type, created_at)
		values ($1,$2,'service_provider',$3)
		on conflict (property_id, organization_id) do update set relationship_type=excluded.relationship_type
	`, project.PropertyID, project.ContractorOrgID, now); err != nil {
		return domain.GuestEstimateDecision{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		update work_requests set status=$2, visibility=$3 where id=$1
	`, workRequest.ID, string(domain.WorkRequestStatusConverted), string(domain.WorkRequestVisibilityAwarded)); err != nil {
		return domain.GuestEstimateDecision{}, err
	}
	if err := revokeCompetingInvitesUsing(ctx, tx, workRequest.ID, guestEstimate.InviteID, now); err != nil {
		return domain.GuestEstimateDecision{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		update work_request_invites set expires_at=greatest(expires_at,$2) where id=$1
	`, guestEstimate.InviteID, now.Add(guestProjectAccessLifetime)); err != nil {
		return domain.GuestEstimateDecision{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		update guest_estimates
		set status=$2, decision_note=$3, awarded_project_id=$4, decided_at=$5
		where id=$1 and status=$6
	`, guestEstimate.ID, string(domain.GuestEstimateStatusApproved), note, project.ID, now, string(domain.GuestEstimateStatusSubmitted)); err != nil {
		return domain.GuestEstimateDecision{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		update guest_estimates
		set status=$2, decision_note='Another estimate was selected.', decided_at=$3
		where work_request_id=$1 and id<>$4 and status=$5
	`, workRequest.ID, string(domain.GuestEstimateStatusRejected), now, guestEstimate.ID, string(domain.GuestEstimateStatusSubmitted)); err != nil {
		return domain.GuestEstimateDecision{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		update opportunity_interests set status=$2, updated_at=$3 where work_request_id=$1 and status=$4
	`, workRequest.ID, string(domain.OpportunityInterestStatusLost), now, string(domain.OpportunityInterestStatusInterested)); err != nil {
		return domain.GuestEstimateDecision{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.GuestEstimateDecision{}, err
	}
	guestEstimate.Status = domain.GuestEstimateStatusApproved
	guestEstimate.DecisionNote = note
	guestEstimate.AwardedProjectID = project.ID
	guestEstimate.DecidedAt = &now
	return domain.GuestEstimateDecision{Estimate: guestEstimate, Project: &project}, nil
}
