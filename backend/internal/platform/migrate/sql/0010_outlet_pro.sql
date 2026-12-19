-- Pro per outlet (plan or 30-day trial) and the outlet's receipt and tax
-- settings. Rates are basis points: 500 = 5 %.
alter table tenant.outlet add column address text not null default '';
alter table tenant.outlet add column npwpd text not null default '';
alter table tenant.outlet add column service_rate_bp int not null default 0 check (service_rate_bp between 0 and 2000);
alter table tenant.outlet add column pb1_rate_bp int not null default 0 check (pb1_rate_bp between 0 and 1000);
alter table tenant.outlet add column plan text not null default 'basic' check (plan in ('basic', 'pro'));
alter table tenant.outlet add column pro_trial_until timestamptz;
