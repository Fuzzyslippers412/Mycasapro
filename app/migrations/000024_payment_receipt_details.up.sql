alter table invoice_payments add column if not exists source text not null default 'manual';
alter table invoice_payments add column if not exists method text not null default 'other';
alter table invoice_payments add column if not exists reference text not null default '';
alter table invoice_payments add column if not exists provider_payment_id text;

create unique index if not exists idx_invoice_payments_provider_payment
    on invoice_payments(provider_payment_id)
    where provider_payment_id is not null;
