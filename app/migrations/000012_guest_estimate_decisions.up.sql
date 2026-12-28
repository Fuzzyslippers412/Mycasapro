alter table guest_estimates
    add column status text not null default 'submitted',
    add column decision_note text not null default '',
    add column awarded_project_id text references projects(id) on delete set null,
    add column decided_at timestamptz;

alter table guest_estimates
    add constraint guest_estimates_status_check
    check (status in ('submitted', 'approved', 'rejected'));

create unique index guest_estimates_awarded_project_idx
    on guest_estimates(awarded_project_id)
    where awarded_project_id is not null;

create index guest_estimates_pending_request_idx
    on guest_estimates(work_request_id, created_at desc)
    where status = 'submitted';
