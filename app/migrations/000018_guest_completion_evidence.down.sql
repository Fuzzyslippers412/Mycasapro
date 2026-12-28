delete from attachments where uploaded_by_user_id is null;

alter table attachments
    alter column uploaded_by_user_id set not null;
