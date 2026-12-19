-- One account per person (identity.user_account) with a role per
-- business. 'cashier' is a role like the others: POS only, never the
-- portal. staff.member becomes the POS profile of an account (shifts and
-- ledger entries point to it); it is created on first POS login.

alter table identity.membership drop constraint membership_role_check;
alter table identity.membership add constraint membership_role_check
    check (role in ('owner', 'admin', 'area_manager', 'outlet_manager', 'cashier'));
alter table identity.membership add column disabled_at timestamptz;

alter table staff.member add column user_id text;
create unique index member_user_idx on staff.member (business_id, user_id) where user_id is not null;

-- Move existing email cashiers to accounts with a cashier membership.
insert into identity.user_account (id, email, name, password_hash, password_salt)
select 'usr_' || substr(m.id, 5), lower(m.email), m.name, m.password_hash, m.password_salt
from staff.member m
where m.email is not null and m.password_hash is not null
  and not exists (select 1 from identity.user_account u where lower(u.email) = lower(m.email));

update staff.member m set user_id = u.id
from identity.user_account u
where m.email is not null and lower(u.email) = lower(m.email);

insert into identity.membership (id, user_id, business_id, role, scope_outlet_ids, disabled_at)
select 'mem_' || substr(m.id, 5), m.user_id, m.business_id, 'cashier',
       coalesce((select array_agg(mo.outlet_id order by mo.outlet_id) from staff.member_outlet mo where mo.member_id = m.id), '{}'),
       case when m.active then null else now() end
from staff.member m
where m.user_id is not null
on conflict (user_id, business_id) do nothing;

-- PIN sign-in is gone; credentials live only in identity.
drop table staff.device_lock;
drop table staff.login_lock;
alter table staff.member drop column pin_hash, drop column pin_salt,
    drop column email, drop column password_hash, drop column password_salt;
drop table staff.member_outlet;
