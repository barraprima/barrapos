# BarraPOS: System Design

| | |
|---|---|
| Status | v0.3: decisions taken for development (infrastructure, push, module rules, request IDs) |
| Date | 2026-12-19 |
| Related | [PRD.md](PRD.md), mockups (design canvas) |
| Scope | Basic (soundbox) and Pro (kasir, menu, ordering, kitchen) |

---

## 1. Goals that shape the design

The design is driven by a few hard requirements from the PRD. Everything else is ordinary CRUD.

| # | Requirement | Design consequence |
|---|---|---|
| G1 | Webhook to sound under 5 s (p95) | Dedicated webhook ingress, push over a persistent WebSocket, no polling on the critical path |
| G2 | Never announce twice, never announce an unpaid payment | Idempotency keyed on the provider transaction ID at every hop: ingress, ledger, push, device |
| G3 | Webhook ingress 99.9% available, even during deploys | Ingress is its own small service with its own deploy, separate from the API |
| G4 | Static QRIS is backend only | Static payments enter only through the webhook; no device endpoint can create or edit them |
| G5 | BarraPOS never holds money | We store payment facts reported by the aggregator. We never move funds. |
| G6 | One aggregator now, a second one later | Payment provider behind a Go interface from day one |
| G7 | Small team, small scale at first | Few deployables, one Postgres, managed services where possible |

### Scale assumptions

| | P1 (6 months) | Plan for (2 years) |
|---|---|---|
| Outlets | 200 | 2.000 |
| Devices online | 300 | 4.000 |
| Payments per outlet per day | 150 | 300 |
| Payments per day | 30.000 | 600.000 |
| Peak payments per second (lunch) | ~3 | ~40 |
| Orders per day (Pro) | small | 300.000 |

This fits on one small server and one managed Postgres with large headroom (section 11). The design avoids Kafka, Kubernetes-only tools and microservice sprawl until the numbers say otherwise.

---

## 2. Architecture overview

One Go binary, started as separate processes (roles). This is a modular monolith, not microservices; section 14 lists the rules that keep later extraction cheap.

```
  Payment aggregator (PJP): QRIS, e-wallet, KYC, settlement
        │ webhooks                         ▲ REST (create QR, status, reports)
        ▼                                  │
 ┌──────────────────────── Lightsail server (Singapore) ──────────────────────┐
 │  barrapos ingress ──┐                                                       │
 │  (webhooks)         │ insert event + job (one transaction)                  │
 │                     ▼                                                       │
 │  barrapos worker ◀── Postgres (Lightsail managed): data + River job queue   │
 │  (River jobs)       ▲            │ LISTEN/NOTIFY push_delivery              │
 │                     │            ▼                                          │
 │  barrapos api ──────┘      barrapos push ── WebSocket ──▶ Android app       │
 │  (REST: app, portal, ops)  (gateway)     + FCM wake-up    (cashier/kitchen) │
 └─────────────────────────────────────────────────────────────────────────────┘
        ▲ HTTPS
        ├── portal (Next.js static on Cloudflare Pages): owner + ops
        └── menu   (Next.js static on Cloudflare Pages): table menu, receipts
  Side services: S3 (files, backups), FCM (free), Cloudflare (DNS, TLS, CDN).
  No WhatsApp Business API: recaps stay in the portal and in push notifications.
```

### Deployables

| Deployable | Language | Public? | Scales by | Notes |
|---|---|---|---|---|
| `ingress` | Go | Yes (aggregator only) | Replicas (stateless) | Smallest possible code. Verify, store, enqueue, return 200. |
| `api` | Go | Yes | Replicas (stateless) | REST for app, portal and menu. All business rules. |
| `worker` | Go | No | Replicas (job queue) | Async jobs: payments, announcements, retries, reconciliation, recaps, billing. |
| `push` | Go | Yes (devices) | Replicas (connections) | WebSocket gateway. One connection per device. Deployed rarely, so `api` deploys never disconnect phones. |
| `migrate` | Go | No | One-off job | Runs schema migrations before a deploy. Never at service start-up. |
| `portal` | Next.js (static export) | Yes | Cloudflare Pages | Owner portal and internal ops console (role-gated). |
| `menu` | Next.js (static export) | Yes | Cloudflare Pages | Customer web menu, order status, digital receipt. Separate domain. |
| Android app | Flutter + native Kotlin module | n/a | n/a | One APK. Mode per device: cashier or kitchen. Foreground service, WebSocket, audio and Bluetooth printing live in Kotlin; Flutter draws the screens. |

All Go roles are one binary, `barrapos <role>` (`ingress`, `api`, `push`, `worker`, `migrate`, and `all` for local development). They share domain code but run and restart separately.

---

## 3. Backend services

### 3.1 `ingress`: webhook receiver

**Job:** accept every aggregator callback fast and never lose one.

Routes:
- `POST /hooks/{provider}/payment` — QRIS (static and dynamic) and e-wallet payment results for merchants.
- `POST /hooks/{provider}/onboarding` — sub-merchant KYC status changes.
- `POST /hooks/{provider}/settlement` — settlement reports, if the provider sends them.
- `POST /hooks/{provider}/billing` — Barraprima's own subscription invoices paid by merchants.

Steps for each request:
1. Verify the signature or callback token with the provider adapter (secret from the secret manager).
2. Insert the raw body into `webhook_event` with a unique key `(provider, provider_event_id)`. On conflict, return 200 and stop.
3. Enqueue a job `process_webhook(event_id)` in the same transaction.
4. Return 200. Target under 100 ms.

