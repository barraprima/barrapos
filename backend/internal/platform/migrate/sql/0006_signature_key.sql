-- Midtrans signs notifications with a separate Signature Secret Key
-- (Settings > Access Keys), not the Server Key.
alter table payments.provider_account add column signature_key_enc bytea;
