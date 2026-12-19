-- Pro orders: cart checkout at the cashier (later: table orders, kitchen).
-- Lines keep a snapshot of names and prices.
create schema if not exists orders;

create table orders.counter (
    outlet_id    text not null,
    business_day date not null,
    last         int not null,
    primary key (outlet_id, business_day)
);

create table orders."order" (
    id                text primary key,
    business_id       text not null,
    outlet_id         text not null,
    number            text not null,
    business_day      date not null,
    status            text not null check (status in ('awaiting_payment', 'paid', 'cancelled')),
    source            text not null default 'pos' check (source in ('pos', 'table')),
    type              text not null check (type in ('dine_in', 'take_away')),
    table_label       text not null default '',
    customer_name     text not null default '',
    note              text not null default '',
    subtotal          bigint not null,
    discount          bigint not null default 0,
    service           bigint not null default 0,
    tax               bigint not null default 0,
    total             bigint not null,
    service_rate_bp   int not null default 0,
    pb1_rate_bp       int not null default 0,
    paid_amount       bigint not null default 0,
    device_id         text not null default '',
    member_id         text not null default '',
    shift_id          text not null default '',
    client_request_id text not null,
    receipt_token     text not null unique,
    created_at        timestamptz not null default now(),
    paid_at           timestamptz,
    cancelled_at      timestamptz,
    unique (device_id, client_request_id)
);
create index order_outlet_day_idx on orders."order" (outlet_id, business_day desc);

create table orders.order_line (
    id         text primary key,
    order_id   text not null references orders."order" (id),
    item_id    text not null,
    name       text not null,
    unit_price bigint not null,
    qty        int not null check (qty > 0),
    options    jsonb not null default '[]',
    note       text not null default '',
    line_total bigint not null,
    sort       int not null default 0
);
create index order_line_order_idx on orders.order_line (order_id);

create table orders.order_payment (
    id         text primary key,
    order_id   text not null references orders."order" (id),
    method     text not null check (method in ('qris', 'cash')),
    amount     bigint not null check (amount > 0),
    tendered   bigint,
    change     bigint,
    payment_id text,
    ledger_ref text,
    issuer     text not null default '',
    created_at timestamptz not null default now()
);
create unique index order_payment_payment_idx on orders.order_payment (payment_id) where payment_id is not null;

alter table payments.payment_intent add column order_id text;
