create table if not exists project_completion_claims (
    id text primary key,
    project_id text not null references projects(id) on delete cascade,
    contractor_org_id text not null references organizations(id) on delete cascade,
    summary text not null,
    status text not null,
    decision_note text not null default '',
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    decided_at timestamptz
);

create index if not exists idx_completion_claims_project
    on project_completion_claims(project_id, created_at desc);

create unique index if not exists idx_completion_claims_one_submitted
    on project_completion_claims(project_id)
    where status = 'submitted';
