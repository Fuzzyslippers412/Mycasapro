drop index if exists idx_organizations_payment_account;
alter table organizations drop column if exists payment_account_updated_at;
alter table organizations drop column if exists payment_payouts_enabled;
alter table organizations drop column if exists payment_charges_enabled;
alter table organizations drop column if exists payment_details_submitted;
alter table organizations drop column if exists payment_account_id;
alter table organizations drop column if exists payment_provider;
