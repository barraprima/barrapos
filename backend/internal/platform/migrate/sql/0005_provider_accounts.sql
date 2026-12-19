-- Aggregator accounts. With Midtrans each merchant has its own account
-- (money settles to the merchant, never to BarraPOS); the owner connects
-- it with the Server Key. outlet_id null = business account used by
-- central-settlement outlets; set = an own-account outlet.

create table payments.provider_account (
    id             text primary key,
    business_id    text not null,
    outlet_id      text,
    provider       text not null,
    environment    text not null check (environment in ('sandbox', 'production')),
    merchant_id    text not null default '',
    server_key_enc bytea not null,
    key_hint       text not null default '',
    disabled_at    timestamptz,
    created_at     timestamptz not null default now()
);
create unique index provider_account_active_idx
    on payments.provider_account (business_id, coalesce(outlet_id, ''))
    where disabled_at is null;

alter table payments.webhook_event add column account_id text;

alter table payments.static_qr add column account_id text;
alter table payments.static_qr drop constraint static_qr_provider_provider_qr_ref_key;
create unique index static_qr_ref_idx
    on payments.static_qr (provider, coalesce(account_id, ''), provider_qr_ref);

alter table payments.payment_intent add column account_id text;
alter table payments.payment_intent add column qr_image_url text not null default '';
