create table if not exists project_work_updates (
    id text primary key,
    project_id text not null references projects(id) on delete cascade,
    contractor_org_id text not null references organizations(id) on delete cascade,
    kind text not null check (kind in ('progress', 'blocked', 'resumed')),
    summary text not null,
    created_at timestamptz not null default now()
);

create index if not exists idx_project_work_updates_project
    on project_work_updates(project_id, created_at desc);
