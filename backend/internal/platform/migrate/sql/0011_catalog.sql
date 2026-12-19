-- Pro menu. Items belong to the business (or to one outlet when
-- outlet_id is set). Option groups model variants (pick 1) and add-ons
-- (pick 0..n). outlet_item overrides price, hides or marks sold out.
create schema if not exists catalog;

create table catalog.category (
    id          text primary key,
    business_id text not null,
    name        text not null,
    sort        int not null default 0,
    created_at  timestamptz not null default now()
);
create index category_business_idx on catalog.category (business_id);

create table catalog.item (
    id          text primary key,
    business_id text not null,
    outlet_id   text,
    category_id text references catalog.category (id) on delete set null,
    name        text not null,
    description text not null default '',
    base_price  bigint not null check (base_price >= 0),
    sort        int not null default 0,
    archived_at timestamptz,
    updated_at  timestamptz not null default now(),
    created_at  timestamptz not null default now()
);
create index item_business_idx on catalog.item (business_id) where archived_at is null;

create table catalog.option_group (
    id         text primary key,
    item_id    text not null references catalog.item (id) on delete cascade,
    name       text not null,
    min_select int not null default 0 check (min_select >= 0),
    max_select int not null default 1 check (max_select >= 1),
    sort       int not null default 0
);
create index option_group_item_idx on catalog.option_group (item_id);

create table catalog.option (
    id          text primary key,
    group_id    text not null references catalog.option_group (id) on delete cascade,
    name        text not null,
    price_delta bigint not null default 0,
    sort        int not null default 0
);
create index option_group_idx on catalog.option (group_id);

create table catalog.outlet_item (
    item_id     text not null references catalog.item (id) on delete cascade,
    outlet_id   text not null,
    price       bigint check (price >= 0),
    hidden      boolean not null default false,
    available   boolean not null default true,
    sold_out_at timestamptz,
    primary key (item_id, outlet_id)
);
