alter table projects
    add column if not exists started_at timestamptz;
