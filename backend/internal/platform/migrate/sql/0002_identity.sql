-- Owner and staff portal identity, sessions and business membership,
-- plus outlet groups for multi-branch access scope (SYSTEM_DESIGN §8).

create schema if not exists identity;

create table identity.user_account (
    id         text primary key,
    phone      text not null unique, -- E.164, e.g. +6281234567890
    name       text not null default '',
    created_at timestamptz not null default now()
);

create table identity.otp (
    phone        text primary key,
    code_hash    bytea not null,
    expires_at   timestamptz not null,
    attempts     int not null default 0,
    last_sent_at timestamptz not null default now(),
    window_start timestamptz not null default now(),
    window_count int not null default 1
);

create table identity.session (
    id           text primary key,
    user_id      text not null references identity.user_account (id),
    token_hash   bytea not null unique,
    created_at   timestamptz not null default now(),
    expires_at   timestamptz not null,
    last_seen_at timestamptz not null default now(),
    revoked_at   timestamptz
);
create index session_user_idx on identity.session (user_id);

create table identity.membership (
    id               text primary key,
    user_id          text not null references identity.user_account (id),
    business_id      text not null,
    role             text not null check (role in ('owner', 'admin', 'area_manager', 'outlet_manager')),
    scope_group_ids  text[] not null default '{}',
    scope_outlet_ids text[] not null default '{}',
    created_at       timestamptz not null default now(),
    unique (user_id, business_id)
);
create index membership_business_idx on identity.membership (business_id);

create table tenant.outlet_group (
    id          text primary key,
    business_id text not null references tenant.business (id),
    name        text not null,
    created_at  timestamptz not null default now(),
    unique (business_id, name)
);

alter table tenant.outlet add column group_id text references tenant.outlet_group (id);
create index outlet_group_idx on tenant.outlet (group_id);
