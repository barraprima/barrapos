-- Dynamic QRIS: one payment intent per amount the cashier enters.

create table payments.payment_intent (
    id                text primary key,
    business_id       text not null,
    outlet_id         text not null,
    device_id         text not null,
    member_id         text not null,
    shift_id          text not null,
    provider          text not null,
    provider_ref      text not null default '',
    amount            bigint not null check (amount > 0),
    note              text not null default '',
    qr_string         text not null,
    status            text not null default 'pending'
                      check (status in ('pending', 'paid', 'expired', 'cancelled', 'paid_late')),
    expires_at        timestamptz not null,
    paid_at           timestamptz,
    payment_id        text,
    client_request_id text not null,
    created_at        timestamptz not null default now(),
    unique (device_id, client_request_id)
);
create index payment_intent_pending_idx on payments.payment_intent (expires_at) where status = 'pending';

alter table payments.payment add column intent_id text;
