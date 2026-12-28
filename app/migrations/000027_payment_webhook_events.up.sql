create table if not exists payment_webhook_events (
    provider_event_id text primary key,
    provider text not null,
    event_type text not null,
    payload_sha256 text not null,
    status text not null,
    rejection_reason text not null default '',
    created_at timestamptz not null default now(),
    processed_at timestamptz
);

create index if not exists idx_payment_webhook_events_created
    on payment_webhook_events(created_at desc);
