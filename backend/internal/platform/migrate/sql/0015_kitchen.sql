-- Kitchen tickets: each order batch is one ticket. A ticket reaches the
-- kitchen when it is sent: an open bill saved to a table, items added to
-- a bill, or a pay-first order once it is paid.
alter table orders.order_batch
    add column sent_at   timestamptz,
    add column status    text not null default 'new' check (status in ('new', 'cooking', 'ready', 'served')),
    add column cooking_at timestamptz,
    add column ready_at  timestamptz,
    add column served_at timestamptz;
create index order_batch_kitchen_idx on orders.order_batch (sent_at) where status <> 'served';
