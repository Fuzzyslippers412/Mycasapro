drop index if exists idx_invoice_payments_provider_payment;
alter table invoice_payments drop column if exists provider_payment_id;
alter table invoice_payments drop column if exists reference;
alter table invoice_payments drop column if exists method;
alter table invoice_payments drop column if exists source;
