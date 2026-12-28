delete from project_messages where author_user_id is null;

alter table project_messages
    drop column if exists author_label;

alter table project_messages
    alter column author_user_id set not null;
