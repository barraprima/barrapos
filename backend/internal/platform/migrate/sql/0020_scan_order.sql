alter table orders.outlet_table add column scan_key text unique;
create table orders.scan_request (
 id text primary key,
 guest_key text unique not null,
 scan_key text references orders.outlet_table(scan_key) on delete set null on update set null,
 outlet_id text not null,
 label text not null,
 customer_name text not null,
 lines jsonb not null,
 priced jsonb not null,
 total bigint not null,
 created_at timestamptz not null default now(),
 wants_qris boolean not null default false,
 rejected boolean not null default false,
 order_id text unique references orders."order"(id)
);
create index scan_pending on orders.scan_request(outlet_id,created_at) where not rejected and order_id is null;
create index scan_table on orders.scan_request(scan_key);
create index payment_intent_order_pending on payments.payment_intent(order_id) where status='pending' and order_id is not null;
