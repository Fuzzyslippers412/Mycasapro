drop index if exists idx_appointments_cancelled_at;

alter table appointments
    drop column if exists cancelled_at,
    drop column if exists cancellation_note;
