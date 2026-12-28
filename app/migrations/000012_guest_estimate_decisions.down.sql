drop index if exists guest_estimates_pending_request_idx;
drop index if exists guest_estimates_awarded_project_idx;

alter table guest_estimates
    drop constraint if exists guest_estimates_status_check,
    drop column if exists decided_at,
    drop column if exists awarded_project_id,
    drop column if exists decision_note,
    drop column if exists status;
