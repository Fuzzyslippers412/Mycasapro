alter table organizations add column if not exists payment_provider text not null default '';
alter table organizations add column if not exists payment_account_id text not null default '';
alter table organizations add column if not exists payment_details_submitted boolean not null default false;
alter table organizations add column if not exists payment_charges_enabled boolean not null default false;
alter table organizations add column if not exists payment_payouts_enabled boolean not null default false;
alter table organizations add column if not exists payment_account_updated_at timestamptz;

create unique index if not exists idx_organizations_payment_account
    on organizations(payment_provider, payment_account_id)
    where payment_provider <> '' and payment_account_id <> '';
