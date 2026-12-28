alter table project_messages
    alter column author_user_id drop not null;

alter table project_messages
    add column if not exists author_label text not null default '';
