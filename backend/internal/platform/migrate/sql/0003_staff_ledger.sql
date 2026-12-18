-- Cashier staff, PIN sign-in on a device, shifts, and the money ledger.

create schema if not exists staff;
create schema if not exists ledger;

-- staff --------------------------------------------------------------

create table staff.member (
    id          text primary key,
    business_id text not null,
    name        text not null,
    pin_hash    bytea not null,
    pin_salt    bytea not null,
    active      boolean not null default true,
    created_at  timestamptz not null default now()
);
create index member_business_idx on staff.member (business_id);

create table staff.member_outlet (
    member_id text not null references staff.member (id),
    outlet_id text not null,
    primary key (member_id, outlet_id)
);
create index member_outlet_outlet_idx on staff.member_outlet (outlet_id);

-- PIN lockout per device: 5 failures lock PIN entry for 5 minutes.
create table staff.device_lock (
    device_id    text primary key,
    failures     int not null default 0,
    locked_until timestamptz
);

create table staff.session (
    id          text primary key,
    token_hash  bytea not null unique,
    member_id   text not null references staff.member (id),
    business_id text not null,
    outlet_id   text not null,
    device_id   text not null,
    started_at  timestamptz not null default now(),
    ended_at    timestamptz
);
create index staff_session_device_idx on staff.session (device_id) where ended_at is null;

create table staff.shift (
    id              text primary key,
    business_id     text not null,
    outlet_id       text not null,
    device_id       text not null,
    member_id       text not null references staff.member (id),
    opened_at       timestamptz not null default now(),
    opening_cash    bigint not null check (opening_cash >= 0),
    closed_at       timestamptz,
    expected_cash   bigint,
    counted_cash    bigint,
    variance        bigint,
    variance_reason text
);
-- One open shift per device.
create unique index shift_open_device_idx on staff.shift (device_id) where closed_at is null;
create index shift_outlet_idx on staff.shift (outlet_id, opened_at desc);

-- ledger -------------------------------------------------------------

create table ledger.entry (
    id                text primary key,
    business_id       text not null,
    outlet_id         text,          -- null for business-scope static QRIS
    business_day      date not null, -- outlet's day, after its cut-off time
    method            text not null check (method in ('qris_static', 'qris_dynamic', 'ewallet', 'cash')),
    kind              text not null default 'sale' check (kind in ('sale', 'refund', 'void')),
    amount            bigint not null, -- rupiah; negative for refunds and voids
    payment_id        text unique,
    shift_id          text,
    member_id         text,
    device_id         text,
    note              text not null default '',
    issuer            text not null default '',
    client_request_id text,
    occurred_at       timestamptz not null,
    created_at        timestamptz not null default now(),
    unique (device_id, client_request_id)
);
create index entry_business_day_idx on ledger.entry (business_id, business_day);
create index entry_outlet_day_idx on ledger.entry (outlet_id, business_day);
create index entry_shift_idx on ledger.entry (shift_id);

-- Pre-aggregated per outlet and business day, for dashboards over many outlets.
create table ledger.daily_summary (
    business_id  text not null,
    outlet_key   text not null, -- outlet id, or '' for business-scope static QRIS
    business_day date not null,
    method       text not null,
    gross        bigint not null default 0,
    tx_count     int not null default 0,
    primary key (business_id, outlet_key, business_day, method)
);
