package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func (s *PostgresStore) CreateOpportunityInterest(ctx context.Context, input CreateOpportunityInterestInput) (domain.OpportunityInterest, error) {
	contractorUserID := strings.TrimSpace(input.ContractorUserID)
	organizationID := strings.TrimSpace(input.OrganizationID)
	workRequestID := strings.TrimSpace(input.WorkRequestID)
	if contractorUserID == "" || organizationID == "" || workRequestID == "" {
		return domain.OpportunityInterest{}, ErrInvalidInput
	}

	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return domain.OpportunityInterest{}, err
	}
	defer rollback(tx)

	var organizationName string
	if err := tx.QueryRowContext(ctx, `
		select o.name
		from organizations o
		join organization_members m on m.organization_id=o.id
		where o.id=$1 and m.user_id=$2
	`, organizationID, contractorUserID).Scan(&organizationName); errors.Is(err, sql.ErrNoRows) {
		return domain.OpportunityInterest{}, ErrForbidden
	} else if err != nil {
		return domain.OpportunityInterest{}, err
	}

	var status, visibility string
	if err := tx.QueryRowContext(ctx, `select status, visibility from work_requests where id=$1 for update`, workRequestID).Scan(&status, &visibility); errors.Is(err, sql.ErrNoRows) {
		return domain.OpportunityInterest{}, ErrWorkRequestNotFound
	} else if err != nil {
		return domain.OpportunityInterest{}, err
	}
	workRequest := domain.WorkRequest{Status: domain.WorkRequestStatus(status), Visibility: domain.WorkRequestVisibility(visibility)}
	if workRequest.Visibility != domain.WorkRequestVisibilityQualifiedMarketplace || !isWorkRequestAvailable(workRequest) {
		return domain.OpportunityInterest{}, ErrWorkRequestUnavailable
	}

	now := time.Now().UTC()
	interest := domain.OpportunityInterest{
		ID: newID("interest"), WorkRequestID: workRequestID, ContractorOrgID: organizationID,
		OrganizationName: organizationName, Message: strings.TrimSpace(input.Message),
		Status: domain.OpportunityInterestStatusInterested, CreatedAt: now, UpdatedAt: now,
	}
	result, err := tx.ExecContext(ctx, `
		insert into opportunity_interests (id, work_request_id, contractor_org_id, message, status, created_at, updated_at)
		values ($1,$2,$3,$4,$5,$6,$6)
		on conflict (work_request_id, contractor_org_id) do nothing
	`, interest.ID, interest.WorkRequestID, interest.ContractorOrgID, interest.Message, string(interest.Status), now)
	if err != nil {
		return domain.OpportunityInterest{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return domain.OpportunityInterest{}, err
	}
	if rows == 0 {
		interest, err = scanOpportunityInterest(tx.QueryRowContext(ctx, `
			select i.id, i.work_request_id, i.contractor_org_id, o.name, i.message, i.status, i.created_at, i.updated_at
			from opportunity_interests i join organizations o on o.id=i.contractor_org_id
			where i.work_request_id=$1 and i.contractor_org_id=$2
		`, workRequestID, organizationID))
		if err != nil {
			return domain.OpportunityInterest{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return domain.OpportunityInterest{}, err
	}
	return interest, nil
}

func (s *PostgresStore) ListOpportunityInterests(ctx context.Context, homeownerUserID string, workRequestID string) ([]domain.OpportunityInterest, error) {
	var owned bool
	if err := s.db.QueryRowContext(ctx, `select exists(select 1 from work_requests where id=$1 and requested_by_user_id=$2)`,
		strings.TrimSpace(workRequestID), strings.TrimSpace(homeownerUserID)).Scan(&owned); err != nil {
		return nil, err
	}
	if !owned {
		return nil, ErrWorkRequestNotFound
	}
	rows, err := s.db.QueryContext(ctx, `
		select i.id, i.work_request_id, i.contractor_org_id, o.name, i.message, i.status, i.created_at, i.updated_at
		from opportunity_interests i join organizations o on o.id=i.contractor_org_id
		where i.work_request_id=$1
		order by i.created_at desc, i.id desc
	`, strings.TrimSpace(workRequestID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.OpportunityInterest, 0)
	for rows.Next() {
		interest, err := scanOpportunityInterest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, interest)
	}
	return out, rows.Err()
}

func (s *PostgresStore) opportunityInterestsForContractor(ctx context.Context, contractorUserID string) (map[string][]domain.OpportunityInterest, error) {
	rows, err := s.db.QueryContext(ctx, `
		select i.id, i.work_request_id, i.contractor_org_id, o.name, i.message, i.status, i.created_at, i.updated_at
		from opportunity_interests i
		join organizations o on o.id=i.contractor_org_id
		join organization_members m on m.organization_id=i.contractor_org_id
		where m.user_id=$1
		order by i.created_at asc, i.id asc
	`, strings.TrimSpace(contractorUserID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string][]domain.OpportunityInterest)
	for rows.Next() {
		interest, err := scanOpportunityInterest(rows)
		if err != nil {
			return nil, err
		}
		out[interest.WorkRequestID] = append(out[interest.WorkRequestID], interest)
	}
	return out, rows.Err()
}

func (s *PostgresStore) AwardOpportunityInterest(ctx context.Context, input AwardOpportunityInterestInput) (domain.Project, error) {
	homeownerUserID := strings.TrimSpace(input.HomeownerUserID)
	workRequestID := strings.TrimSpace(input.WorkRequestID)
	interestID := strings.TrimSpace(input.InterestID)
	if homeownerUserID == "" || workRequestID == "" || interestID == "" {
		return domain.Project{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return domain.Project{}, err
	}
	defer rollback(tx)

	workRequest, err := scanWorkRequest(tx.QueryRowContext(ctx, `
		select id, property_id, requested_by_user_id, title, category, area, urgency, description, preferred_timing, status, visibility, created_at
		from work_requests where id=$1 and requested_by_user_id=$2 for update
	`, workRequestID, homeownerUserID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Project{}, ErrWorkRequestNotFound
	}
	if err != nil {
		return domain.Project{}, err
	}
	if !isWorkRequestAvailable(workRequest) {
		return domain.Project{}, ErrWorkRequestUnavailable
	}

	interest, err := scanOpportunityInterest(tx.QueryRowContext(ctx, `
		select i.id, i.work_request_id, i.contractor_org_id, o.name, i.message, i.status, i.created_at, i.updated_at
		from opportunity_interests i join organizations o on o.id=i.contractor_org_id
		where i.id=$1 and i.work_request_id=$2 for update
	`, interestID, workRequestID))
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, ErrOpportunityInterestNotFound) {
		return domain.Project{}, ErrOpportunityInterestNotFound
	}
	if err != nil {
		return domain.Project{}, err
	}
	if interest.Status != domain.OpportunityInterestStatusInterested {
		return domain.Project{}, ErrWorkRequestUnavailable
	}
	var alreadyAwarded bool
	if err := tx.QueryRowContext(ctx, `select exists(select 1 from projects where work_request_id=$1)`, workRequestID).Scan(&alreadyAwarded); err != nil {
		return domain.Project{}, err
	}
	if alreadyAwarded {
		return domain.Project{}, ErrWorkRequestUnavailable
	}

	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = workRequest.Title
	}
	now := time.Now().UTC()
	project := domain.Project{
		ID: newID("proj"), PropertyID: workRequest.PropertyID, WorkRequestID: workRequest.ID,
		ContractorOrgID: interest.ContractorOrgID, Title: title, Status: domain.ProjectStatusDraft, CreatedAt: now,
	}
	if _, err := tx.ExecContext(ctx, `
		insert into projects (id, property_id, work_request_id, contractor_org_id, title, status, created_at)
		values ($1,$2,$3,$4,$5,$6,$7)
	`, project.ID, project.PropertyID, project.WorkRequestID, project.ContractorOrgID, project.Title, string(project.Status), project.CreatedAt); err != nil {
		return domain.Project{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		update work_requests set status=$2, visibility=$3 where id=$1
	`, workRequest.ID, string(domain.WorkRequestStatusConverted), string(domain.WorkRequestVisibilityAwarded)); err != nil {
		return domain.Project{}, err
	}
	if err := revokeCompetingInvitesUsing(ctx, tx, workRequest.ID, "", now); err != nil {
		return domain.Project{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		update opportunity_interests
		set status=case when id=$2 then $3 else $4 end, updated_at=$5
		where work_request_id=$1 and status=$6
	`, workRequest.ID, interest.ID, string(domain.OpportunityInterestStatusAwarded), string(domain.OpportunityInterestStatusLost), now,
		string(domain.OpportunityInterestStatusInterested)); err != nil {
		return domain.Project{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		insert into property_assignments (property_id, organization_id, relationship_type, created_at)
		values ($1,$2,'service_provider',$3)
		on conflict (property_id, organization_id) do update set relationship_type=excluded.relationship_type
	`, project.PropertyID, project.ContractorOrgID, now); err != nil {
		return domain.Project{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Project{}, err
	}
	return project, nil
}

func scanOpportunityInterest(scanner interface{ Scan(...any) error }) (domain.OpportunityInterest, error) {
	var interest domain.OpportunityInterest
	var status string
	err := scanner.Scan(&interest.ID, &interest.WorkRequestID, &interest.ContractorOrgID, &interest.OrganizationName,
		&interest.Message, &status, &interest.CreatedAt, &interest.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.OpportunityInterest{}, ErrOpportunityInterestNotFound
	}
	if err != nil {
		return domain.OpportunityInterest{}, err
	}
	interest.Status = domain.OpportunityInterestStatus(status)
	return interest, nil
}
