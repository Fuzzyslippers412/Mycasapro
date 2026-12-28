create table guest_claim_confirmations (
    id text primary key,
    invite_id text not null references work_request_invites(id) on delete cascade,
    contractor_user_id text not null references users(id) on delete cascade,
    token_hash char(64) not null unique,
    expires_at timestamptz not null,
    used_at timestamptz,
    created_at timestamptz not null,
    check (expires_at > created_at)
);

create index guest_claim_confirmations_invite_idx
    on guest_claim_confirmations(invite_id, created_at desc);
