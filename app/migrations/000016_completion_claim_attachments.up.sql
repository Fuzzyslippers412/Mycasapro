create table if not exists completion_claim_attachments (
    completion_claim_id text not null references project_completion_claims(id) on delete cascade,
    attachment_id text not null references attachments(id) on delete cascade,
    primary key (completion_claim_id, attachment_id)
);

create index if not exists idx_completion_claim_attachments_attachment
    on completion_claim_attachments(attachment_id);
