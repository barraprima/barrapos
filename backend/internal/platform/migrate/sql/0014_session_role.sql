-- The POS session keeps the person's role at sign-in, so the app can show
-- owner and manager screens (Ringkasan) without a portal session.
alter table staff.session add column role text not null default 'cashier';
