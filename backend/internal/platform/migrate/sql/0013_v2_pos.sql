-- v2 POS: PIN per account, petty cash, ledger link to orders, open bills
-- (batches of added items) and outlet tables.

-- PIN: quick switch on a phone already set up for the outlet.
alter table identity.user_account add column pin_hash bytea;
alter table identity.user_account add column pin_salt bytea;
create table staff.pin_lock (
    device_id    text primary key,
    failures     int not null default 0,
    locked_until timestamptz
);

-- Petty cash: money in or out of the drawer that is not a sale.
create table ledger.cash_move (
    id                text primary key,
    business_id       text not null,
    outlet_id         text not null,
    business_day      date not null,
    shift_id          text not null,
    member_id         text not null,
    device_id         text not null,
    direction         text not null check (direction in ('in', 'out')),
    amount            bigint not null check (amount > 0),
    category          text not null,
    note              text not null default '',
    client_request_id text not null,
    occurred_at       timestamptz not null default now(),
    unique (device_id, client_request_id)
);
create index cash_move_shift_idx on ledger.cash_move (shift_id);
create index cash_move_outlet_day_idx on ledger.cash_move (outlet_id, business_day);

-- Ledger entries point to the order they paid.
alter table ledger.entry add column order_id text;

-- Open bills: items are added in batches (each batch is one kitchen ticket).
alter table orders.order_line add column batch int not null default 1;
alter table orders.order_line alter column item_id drop not null;

create table orders.outlet_table (
    id         text primary key,
    business_id text not null,
    outlet_id  text not null,
    label      text not null,
    sort       int not null default 0,
    created_at timestamptz not null default now(),
    unique (outlet_id, label)
);

-- Each batch of items added to an open bill (one kitchen ticket each).
create table orders.order_batch (
    order_id          text not null references orders."order" (id),
    batch             int not null,
    member_id         text not null,
    client_request_id text not null,
    created_at        timestamptz not null default now(),
    primary key (order_id, batch),
    unique (order_id, client_request_id)
);
create index order_open_table_idx on orders."order" (outlet_id, table_label) where status = 'awaiting_payment';
