-- Owners and portal members log in with email and password. Phone + OTP
-- stays possible for accounts that have a phone.

alter table identity.user_account alter column phone drop not null;
alter table identity.user_account add column email text;
alter table identity.user_account add column password_hash bytea;
alter table identity.user_account add column password_salt bytea;
create unique index user_account_email_idx on identity.user_account (lower(email)) where email is not null;

create table identity.login_lock (
    email        text primary key,
    failures     int not null default 0,
    locked_until timestamptz
);
