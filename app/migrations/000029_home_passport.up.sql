create table home_spaces (
    id text primary key,
    property_id text not null references properties(id) on delete cascade,
    name text not null,
    floor_or_zone text not null default '',
    notes text not null default '',
    created_at timestamptz not null default now()
);

create index home_spaces_property_idx
    on home_spaces(property_id, created_at asc);

create table home_assets (
    id text primary key,
    property_id text not null references properties(id) on delete cascade,
    space_id text references home_spaces(id) on delete set null,
    name text not null,
    category text not null,
    manufacturer text not null default '',
    model_number text not null default '',
    serial_number text not null default '',
    installed_on date,
    warranty_expires_on date,
    notes text not null default '',
    created_at timestamptz not null default now()
);

create index home_assets_property_idx
    on home_assets(property_id, created_at desc);

create table home_documents (
    id text primary key,
    property_id text not null references properties(id) on delete cascade,
    asset_id text references home_assets(id) on delete set null,
    title text not null,
    doc_type text not null,
    file_name text not null,
    content_type text not null,
    size_bytes bigint not null check (size_bytes > 0),
    storage_key text not null,
    created_at timestamptz not null default now()
);

create index home_documents_property_idx
    on home_documents(property_id, created_at desc);

create table home_team_members (
    id text primary key,
    property_id text not null references properties(id) on delete cascade,
    contractor_org_id text references organizations(id) on delete set null,
    display_name text not null,
    trade text not null default '',
    phone text not null default '',
    email text not null default '',
    notes text not null default '',
    last_project_id text references projects(id) on delete set null,
    created_at timestamptz not null default now()
);

create index home_team_members_property_idx
    on home_team_members(property_id, created_at desc);
