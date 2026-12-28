create table if not exists invoice_payment_attempts (
    id text primary key,
    invoice_id text not null references invoices(id) on delete cascade,
    project_id text not null references projects(id) on delete cascade,
    homeowner_user_id text not null references users(id) on delete cascade,
    contractor_org_id text not null references organizations(id) on delete cascade,
    provider text not null,
    provider_session_id text,
    provider_payment_id text,
    amount_cents bigint not null check (amount_cents > 0),
    currency text not null,
    status text not null,
    checkout_url text not null default '',
    checkout_expires_at timestamptz,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

create unique index if not exists idx_payment_attempts_provider_session
    on invoice_payment_attempts(provider, provider_session_id)
    where provider_session_id is not null;
create unique index if not exists idx_payment_attempts_provider_payment
    on invoice_payment_attempts(provider, provider_payment_id)
    where provider_payment_id is not null;
create unique index if not exists idx_payment_attempts_open_invoice
    on invoice_payment_attempts(invoice_id, provider)
    where status = 'pending';
create index if not exists idx_payment_attempts_invoice_created
    on invoice_payment_attempts(invoice_id, created_at desc);
