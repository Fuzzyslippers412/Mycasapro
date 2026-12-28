create table if not exists change_orders (
    id text primary key,
    project_id text not null references projects(id) on delete cascade,
    contractor_org_id text not null references organizations(id) on delete cascade,
    summary text not null,
    reason text not null,
    total_delta_cents bigint not null,
    status text not null check (status in ('proposed', 'approved', 'rejected')),
    decision_note text not null default '',
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now(),
    decided_at timestamptz
);

create table if not exists change_order_line_items (
    id text primary key,
    change_order_id text not null references change_orders(id) on delete cascade,
    label text not null,
    amount_cents bigint not null check (amount_cents > 0),
    position integer not null default 0
);

create index if not exists idx_change_orders_project
    on change_orders(project_id, created_at desc);

create unique index if not exists idx_change_orders_one_proposed
    on change_orders(project_id)
    where status = 'proposed';

create index if not exists idx_change_order_line_items_order
    on change_order_line_items(change_order_id, position asc);
