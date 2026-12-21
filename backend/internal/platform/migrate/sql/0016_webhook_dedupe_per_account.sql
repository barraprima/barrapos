-- Webhooks are deduplicated per payment account. One aggregator merchant
-- can notify several of our URLs for the same event (dashboard URL and the
-- per-charge URL); the copy for the wrong account must not hide the right
-- one. Payments stay unique by (provider, provider_tx_id).
alter table payments.webhook_event drop constraint webhook_event_provider_provider_event_id_key;
create unique index webhook_event_account_event_idx
    on payments.webhook_event (provider, coalesce(account_id, ''), provider_event_id);
