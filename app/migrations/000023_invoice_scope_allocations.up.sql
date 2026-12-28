create table if not exists invoice_allocations (
    id text primary key,
    invoice_id text not null references invoices(id) on delete cascade,
    source_type text not null,
    source_id text not null,
    source_label text not null,
    amount_cents bigint not null,
    check (source_type in ('estimate', 'change_order', 'legacy')),
    check (amount_cents > 0),
    unique (invoice_id, source_type, source_id)
);

create index if not exists idx_invoice_allocations_source
    on invoice_allocations(source_type, source_id);

-- Preserve the amount of invoices created before scope allocations existed.
insert into invoice_allocations (id, invoice_id, source_type, source_id, source_label, amount_cents)
select 'ial_legacy_' || md5(i.id), i.id, 'legacy', i.project_id, 'Invoice created before scope tracking', i.amount_cents
from invoices i
where not exists (select 1 from invoice_allocations ia where ia.invoice_id=i.id);
