-- Existing outlets keep both checkout options until explicitly configured.
create table payments.outlet_methods (
    outlet_id text primary key,
    business_id text not null,
    cash boolean not null,
    qris_dynamic boolean not null,
    revision bigint not null check (revision > 0),
    updated_by text not null,
    updated_at timestamptz not null default now(),
    check (cash or qris_dynamic)
);
create index outlet_methods_business on payments.outlet_methods (business_id);
