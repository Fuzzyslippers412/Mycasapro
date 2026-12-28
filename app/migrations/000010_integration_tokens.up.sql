create table if not exists integration_tokens (
    id text primary key,
    user_id text not null references users(id) on delete cascade,
    kind text not null,
    label text not null default '',
    token_hash text not null unique,
    created_at timestamptz not null default now(),
    last_used_at timestamptz,
    revoked_at timestamptz
);

create index if not exists idx_integration_tokens_user_kind
    on integration_tokens(user_id, kind, created_at desc);

create unique index if not exists idx_integration_tokens_one_active
    on integration_tokens(user_id, kind) where revoked_at is null;
