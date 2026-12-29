-- Recipes can belong to a menu product or to one of its choices.
alter table catalog.recipe add column product_id text references catalog.item(id);
update catalog.recipe set product_id=item_id;
alter table catalog.recipe alter column product_id set not null;
alter table catalog.recipe drop constraint recipe_item_id_fkey;
alter table catalog.recipe add column mode text not null default 'replace'
    check(mode in ('replace','add','swap'));
alter table catalog.recipe add column source_id text;
alter table catalog.recipe add foreign key(outlet_id,source_id) references catalog.ingredient(outlet_id,id);
create index recipe_product_idx on catalog.recipe(outlet_id,product_id);

alter table catalog.stock add column sku text not null default '';
create unique index stock_sku on catalog.stock(outlet_id,lower(sku)) where sku <> '';
