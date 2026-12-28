alter table work_requests
    add column if not exists visibility text not null default 'private';

alter table work_requests
    add constraint work_requests_visibility_check
    check (visibility in ('private', 'invite_only', 'qualified_marketplace', 'awarded', 'closed'));

update work_requests wr
set visibility = 'awarded'
where exists (select 1 from projects p where p.work_request_id = wr.id);

update work_requests wr
set visibility = 'invite_only'
where visibility = 'private'
  and exists (select 1 from work_request_invites i where i.work_request_id = wr.id);

create table opportunity_interests (
    id text primary key,
    work_request_id text not null references work_requests(id) on delete cascade,
    contractor_org_id text not null references organizations(id) on delete cascade,
    message text not null default '',
    status text not null,
    created_at timestamptz not null,
    updated_at timestamptz not null,
    unique (work_request_id, contractor_org_id),
    check (status in ('interested', 'awarded', 'lost', 'withdrawn'))
);

create index opportunity_interests_request_idx
    on opportunity_interests(work_request_id, created_at desc);

create index opportunity_interests_org_idx
    on opportunity_interests(contractor_org_id, created_at desc);

create index work_requests_visibility_status_idx
    on work_requests(visibility, status, created_at desc);

create unique index projects_work_request_unique_idx
    on projects(work_request_id)
    where work_request_id is not null;
