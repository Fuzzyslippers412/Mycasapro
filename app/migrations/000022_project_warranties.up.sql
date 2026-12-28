create table if not exists project_warranties (
    id text primary key,
    project_id text not null references projects(id) on delete cascade,
    contractor_org_id text not null references organizations(id) on delete cascade,
    title text not null,
    terms text not null,
    starts_at timestamptz not null,
    expires_at timestamptz,
    created_at timestamptz not null default now(),
    check (expires_at is null or expires_at > starts_at)
);

create index if not exists idx_project_warranties_project
    on project_warranties(project_id, starts_at desc, created_at desc);
