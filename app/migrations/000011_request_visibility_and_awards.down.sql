drop index if exists work_requests_visibility_status_idx;
drop index if exists opportunity_interests_org_idx;
drop index if exists opportunity_interests_request_idx;
drop index if exists projects_work_request_unique_idx;
drop table if exists opportunity_interests;
alter table work_requests drop constraint if exists work_requests_visibility_check;
alter table work_requests drop column if exists visibility;
