-- Each module owns one schema. No foreign keys across schemas: other
-- modules' IDs are stored as plain text references (see SYSTEM_DESIGN §14).

create schema if not exists tenant;
create schema if not exists device;
create schema if not exists payments;
create schema if not exists push;

-- tenant -------------------------------------------------------------

create table tenant.business (
    id                  text primary key,
    name                text not null,
    time_zone           text not null default 'Asia/Jakarta',
    business_day_cutoff time not null default '00:00',
    created_at          timestamptz not null default now()
);

create table tenant.outlet (
    id                  text primary key,
    business_id         text not null references tenant.business (id),
    name                text not null,
    time_zone           text not null default 'Asia/Jakarta',
    business_day_cutoff time not null default '00:00',
    settlement_mode     text not null default 'central'
                        check (settlement_mode in ('central', 'own_account')),
    created_at          timestamptz not null default now()
);
create index outlet_business_idx on tenant.outlet (business_id);

-- device -------------------------------------------------------------

create table device.device (
    id                 text primary key,
    business_id        text not null,
    outlet_id          text not null,
    name               text not null,
    mode               text not null check (mode in ('cashier', 'kitchen')),
    announce           boolean not null default true,
    refresh_token_hash bytea not null unique,
    revoked_at         timestamptz,
    last_seen_at       timestamptz,
    last_health        jsonb,
    created_at         timestamptz not null default now()
);
create index device_outlet_active_idx on device.device (outlet_id) where revoked_at is null;

create table device.pairing (
    code        text primary key,
    business_id text not null,
    outlet_id   text not null,
    mode        text not null check (mode in ('cashier', 'kitchen')),
    expires_at  timestamptz not null,
    used_at     timestamptz,
    created_at  timestamptz not null default now()
);

-- payments -----------------------------------------------------------

create table payments.webhook_event (
    id                text primary key,
    provider          text not null,
    provider_event_id text not null,
    kind              text not null,
    body              jsonb not null,
    request_id        text not null,
    received_at       timestamptz not null default now(),
    processed_at      timestamptz,
    error             text,
    unique (provider, provider_event_id)
);

create table payments.static_qr (
    id                  text primary key,
    business_id         text not null,
    provider            text not null,
    provider_qr_ref     text not null,
    scope               text not null check (scope in ('outlet', 'business')),
    outlet_id           text,
    announce_outlet_ids text[] not null default '{}',
    created_at          timestamptz not null default now(),
    unique (provider, provider_qr_ref),
    check ((scope = 'outlet' and outlet_id is not null)
        or (scope = 'business' and outlet_id is null))
);

create table payments.payment (
    id               text primary key,
    business_id      text not null,
    outlet_id        text, -- null for business-scope static QRIS
    provider         text not null,
    provider_tx_id   text not null,
    source           text not null check (source in ('qris_static', 'qris_dynamic', 'ewallet')),
    amount           bigint not null check (amount > 0),
    issuer           text,
    paid_at          timestamptz not null,
    static_qr_id     text,
    webhook_event_id text not null,
    created_at       timestamptz not null default now(),
    unique (provider, provider_tx_id)
);
create index payment_business_paid_idx on payments.payment (business_id, paid_at desc);
create index payment_outlet_paid_idx on payments.payment (outlet_id, paid_at desc);

-- push ---------------------------------------------------------------

create table push.delivery (
    id          text primary key,
    business_id text not null,
    device_id   text not null,
    kind        text not null,
    ref_id      text not null,
    payload     jsonb not null,
    status      text not null default 'pending'
                check (status in ('pending', 'sent', 'acked', 'failed')),
    attempts    int not null default 0,
    request_id  text not null,
    created_at  timestamptz not null default now(),
    sent_at     timestamptz,
    acked_at    timestamptz,
    unique (device_id, kind, ref_id)
);
create index delivery_open_idx on push.delivery (device_id, created_at)
    where status in ('pending', 'sent');