Rules:
- No business logic, no calls back to the provider, no push. Those happen in `worker`.
- Depends only on Postgres. If Postgres is down, return 5xx so the aggregator retries.
- At least 2 replicas in different zones. Deployed on its own schedule; it changes rarely.
- Invalid signatures: return 401, log, count in a metric, alert on spikes.

### 3.2 `api`: core API

One Go service, organised as modules with clear boundaries. Each module owns its tables. Modules call each other through Go interfaces, not through each other's tables.

| Module | Responsibility | Package |
|---|---|---|
| `identity` | Sign-up (phone OTP), sessions, portal users, roles and outlet scope, internal staff accounts | All |
| `tenant` | Business, outlet groups, outlets (branches), opening hours, time zone, tables, settlement mode | All |
| `device` | Pairing, device credentials, mode (cashier/kitchen), settings, health reports | All |
| `staff` | Cashier accounts, PIN, shift open and close | All |
| `onboarding` | KYC/KYB forms, document upload, submission to the provider, status | All |
| `payments` | Payment intents (dynamic QRIS, e-wallet), payments, static QR registry, provider adapters | All |
| `ledger` | One entry per money movement: QRIS, e-wallet, cash, refund records, voids | All |
| `catalog` | Categories, items, variants, add-ons, outlet prices, availability | Pro |
| `orders` | Cart checkout, table orders, order state machine, kitchen tickets | Pro |
| `receipts` | Receipt snapshot, digital receipt link (shared through a `wa.me` link from the cashier's own WhatsApp, no API cost) | Pro |
| `reports` | Dashboards, exports, daily recap content | All (more in Pro) |
| `billing` | Plans, trials, subscriptions, invoices, entitlements | All |
| `ops` | Internal support views: outlet health, recent webhooks, deliveries, reconciliation | Internal |

API surfaces (same service, different auth and route prefixes):

| Prefix | Client | Auth |
|---|---|---|
| `/v1/app/*` | Android app | Device access token + staff session (PIN) |
| `/v1/portal/*` | Owner portal | Owner session (cookie, HTTP-only) |
| `/v1/public/*` | Web menu, digital receipt | Signed table token or receipt token; rate-limited |
| `/v1/ops/*` | Internal ops console | Internal account + 2FA, IP allowlist |

Live updates for the portal (dashboard, order list) use **Server-Sent Events** from `api`. `api` listens to Postgres `LISTEN/NOTIFY` on business-scoped channels. The web menu order status page uses SSE as well, with polling every 5 s as a fallback.

### 3.3 `worker`: async jobs and push dispatch

Runs jobs from the Postgres job queue (proposal: [River](https://riverqueue.com), Go-native, transactional enqueue). Job types:

| Job | Trigger | What it does |
|---|---|---|
| `process_webhook` | ingress | Parse with the provider adapter, optionally confirm status with the provider's GET API, upsert `payment`, write `ledger_entry`, update the intent or order, enqueue `deliver_announcement` |
| `push.announce_payment` | payment confirmed | Create one `delivery` per target device, `NOTIFY push_delivery`, send FCM wake-up, schedule `push.check_ack` |
| `push.check_ack` | +10 s | Re-publish unacked deliveries, up to 3 times. Then mark the device unhealthy and alert the owner. |
| `deliver_order_event` | order state change | Push to kitchen and cashier devices; trigger auto-print rules |
| `expire_intents` | every minute | Mark dynamic QRIS intents past expiry as `expired` |
| `poll_recent_payments` | every 2 min during opening hours | Webhook gap detector: list the provider's last 15 min of payments per sub-merchant; anything missing goes through the normal pipeline |
| `reconcile_daily` | 1 hour after each outlet's business day cut-off | Compare yesterday's ledger with the provider report; create missing payments (no announcement), flag mismatches |
| `sync_settlements` | every hour | Pull settlement status for the portal's settlement view |
| `sync_onboarding` | every 30 min + webhook | Refresh KYC status for submissions under review |
| `send_daily_recap` | outlet business day cut-off | Build recap; show in the portal and send a push notification to the owner |
| `billing_cycle` | daily | Issue invoices, send reminders, end trials, apply grace period rules |
| `device_health_scan` | every minute | Devices with no heartbeat for 3 min during opening hours: alert owner |

Delivery is **at least once** everywhere; every consumer is idempotent.

### 3.4 `push`: WebSocket gateway

Decided 2026-12-19: our own gateway instead of an MQTT broker. Deliveries, ACKs and resends already live in Postgres, so a broker would only add one more system to run.

- **Endpoint:** `GET /v1/ws` over TLS, with `Authorization: Bearer <device access JWT>`. One live connection per device; a new one closes the old.
- **Server → device:** `{"type":"hello",...}` on connect, then `{"type":"delivery","delivery":{...}}` per announcement or order event.
- **Device → server:** `{"type":"ack","delivery_id":"..."}` and `{"type":"health","report":{...}}` every 60 s.
- **Keepalive:** WebSocket ping every 25 s.
- **Fan-out:** workers insert `push.delivery` rows and `NOTIFY push_delivery '<delivery_id> <device_id>'`. Every `push` process listens; the one holding that device's connection writes it. Several `push` servers therefore work without changes.
- **Catch-up:** on connect, and after the gateway reconnects to Postgres, every open delivery of the last 24 h is re-sent. The device dedupes on `payment_id`.
- **Resends:** `push.check_ack` re-notifies after the ACK timeout, up to `BARRAPOS_MAX_RESENDS`, then marks the delivery `failed` (device unhealthy, owner alert).
- **Revocation:** a revoked device fails authentication on its next connect or token refresh.
- **Scale path:** replace `LISTEN/NOTIFY` with Redis or NATS pub/sub behind the `push.Broker` interface when Postgres becomes the bottleneck.

### 3.5 Push fallback (FCM)

- High-priority **data** message, sent in parallel with the WebSocket delivery.
- The app treats FCM as a wake-up: it reconnects the WebSocket and receives the delivery through catch-up. A `payment_id` already played is never played again.
- FCM matters most when the OS has frozen the app's process; the foreground service is the primary defence.

---

## 4. Payment provider abstraction

```go
type Provider interface {
    // Onboarding
    SubmitSubMerchant(ctx, SubMerchantApplication) (ProviderMerchantRef, error)
    GetSubMerchantStatus(ctx, ProviderMerchantRef) (OnboardingStatus, error)

    // QRIS
    GetStaticQR(ctx, ProviderMerchantRef, OutletRef) (StaticQR, error)     // NMID + QR string
    CreateDynamicQR(ctx, DynamicQRRequest) (DynamicQR, error)             // amount, expiry, external_id
    // E-wallet direct checkout (web menu)
    CreateEwalletCharge(ctx, EwalletChargeRequest) (EwalletCharge, error) // returns deeplink / checkout URL

    // Status and reports
    GetPayment(ctx, ProviderPaymentRef) (PaymentStatus, error)
    ListPayments(ctx, ProviderMerchantRef, TimeRange, Cursor) ([]PaymentStatus, Cursor, error)
    ListSettlements(ctx, ProviderMerchantRef, TimeRange) ([]Settlement, error)

    // Webhooks
    VerifyWebhook(r *http.Request, body []byte) error
    ParseWebhook(kind WebhookKind, body []byte) (WebhookEvent, error)
}
```

- One adapter per aggregator (`payments/provider/xendit`, `.../midtrans`, ...). The chosen one is set per business, so a second provider can be added without migration.
- Our `external_id` on every dynamic QR and e-wallet charge is our `payment_intent.id`. This is how a webhook finds its intent.
- **Static QR resolution:** a static payment carries the provider's QR or sub-account reference, not our ID. Table `static_qr(provider, provider_qr_ref) → outlet_id` resolves the outlet. An unknown reference is stored and raised in ops, never dropped.
- Adapters must map provider statuses onto our small set: `pending`, `paid`, `expired`, `failed`, `refunded`.

### 4.1 Midtrans (chosen 2026-12-19)

Midtrans has no documented sub-merchant API. Each merchant therefore opens **its own Midtrans account** (self-serve KYC at Midtrans) and connects it to BarraPOS. Money settles from Midtrans to the merchant; BarraPOS never holds funds (G5).

- **Connect:** the owner pastes the Server Key in the portal (`POST /payment-accounts`). BarraPOS checks the key against Midtrans, stores it encrypted (AES-256-GCM, `BARRAPOS_SECRETS_KEY`), and shows the notification URL `{hooks}/hooks/midtrans/{account_id}/payment` to paste into the Midtrans dashboard (Settings > Payment Notification URL).
- **Account scope:** a business account (no outlet) serves central outlets. An own-account outlet connects its own Midtrans account. One active account per business or outlet.
- **Webhook:** verified with `signature_key = SHA512(order_id + status_code + gross_amount + Signature Secret Key)`. The Signature Secret Key is a separate key under Settings > Access Keys (confirmed against real sandbox data 2026-12-19); the owner pastes it with the Server Key. Without it the Server Key is tried (older accounts). Midtrans has no event id, so the dedupe key is `transaction_id:transaction_status`. Paid = `settlement`. Midtrans times are WIB without zone.
- **Dynamic QRIS:** `POST /v2/charge`, `payment_type=qris`, `order_id` = our `payment_intent.id`, `custom_expiry` = intent TTL. The documented response has no QR string, only a PNG URL (`generate-qr-code` action); the app shows `qr_string` when present, else `qr_image_url`. Charges carry `X-Append-Notification` with our URL. Cancel calls `POST /v2/{order_id}/cancel` from a job.
- **Static QRIS:** Midtrans offers **GoPay Static QRIS**, made in the Midtrans dashboard (GoPay must be active; about 1 working day). There is no order; Midtrans sends a settlement notification per payment. The QR is matched by `merchant_cross_reference_id` within the account; if absent and the account has exactly one static QR, that QR is used.
- **Verified in the Midtrans sandbox (2026-12-19):** the charge returns `qr_string` (rendered on the phone); `custom_expiry` is honoured (5 minutes); each notification arrives twice (dashboard URL and `X-Append-Notification`) and is deduplicated; a dynamic QRIS paid in the simulator is announced on the phone. The sandbox account gets `403 {"error":"Access denied"}` on `/cancel` and `/expire`; cancel is then skipped, the QR expires on its own and a late payment is recorded as `paid_late`. Ask Midtrans whether production accounts may cancel QRIS.
- **Still to verify:** the fields of a static QRIS (GoPay Static QRIS) notification, and multiple static QRs per account (one per outlet, central mode).

---

## 5. Key flows

### 5.1 Static QRIS payment (Basic and Pro, backend only)

```
Customer app ──scan standee──▶ QRIS network ──▶ Aggregator
Aggregator ──webhook──▶ ingress ──store+enqueue──▶ Postgres
worker: process_webhook
   ├─ resolve scope via static_qr (outlet, or business with outlet = null)
   ├─ (optional) GetPayment to confirm paid
   ├─ upsert payment (unique provider_tx_id), source = static
   ├─ ledger_entry: method = qris_static, staff = null, order = null
   └─ enqueue deliver_announcement
worker: push.announce_payment ──WebSocket + FCM──▶ cashier-mode devices of the outlet (or of the QR's announce outlets)
device: dedupe by payment_id ─▶ speak "Pembayaran diterima, ..." ─▶ ACK
```

No device API can create, edit, annotate or attach a static payment. The ledger shows it as "QRIS statis". Shift reports include it in totals because it happened at that outlet during that shift, not because a cashier touched it.

### 5.2 Dynamic QRIS from the keypad (Basic)

1. Cashier enters an amount. App calls `POST /v1/app/payment-intents {amount, client_request_id}`.
2. `api` creates `payment_intent` (status `pending`, expiry 5 min), calls `CreateDynamicQR`, returns the QR string. Idempotent on `client_request_id`, so a retry after a timeout does not create a second QR.
3. App shows the QR with a countdown. It also subscribes to nothing new: the result arrives on its existing device topic.
4. Webhook arrives, flow as 5.1, but the payment links to the intent, the staff member who created it, and the shift.
5. The device that created the intent switches to the "Lunas" screen; all cashier devices announce.
6. Expiry: `expire_intents` marks it `expired`. A payment that arrives after expiry is still a real payment: it is recorded and announced, and the intent is flagged `paid_late` for the ops view.

### 5.3 Pro cart checkout

1. App builds the cart locally from the cached catalog (menu version from the `config` topic).
2. `POST /v1/app/orders` with lines, discounts, order type, table, `client_request_id`. Server **recomputes all prices and taxes** from the catalog; the app's totals are display only. The response carries the authoritative total.
3. Payment:
   - QRIS: create a payment intent linked to the order (as 5.2). On paid, order becomes `paid`.
   - Cash: `POST /orders/{id}/payments {method: cash, tendered}`. Ledger entry, change calculated.
   - Split: several payment rows; order is `paid` when the sum reaches the total.
4. On `paid`: receipt snapshot is created; kitchen ticket is created if the outlet uses the kitchen; `deliver_order_event` pushes to kitchen devices and runs auto-print rules.

### 5.4 Web menu order (Pro)

1. Customer scans the table QR: `https://{menu-domain}/t/{table_token}`. The token is signed (outlet, table, key version) and does not expire, so printed stickers stay valid; rotating the key invalidates old stickers.
2. `menu` app loads the outlet's published menu from `GET /v1/public/menu/{outlet}` (cached at the edge, 30 s, purged on menu change).
3. Customer submits `POST /v1/public/orders` with name, lines, table token, `client_request_id`. Server recomputes prices.
4. Payment choice (PRD 12.7):
   - **E-wallet:** `CreateEwalletCharge` returns a deeplink or checkout URL; the customer completes in the wallet app; webhook flows as 5.1 with the order link.
   - **QRIS (save QR):** dynamic QR rendered as a downloadable image.
   - **Pay at cashier:** order goes to `awaiting_cashier` and appears in the cashier's "Pesanan" tab. Whether it also goes to the kitchen now is an outlet setting.
5. Order status page uses SSE on `GET /v1/public/orders/{order_token}/events`.
6. Abuse limits: max 3 open unpaid orders per table token, rate limit per IP, orders unpaid after 30 min auto-cancel.

### 5.5 Kitchen

- The kitchen device runs the same app in kitchen mode. It receives `order` events only.
- Tickets sorted oldest first. "Siap" calls `POST /v1/app/kitchen-tickets/{id}/ready`; the order status updates for the cashier and the customer status page.
- If the outlet has no kitchen device, the ticket prints on the cashier's printer (auto-print rule).

### 5.6 Device pairing and staff login

1. Owner opens "Tambah perangkat" in the portal. `api` creates a pairing code (8 characters, 10 min TTL, single use) shown as text and QR.
2. App sends the code with device info. `api` returns a **device refresh token** (long-lived, stored in Android Keystore) and the outlet binding.
3. App exchanges the refresh token for a 15-min **device access JWT** (used for HTTP and the WebSocket).
4. Staff enter a PIN. `api` verifies (argon2id hash), opens a staff session bound to that device. 5 wrong PINs lock the PIN on that device for 5 min; repeated locks alert the owner.
5. Owner revokes a device in the portal: refresh token rejected, WebSocket refused on the next connect, device shows "Perangkat dicabut".

### 5.7 Announcement on the device

Payload:

```json
{
  "delivery_id": "dlv_01J...",
  "payment_id": "pay_01J...",
  "amount": 25000,
  "method": "qris_static",
  "issuer": "DANA",
  "paid_at": "2026-12-13T05:42:10Z",
  "order_ref": null,
  "speak": true
}
```

Device rules:
1. Dedupe on `payment_id` (local store, kept 48 h). A duplicate is ACKed but not played.
2. If `paid_at` is older than 2 minutes, play a short chime and show the payment with its real time, instead of speaking the amount (avoids "paid" being heard for an old payment while a new customer stands there).
3. Check volume and audio route before playing; if muted or on Bluetooth, show a full-screen alert and report in health.
4. Audio: pre-recorded Bahasa Indonesia clips stitched for the amount; Android TTS `id-ID` as fallback.
5. ACK on `up/ack` after playback starts.
6. Only devices in cashier mode with announcements on speak. Kitchen devices do not.

### 5.8 Printing (Pro)

- Printing happens **on the device**, over Bluetooth (SPP) with ESC/POS, through the Kotlin module. No cloud printing.
- Printer config is per device: address, paper width (58 mm = 32 chars, 80 mm = 48 chars), code page, logo bitmap.
- Auto-print rules (from the Settings and Printer screens) are evaluated on the device when an event arrives:
  - Customer receipt: `auto` / `ask` / `manual`, copies 1–3.
  - Paid web menu order: print ticket.
  - Kitchen ticket from cashier: on only when no kitchen device is active.
  - Shift close report.
  - Static QRIS slip (optional).
- Each print job has a key `(event_id, template)`; the device keeps a 48 h print log so a redelivered event never prints twice. "Cetak ulang" is an explicit manual reprint.
- Printer offline: job waits in a local queue with a visible badge; payments are never blocked by printing.

### 5.9 Offline behaviour of the device

| Action | Offline? |
|---|---|
| Record cash sale (Basic) | Yes. Queued with `client_request_id`, synced later. |
| Pro cart with cash payment | Yes. Order and payment queued; receipt prints locally with a temporary number. |
| Dynamic QRIS | No. Needs the provider. App shows "Tidak ada koneksi, gunakan QRIS statis atau tunai". |
| Hearing static QRIS payments | No (server push). Missed ones arrive on reconnect and are shown with their real time. |
| Close shift | Allowed; final numbers confirmed after sync. |

---

## 6. Data model (core tables)

All IDs are ULIDs with a type prefix. Money is `bigint` rupiah. Times are `timestamptz` (UTC); business days use the outlet's time zone (WIB, WITA or WIT). Every tenant row carries `business_id`; repositories require it on every query.

| Area | Tables |
|---|---|
| Tenant | `business`, `outlet_group`, `outlet` (group, time zone, business day cut-off, settlement mode, `provider_merchant_id`, owner visibility), `outlet_table`, `user`, `membership` (role + outlet scope) |
| Device | `device`, `device_pairing`, `device_credential`, `device_health` (latest), `device_setting` |
| Staff | `staff` (per business), `staff_outlet` (assignments), `staff_session`, `shift` (per outlet), `cash_count` |
| Onboarding | `kyc_application`, `kyc_document`, `provider_merchant` (one for the business, plus one per own-account outlet) |
| Payments | `static_qr`, `payment_intent`, `payment` (unique `provider, provider_tx_id`), `webhook_event` |
| Ledger | `ledger_entry` (method, amount, fee if known, outlet, shift, staff?, order?, payment?), `outlet_daily_summary` (pre-aggregated per outlet and business day) |
| Push | `delivery` (payment or order event, device, status, attempts, acked_at) |
| Catalog | `category`, `item` (business-wide or outlet-only), `variant`, `addon_group`, `addon`, `group_price`, `outlet_item` (price override, hidden, available), `menu_version` (per outlet) |
| Orders | `order`, `order_line`, `order_line_addon`, `order_payment`, `kitchen_ticket`, `receipt` |
| Billing | `plan`, `subscription` (per outlet), `billing_account` (business, or an own-account outlet), `invoice` (per billing account, one line per outlet), `entitlement` (derived, per outlet) |
| Audit | `audit_log` (actor, action, target, before/after), `pin_attempt`, `payment_lookup` |

Notes:
- `ledger_entry` is append-only. Corrections are new entries (void, refund record), never updates.
- `order` and `receipt` keep a **snapshot** of names and prices at the time of sale, so later menu edits do not change history.
- Tax calculation (Pro): service charge on subtotal after discount; PB1 on subtotal plus service. Rounding: each component rounded to the nearest rupiah, half up. Example: 68.000 → service 3.400 → PB1 7.140 → total 78.540.

### State machines

**payment_intent:** `pending → paid | expired | failed`; `expired → paid_late` (payment arrived after expiry).

**order:**
```
draft ─▶ placed ─┬─▶ awaiting_payment ─▶ paid ─▶ in_kitchen ─▶ ready ─▶ completed
                 └─▶ awaiting_cashier ─▶ paid ─▶ ...
any unpaid state ─▶ cancelled        paid ─▶ voided (with reason, owner PIN)
```

---

## 7. Packages and entitlements

- `billing` derives an `entitlement` set per outlet from the plan, the trial and add-ons: `pos.cart`, `menu.web`, `kitchen`, `printer`, `reports.product`, `devices.max = n`.
- `api` enforces entitlements on every Pro endpoint. The app reads them from the `config` topic to show or hide screens (Basic vs Pro settings).
- Downgrade (trial end or non-payment) never deletes data. Pro endpoints return `402 plan_required`; history stays readable.
- Non-payment never stops announcements (PRD FR-23). `payments` and `push` never check entitlements.

---

## 8. Multiple branches

A branch is an **outlet**. Multi-branch support is in P1 (PRD section 8.5). The rules below apply to every module.

### 8.1 Structure

```
business (owner, billing, master menu, staff pool)
  ├─ outlet_group "Jakarta Selatan"      (optional, one level only)
  │    ├─ outlet "Tebet"      settlement: central
  │    └─ outlet "Kemang"     settlement: central
  └─ outlet "Bandung (mitra)"            settlement: own account
```

- `outlet_id` is on every operational row: device, shift, payment intent, payment, ledger entry, order, kitchen ticket, receipt, delivery.
- `business_id` stays on every row as the tenant key. `outlet_id` is the access key inside the tenant.
- Groups are labels for access and reporting. They hold no money and no settings except an optional group price list.
- No deep tree. If a customer needs regions inside regions, revisit later.

### 8.2 Settlement mode and payment routing

| | Central | Own account |
|---|---|---|
| Sub-merchant | The business's `provider_merchant` | The outlet's own `provider_merchant` |
| KYC to add the outlet | Outlet data only (address, photos), if the aggregator asks | Full KYC/KYB for that entity |
| Bank account | Business account | Outlet's own account |
| Static QRIS | Per outlet, or one per business shared by several outlets | Per outlet, under its own merchant |
| Reconciliation and settlement view | Per business merchant, split by outlet | Per outlet merchant |

- `outlet.provider_merchant_id` decides routing. `payments` reads it when creating a dynamic QR or e-wallet charge, so the money always goes to the right account.
- Static QR resolution: `static_qr(provider, provider_qr_ref, scope, outlet_id?, announce_outlet_ids[])`.
  - `scope = outlet`: the payment gets that `outlet_id` and is announced on that outlet's cashier devices.
  - `scope = business`: the payment is stored with `outlet_id = null`, announced on the devices of `announce_outlet_ids`, and reported on its own line "QRIS bisnis (tanpa outlet)". It is never added to an outlet's total or shift. Own-account outlets cannot use a business QR, because their money goes to a different account.
- If the aggregator cannot issue a static QR per outlet under one merchant (PRD open question 10), the owner chooses: one sub-account per outlet that settles to the same bank account, or one business-scope QR. The data model does not change.
- `reconcile_daily` and `sync_settlements` loop over `provider_merchant`, not over the business.

### 8.3 Access control

Portal roles and scope are stored in `membership(user_id, business_id, role, scope_type, scope_ids)`:

| Role | Scope | Can do |
|---|---|---|
| Owner | All outlets | Everything, including billing, settlement accounts and ownership transfer |
| Admin | All outlets | Everything except billing and ownership |
| Area manager | Listed groups | Outlets in those groups: reports, staff, devices, menu availability and outlet prices |
| Outlet manager | Listed outlets | Those outlets only: same as area manager |

- At login, `api` resolves the scope to a set of `outlet_id`s and puts it in the request context. Every repository query that reads outlet data adds `outlet_id = ANY($allowed)`.
- A user can hold memberships in several businesses (for example a consultant or a franchisee who is also a manager elsewhere). The portal has a business switcher.
- Tests: for each endpoint, a test that a scoped user cannot read or change another outlet's data.
- Own-account outlets: the business owner can read sales and settlement status, always per outlet, never merged with central settlement. Controlled by `outlet.owner_visibility` (default on). The outlet's own manager is scoped to that outlet.

### 8.4 Staff, devices and shifts

- **One account per person** (`identity.user_account`: email, password, name) with a **role per business** (`identity.membership`): owner, admin, area_manager, outlet_manager, **cashier**, each with an outlet scope. Decided 2026-12-19: roles alone decide access.
  - **Cashier:** POS app only, at their outlets. The portal answers `403 pos_only`.
  - **Owner, admin, managers:** the portal and the POS, within their scope.
- **POS login** (`POST /v1/app/login`): the same email and password as the portal. If the account may work at several outlets (or businesses), the app asks which (`409 choose_outlet`). The phone gets a device at that outlet without a pairing code; the device is reused on later logins from the same app installation (`install_id`). Five wrong passwords lock the email for 5 minutes, on POS and portal alike.
- `staff.member` is the account's **POS profile** in a business (created on first POS login); shifts and ledger entries point to it.
- People are managed under **Tim** (`/members`): owner adds any role; admin adds managers and cashiers; a manager adds cashiers for their outlets. Name and password can only be reset for accounts used by this business alone. A password reset, disabling or an outlet change ends the person's POS sessions (`AccessChanged` event).
- A device belongs to exactly one outlet. When a device is retired (Lepas, or its installation logs in at another outlet) its open shift closes as "HP dilepas, kas belum dihitung" (`DeviceRetired` event).
- A shift belongs to one outlet and one device. Cash counts are per outlet.

### 8.5 Menu, price and tax resolution

Price for an item at an outlet:

```
outlet_item.price  (if set)
  else group_price.price for the outlet's group  (if set)
  else item.base_price
```

- `outlet_item.hidden` removes the item at that outlet. `outlet_item.available = false` shows it as sold out.
- Outlet-only items have `item.outlet_id` set; they never appear at other outlets.
- Each outlet has its own published `menu_version`. Changing the master menu bumps the version of every outlet that uses the item; the `config` topic tells the devices, and the edge cache for that outlet's web menu is purged.
- Tax settings per outlet: `pb1_rate` (0 when not registered), `service_rate`, rounding rule, `npwpd` for the receipt. `orders` reads them from the outlet, never from the business.

### 8.6 Reporting across outlets

- Every portal endpoint takes an outlet filter: `all`, `group:{id}` or `outlet:{id}`, intersected with the user's scope.
- Business day per outlet: `outlet.business_day_cutoff` (time, default 00:00) read in `outlet.time_zone`. A payment at 01:30 in an outlet with a 04:00 cut-off belongs to the previous business day. Recaps, `reconcile_daily` and summaries use it. Consolidated "today" sums each outlet's own business day. Business-scope static payments use the business's default time zone and cut-off.
- Pre-aggregated table `outlet_daily_summary` (outlet, business day, method, gross, count, fees) is updated by `worker` after each payment and corrected by `reconcile_daily`. Dashboards for 10+ outlets read from it, not from raw ledger rows.
- Outlet comparison: totals, QRIS vs cash share, average ticket, cash variance, silent-device minutes.

### 8.7 Billing across outlets

- Subscription stays per outlet, so packages can be mixed: Pro at some outlets, Basic at others.
- `billing_account` is who pays. Default: one for the business, and every outlet points to it, so the owner gets one invoice with one line per outlet.
- An own-account outlet can have its own `billing_account` (franchisee pays their own subscription).
- Trial is per outlet: each new outlet gets its 30-day Pro trial.

### 8.8 Adding an outlet (flow)

1. Owner or admin creates the outlet in the portal: name, address, group, time zone, settlement mode.
2. Central mode: `onboarding` asks the aggregator for a new static QR (and outlet registration if needed) under the business merchant. Own-account mode: a new KYC application starts for that outlet.
3. When the static QR is ready, `static_qr` gets a row and the standee PDF can be printed.
4. Owner pairs a device to the outlet, assigns staff, and sets outlet prices or tax if they differ.
5. Subscription for the outlet starts with the Pro trial.

---

## 9. Security

| Area | Control |
|---|---|
| Owner auth | Phone OTP by SMS (provider to choose), rate-limited; HTTP-only session cookie; optional 2FA later |
| Device auth | Pairing code → refresh token in Android Keystore → 15-min JWT. Revocable. |
| Staff auth | PIN (argon2id), lockout per device, audit of every login |
| Webhooks | Signature or token check per provider; secrets in the secret manager; optional source IP allowlist |
| Public endpoints | Signed table and receipt tokens, rate limits, no listing endpoints, server-side price calculation |
| Tenant isolation | `business_id` on every row and every query; outlet scope from `membership` on every outlet query (section 8.3); integration tests that try cross-tenant access; Postgres RLS as a second layer (proposal) |
| KYC files | Private S3 bucket, SSE-KMS, presigned URLs with 5-min TTL, access logged |
| Ops console | Separate role, 2FA, IP allowlist, every view of KYC data logged |
| Data protection | UU PDP: consent at sign-up, processing records, KYC retention policy, data export and delete on request |

---

## 10. Reliability and observability

**SLOs**

| SLO | Target | Measured as |
|---|---|---|
| Announcement latency | p95 < 5 s, p99 < 15 s | `ack_at − webhook received_at` |
| Announcement delivery | ≥ 99.5% acked within 60 s | acked deliveries / deliveries to online devices |
| Ingress availability | 99.9% monthly | synthetic checks + aggregator retry stats |
| Double announcements | 0 | device-side dedupe hits reported in health |

**Signals and alerts**
- Metrics (OpenTelemetry → Prometheus/Grafana or a managed equivalent): webhook rate per provider, signature failures, job queue lag, delivery latency histogram, unacked deliveries, devices online per outlet, reconciliation mismatches.
- **Canary outlet:** an internal outlet with a test device in the office. A synthetic signed webhook is sent every 5 min through `ingress`; an alert fires if the device does not ACK within 15 s.
- Alerts that page on-call: ingress 5xx, job queue lag > 30 s, canary failure, delivery ack rate drop, connected devices drop > 20% in 5 min.
- Structured logs with `business_id`, `outlet_id`, `payment_id`, `delivery_id` on every line, so support can trace one payment end to end in the ops console.

**Failure modes**

| Failure | Effect | Mitigation |
|---|---|---|
| Aggregator webhook delayed or lost | Late or no announcement | Provider retries; `poll_recent_payments` every 2 min; daily reconciliation |
| `api` deploy or crash | App and portal errors for seconds | Ingress unaffected; worker drains queue after recovery |
| Postgres down | Everything stops; ingress returns 5xx | Managed Postgres with HA failover; provider retries cover the gap |
| `push` down | No WebSocket delivery | FCM wakes the app; on reconnect, catch-up re-sends every open delivery; app polls `GET /v1/app/payments?since=` when the socket is down > 30 s |
| Phone process killed by OEM | Silent device | Foreground service, setup wizard per OEM, FCM wake-up, owner alert after 3 min without heartbeat |
| Printer disconnected | No paper receipt | Local queue, digital receipt link, never blocks payment |

---

## 11. Infrastructure and delivery

Decided 2026-12-19: cheapest setup that is still stable. About US$28 per month; about $0 while AWS Activate credits last.

| Item | Decision | Cost per month |
|---|---|---|
| Region | AWS Singapore (`ap-southeast-1`). Cheaper than Jakarta, already used; 20–40 ms to Indonesian phones. | n/a |
| App server | Lightsail 2 GB, running `ingress`, `api`, `push`, `worker` as systemd services (Docker image), behind Caddy (TLS) | $12 |
| Database | Lightsail managed Postgres 16, 1 GB, same region, private connection. Backups with point-in-time restore included. | $15 |
| Job queue | River, inside Postgres | $0 |
| Push | Own WebSocket gateway + FCM | $0 |
| Files and extra backups | S3 private bucket, same region | ~$1 |
| Web | Static `portal` and `menu` on Cloudflare Pages; DNS, TLS, CDN on Cloudflare free | $0 |
| Monitoring | Sentry, Grafana Cloud and Better Stack free plans (errors, metrics, canary and cron checks) | $0 |
| Messaging | No WhatsApp Business API. Recaps in the portal plus push notifications. | $0 |
| Secrets | Environment file readable only by the service user on the server; later AWS SSM Parameter Store | $0 |
| CI/CD | GitHub Actions: vet, build, tests (unit, architecture rules, end-to-end with Postgres), image build. Deploy: run `migrate`, then restart only the roles that changed. | $0 |
| Mobile release | Play Console internal, closed, production tracks; minimum version through `config`; in-app updates | $25 once |
| Environments | `dev` (local, `barrapos all`), `staging` (Lightsail $5 plan, sandbox provider, canary device), `prod` | +$5 |

**Upgrade triggers**

| Signal | Upgrade |
|---|---|
| ~100 paying outlets, or the first outage that matters | Database high-availability plan (~$30); second small server for `ingress` and `push` |
| ~1–3k outlets | Load balancer and 2+ servers for `api`/`worker`; RDS with a read replica for reports; Redis or NATS broker for `push` |
| ~5k+ outlets or several teams | Extract the busiest module (likely `push`, then `ingress`, then reports) as its own service (section 14) |

### Repository layout

```
barrapos/
  backend/                    Go module, one binary
    cmd/barrapos/             roles: ingress, api, push, worker, migrate, all; dev tools
    internal/platform/        config, logx, httpx, requestid, db, migrate (+ sql/), queue, ids
    internal/contracts/       events exchanged between modules
    internal/<module>/        tenant, device, payments, push, ... (one schema each)
    internal/app/             wiring and adapters between modules
    internal/archtest/        module rules enforced in CI
    internal/e2e/             end-to-end pipeline test
  app/                        Flutter app + native Kotlin module (android/)
  web/portal  web/menu        Next.js static exports
  docs/
```

---

## 12. Build order

| Phase | Backend | App | Web |
|---|---|---|---|
| P0 | `ingress`, `worker` (process, announce, check_ack), `push` gateway, sandbox provider, ops endpoints, canary | Foreground service, WebSocket, audio, health, pairing | none (ops API) |
| P1 Basic | `api` modules: identity, tenant (outlets, groups, settlement mode), device, staff, onboarding, payments, ledger, reports, billing; scoped access; recon jobs; recaps | Keypad, dynamic QRIS, feed, shift, settings (Basic) | Portal: dashboard, transactions, settlement, staff, devices, billing |
| P2 Pro kasir | catalog, orders, receipts | Cart, checkout, receipt, printer, settings (Pro) | Portal: menu editor, product reports |
| P3 Pro ordering | public API, table tokens, e-wallet charge, kitchen tickets | Orders tab, kitchen mode | `menu` app: table menu, pay, status, receipt |

---

## 13. Decisions needed in review

1. ~~Job queue~~ Decided 2026-12-19: River on Postgres.
2. ~~MQTT~~ Decided 2026-12-19: no broker; own WebSocket gateway (section 3.4).
3. ~~Cloud and region~~ Decided 2026-12-19: AWS Singapore, Lightsail server + Lightsail managed Postgres (section 11).
4. **Late payment rule:** play a chime instead of speech when `paid_at` is older than 2 minutes. Is 2 minutes right?
5. **Pay-at-cashier orders:** to the kitchen at once, or only after payment? Proposed: outlet setting, default "after payment".
6. **Offline Pro cart:** allow cash orders offline in P2, or require a connection? Proposed: allow, with temporary receipt numbers.
7. **Tenant isolation:** add Postgres RLS on top of repository checks in P1, or later?
8. **Status confirmation:** call the provider's GET API before announcing (safer, adds ~300–800 ms) or trust the verified webhook? Proposed: trust verified webhooks; confirm only for providers without signatures.
9. **Portal and menu:** two Next.js apps as above, or one app with two domains?
10. ~~Business day cut-off~~ Decided 2026-12-19: cut-off time per outlet, in the outlet's time zone.
11. ~~Own-account outlet visibility~~ Decided 2026-12-19: owner sees sales per outlet; setting per outlet, default on.
12. ~~Static QRIS scope~~ Decided 2026-12-19: per outlet or per business, chosen per QR.
13. ~~Mobile framework~~ Decided 2026-12-19: Flutter for the screens, native Kotlin module for the foreground service, WebSocket, audio and Bluetooth printing. Hot fixes without a store release would need Shorebird (evaluate later).
14. ~~Aggregator~~ Decided 2026-12-19: Midtrans, one Midtrans account per merchant (section 4.1).

---

## 14. Module and scaling rules

Decided 2026-12-19. These keep the monolith easy to split later. Rules 1–2 are enforced by `internal/archtest` in CI.

1. Modules never import each other. They talk through small interfaces, connected in `internal/app`. A later service split replaces an adapter with an HTTP/gRPC client.
2. Each module owns one Postgres schema (`tenant`, `device`, `payments`, `push`, ...). No SQL on another module's schema; no foreign keys across schemas.
3. Effects across modules are events (`internal/contracts`), published inside the publisher's transaction and turned into River jobs by subscribers. Payloads carry all data the subscriber needs. The same payloads can later move to NATS, SQS or Kafka.
4. Reports read their own summary tables, fed by events, never other modules' raw tables.
5. Processes are stateless: files in S3, sessions in the database or a JWT, config from environment variables.
6. `push` reaches devices through the `push.Broker` interface.
7. Every write is idempotent: a unique provider ID, a `client_request_id`, or a unique delivery key.
8. Each surface has its own hostname from day one (`hooks.`, `api.`, `push.`, `menu.`), and the app reads its endpoints from remote `config`.
9. Ship one Docker image for every role.

---

## 15. Logging and request IDs

Every operation carries an `X-Request-Id` from start to end.

- **HTTP:** middleware reads `X-Request-Id`; if missing or invalid (more than 128 characters, or characters other than letters, digits and `-_.:`), it creates `req_<ULID>`. The ID goes on the request context, every log line, the response header, and every error body (`{"error":{...},"request_id":"..."}`).
- **Jobs:** every job's arguments embed `queue.Meta{request_id}`. Workers log with the request ID of the HTTP request (usually the aggregator webhook) that started the chain.
- **Deliveries:** `push.delivery.request_id` and the delivery payload carry the same ID, so the device can log it and the "sent" and "acknowledged" log lines match the webhook.
- **Outbound calls:** `httpx.Transport` adds `X-Request-Id` to calls to the aggregator and other services.
- **Log format:** JSON lines (zerolog) with `service`, `request_id`, and where known `business_id`, `outlet_id`, `device_id`, `payment_id`, `delivery_id`, `job_kind`, `job_id`.

One search on a request ID shows a payment from webhook to ACK:

```
ingress  webhook accepted        request_id=req_01MA5B...
worker   payment confirmed       request_id=req_01MA5B...  job_kind=payments.process_webhook
worker   announcement queued     request_id=req_01MA5B...  job_kind=push.announce_payment
push     delivery sent           request_id=req_01MA5B...  delivery_id=dlv_...
push     delivery acknowledged   request_id=req_01MA5B...  ack_latency_ms=...
```
