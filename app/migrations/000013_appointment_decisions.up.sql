alter table appointments
    add column if not exists decision_note text not null default '',
    add column if not exists updated_at timestamptz,
    add column if not exists decided_at timestamptz;

update appointments
set updated_at = created_at
where updated_at is null;

alter table appointments
    alter column updated_at set default now(),
    alter column updated_at set not null;

create index if not exists idx_appointments_project_status
    on appointments(project_id, status, starts_at asc);
