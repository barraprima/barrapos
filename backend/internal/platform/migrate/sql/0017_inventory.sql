-- Absence of a row means the outlet has never counted this product.
create table catalog.stock (
    outlet_id text not null,
    item_id text not null, -- product or outlet ingredient
    quantity bigint not null check (quantity >= 0),
    minimum bigint not null check (minimum >= 0),
    revision bigint not null check (revision > 0),
    primary key (outlet_id, item_id)
);

create table catalog.stock_movement (
    outlet_id text not null,
    item_id text not null,
    revision bigint not null,
    kind text not null check (kind in ('opening','in','out','count','order','cancel')),
    delta bigint not null,
    balance bigint not null check (balance >= 0),
    minimum bigint not null,
    actor_id text not null,
    note text not null,
    order_id text,
    created_at timestamptz not null default clock_timestamp(),
    primary key (outlet_id,item_id,revision),
    foreign key (outlet_id,item_id) references catalog.stock(outlet_id,item_id)
);
create index stock_movement_order_idx on catalog.stock_movement (outlet_id,order_id) where order_id is not null;

create table catalog.ingredient (
    outlet_id text not null,
    id text not null,
    name text not null,
    unit text not null check (unit in ('g','ml','pcs')),
    primary key(outlet_id,id),
    foreign key(outlet_id,id) references catalog.stock(outlet_id,item_id)
);
create unique index ingredient_name on catalog.ingredient(outlet_id,lower(name));

create table catalog.recipe (
    outlet_id text not null,
    item_id text not null references catalog.item(id),
    revision bigint not null,
    primary key(outlet_id,item_id)
);
create table catalog.recipe_part (
    outlet_id text not null,
    item_id text not null,
    ingredient_id text not null,
    quantity bigint not null check (quantity > 0),
    primary key(outlet_id,item_id,ingredient_id),
    foreign key(outlet_id,item_id) references catalog.recipe(outlet_id,item_id),
    foreign key(outlet_id,ingredient_id) references catalog.ingredient(outlet_id,id)
);
