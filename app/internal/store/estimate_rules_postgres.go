package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func supersedeEstimatesUsing(ctx context.Context, tx *sql.Tx, projectID string, keepEstimateID string, now time.Time) error {
	_, err := tx.ExecContext(ctx, `
		update estimates
		set status=$3, updated_at=$4, decided_at=coalesce(decided_at,$4)
		where project_id=$1 and id<>$2 and status in ($5,$6)
	`, projectID, keepEstimateID, string(domain.EstimateStatusSuperseded), now,
		string(domain.EstimateStatusSent), string(domain.EstimateStatusApproved))
	return err
}

func hasApprovedEstimateUsing(ctx context.Context, tx *sql.Tx, projectID string) (bool, error) {
	var approved bool
	err := tx.QueryRowContext(ctx, `select exists(select 1 from estimates where project_id=$1 and status=$2)`,
		projectID, string(domain.EstimateStatusApproved)).Scan(&approved)
	return approved, err
}

func hasUpcomingVisitUsing(ctx context.Context, tx *sql.Tx, projectID string, now time.Time) (bool, error) {
	var upcoming bool
	err := tx.QueryRowContext(ctx, `select exists(select 1 from appointments where project_id=$1 and status=$2 and ends_at>=$3)`,
		projectID, string(domain.AppointmentStatusScheduled), now).Scan(&upcoming)
	return upcoming, err
}
