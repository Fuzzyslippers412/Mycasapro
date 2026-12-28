alter table appointments
    add column if not exists cancellation_note text not null default '',
    add column if not exists cancelled_at timestamptz;

create index if not exists idx_appointments_cancelled_at
    on appointments(cancelled_at)
    where cancelled_at is not null;
