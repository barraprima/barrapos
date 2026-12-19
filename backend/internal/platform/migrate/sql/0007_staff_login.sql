-- Cashiers log in on the app with email and password, set by the owner
-- in the portal. The phone registers itself to the cashier's outlet on
-- first login (no pairing code). PIN sign-in stays for older devices.

alter table staff.member add column email text;
alter table staff.member add column password_hash bytea;
alter table staff.member add column password_salt bytea;
alter table staff.member alter column pin_hash drop not null;
alter table staff.member alter column pin_salt drop not null;
create unique index member_email_idx on staff.member (lower(email)) where email is not null;

-- Password lockout per email: 5 failures lock login for 5 minutes.
create table staff.login_lock (
    email        text primary key,
    failures     int not null default 0,
    locked_until timestamptz
);

-- One app installation keeps one device row per outlet across logins.
alter table device.device add column install_id text;
create index device_install_idx on device.device (install_id) where revoked_at is null;
