drop index if exists idx_appointments_project_status;

alter table appointments
    drop column if exists decided_at,
    drop column if exists updated_at,
    drop column if exists decision_note;
