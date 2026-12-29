# BarraPOS: Product Requirements Document

| | |
|---|---|
| Product | BarraPOS (working name) |
| Owner | PT Barra Prima Solusi |
| Status | Draft v0.1, for review |
| Date | 2026-12-11 |

---

Follow-up feature specification · [Inventory, ingredients and recipes](INVENTORY.md)

## 1. Summary

BarraPOS starts as a **software soundbox**: an Android app on the merchant's own phone that announces each QRIS payment out loud ("Pembayaran diterima, dua puluh lima ribu rupiah") the moment it settles. It keeps one ledger of QRIS and cash per outlet and shows it to the owner remotely.

It is sold as a monthly subscription to **small F&B businesses (1–10 outlets)**. Payments are acquired through a **licensed payment aggregator**. Barraprima never holds merchant funds.

The same app then grows in steps: a mini cashier (*kasir*) with a product catalog, then menu and ordering (table QR ordering, kitchen tickets).

## 2. Decisions taken

| Topic | Decision |
|---|---|
| Acquiring | Payment aggregator, with each merchant as a sub-merchant or sub-account. Settlement goes directly from the aggregator to the merchant's bank account. |
| Target segment | Small F&B: cafés, kiosks, food stalls with staff, and small chains of 1–10 outlets. |
| Device | The merchant's own Android phone first. Dedicated hardware comes later. |
| Business model | Subscription per outlet. No margin on MDR. |
| Licensing posture | Barraprima does not hold, route or settle funds, so it does not need a PJP license from Bank Indonesia. |

## 3. Problem

Small F&B owners take more and more payments by QRIS, but:

1. **Cashiers cannot reliably confirm payments.** Customers show fake or edited transfer screenshots. During busy hours the cashier waves them through.
2. **Owners cannot see the till when they are away.** QRIS sits in one app (or several), cash sits in a notebook, and nothing reconciles at end of day.
3. **Static QRIS stickers do not say who paid for what.** The owner cannot match a payment to an order or a cashier.
4. **Bank and wallet soundboxes solve only (1)**, for one provider, with no ledger, no outlet view and no path to ordering.

## 4. Goals and non-goals

### Goals (P1)
- Announce each QRIS payment on the outlet's phone within **5 seconds (p95)** of the aggregator's payment webhook.
- Never announce a payment twice. Never announce an unpaid one.
- Generate **dynamic QRIS** for an exact amount, linked to the cashier and an optional note.
- Record cash sales in the same ledger.
- Give the owner a live, multi-outlet view and a daily recap.
- Onboard a merchant (KYC through the aggregator) and get the first live payment within **3 business days**.

### Non-goals (P1)
- Holding, splitting or disbursing merchant funds.
- Card payments, EDC terminals, NFC (QRIS Tap).
- iOS device app. The owner portal is web, so it works on any phone.
- Inventory, recipes, payroll, accounting.
- Online food platform (GoFood/GrabFood/ShopeeFood) order aggregation.
- Reading notifications from other providers' apps (`NotificationListenerService`).

## 5. Users

| Persona | Description | Main needs |
|---|---|---|
| **Owner** | Owns 1–10 outlets, often not on site, uses WhatsApp heavily | Know that today's money is real and complete; compare outlets; catch staff fraud |
| **Outlet manager / head cashier** | On site, opens and closes the shift | Fast confirmation, end-of-shift cash count, simple corrections |
| **Cashier** | Often young, high turnover, shared phone | Hear "paid", type an amount fast, nothing more to learn |
| **Customer** | Pays by scanning QRIS with any bank or e-wallet app | Scan, pay, see the cashier confirm |

## 6. Positioning

| | Bank/wallet soundbox | Free POS apps | **BarraPOS** |
|---|---|---|---|
| Payment confirmation by voice | Yes, one provider | Some | Yes |
| Dynamic QRIS per sale | Rarely | Yes | Yes |
| Cash and QRIS in one ledger | No | Yes | Yes |
| Owner multi-outlet live view | No | Paid tiers | Yes, core |
| Per-cashier accountability | No | Partial | Yes, core |
| Path to table ordering | No | Some | Yes (P3) |
| Hardware needed | Their box | Tablet or printer | Merchant's phone |

**Message:** *"Every rupiah confirmed out loud, every outlet in your pocket."*

The selling point is **fraud prevention plus owner visibility**, not the speaker.

## 7. Phased scope

### P0: Technical validation (2–4 weeks, internal plus 5–10 pilot merchants)
- Aggregator sandbox account, then production with one sub-merchant.
- Static QRIS. Webhook to backend, backend to push, push to Android app, app speaks.
- Measure end-to-end latency and missed-announcement rate on real phones (Xiaomi, Oppo, Vivo, Samsung, Realme).
- Daily recap for the owner in the portal, with a push notification.
- **Exit criteria:** p95 under 5 s; under 0.5% missed announcements over 2 weeks; pilot owners say they would pay.

### P1: Soundbox SaaS (MVP)
See section 8 for full requirements.
- Self-serve signup, merchant KYC through the aggregator, outlet setup.
- Static QRIS per outlet (printable standee) and dynamic QRIS from an amount keypad.
- Voice announcement, live feed, cash entry, shifts, end-of-day recap.
- Owner web portal (multi-outlet), staff accounts with PIN.
- Subscription billing.

P2 and P3 are build phases. They are sold together as the Pro package (section 12).

### P2: Mini kasir
- Product catalog with categories and variants, cart, payment by QRIS, cash or split.
- Bluetooth thermal receipt printer (58 mm/80 mm, ESC/POS).
- Discounts, simple tax and service charge, void and refund records.
- Basic sales reports per product and per cashier.
- Optional recommended device bundle (Android POS with a built-in printer).

### P3: Menu and ordering
- Table or counter QR opens a web menu (no app install).
- Customer orders and pays by dynamic QRIS, or chooses to pay at the cashier.
- Order goes to the outlet phone or KDS screen and a kitchen ticket printer.
- Order status visible to the customer.
- Menu availability toggle (sold out).

## 8. P1 functional requirements

### 8.1 Onboarding
- **FR-1** Owner signs up with a phone number (OTP) and creates a business.
- **FR-2** Owner submits KYC/KYB data through BarraPOS. The data goes to the aggregator's sub-merchant onboarding API: ID card (KTP), NIB, NPWP, bank account, outlet photos, business category (MCC).
- **FR-3** Onboarding status is visible (draft, submitted, under review, needs fix, approved, rejected), with the aggregator's rejection reasons.
- **FR-4** An owner can add outlets. Each outlet gets its own static QRIS (NMID) where the aggregator supports it, or a sub-account per outlet.
- **FR-5** Generate a printable QRIS standee (PDF) per outlet with the outlet name.

### 8.2 Device (Android app)
- **FR-6** Device pairing: the owner portal shows a pairing code or QR; the cashier scans it on the outlet phone. The device is bound to one outlet.
- **FR-7** Staff log in with a 4–6 digit PIN on a paired device. Shift open and close per staff.
- **FR-8** **Amount keypad, then dynamic QRIS** displayed full screen, with an optional note. Expiry is configurable (default 5 min). The screen switches to "PAID" on success.
- **FR-8a** **Static QRIS** is a first-class flow in every package, and it is **backend only**. The customer scans the printed standee at the counter (never a QR on the device) and types the amount in their own app. The aggregator notifies the BarraPOS backend, and the backend pushes the announcement to the outlet's devices. The cashier does nothing: no input, no confirmation, no notes. The payment lands in the ledger as "QRIS statis", with no order or cashier link.
- **FR-9** **Voice announcement** for every successful payment to the outlet, both static and dynamic: amount in Bahasa Indonesia, optional provider name. It plays even when the app is in the background or the screen is locked.
- **FR-10** Announcement health indicator: connection state, last heartbeat, volume check. Warn when media volume is 0, Do Not Disturb is on, or battery optimisation is not exempted.
- **FR-11** Live transaction feed for the current shift, with filters.
- **FR-12** Record a cash sale (amount, optional note).
- **FR-13** End of shift: expected cash compared with counted cash, variance recorded with a reason.
- **FR-14** "Check payment" fallback: the cashier can look up a payment by amount and time if an announcement seems missing.

### 8.3 Owner portal (web, mobile-first)
- **FR-15** Live dashboard per outlet and across all outlets: today's total, QRIS compared with cash, transaction count.
- **FR-16** Transaction list with export (CSV/XLSX), filterable by outlet, cashier, method and date.
- **FR-17** Daily recap at each outlet's business day cut-off, in the portal, with a push notification to the owner. No WhatsApp Business API (decided 2026-12-19).
- **FR-18** Staff management: create staff, set PIN, deactivate. Device management: list and revoke.
- **FR-19** Settlement view: what the aggregator has settled to the bank account and what is pending. Read from the aggregator's API; BarraPOS never computes funds.
- **FR-20** Subscription and billing page: plan, invoices, payment.

### 8.4 Subscription
- **FR-21** 30-day free trial per business.
- **FR-22** Monthly per-outlet billing. Invoice paid by QRIS or VA (through the same aggregator, on Barraprima's own merchant account).
- **FR-23** Grace period of 7 days after the due date. After that, the device app shows a reminder but **payments keep being announced**. Locking the announcement can cause disputes at the till, so only the portal features are limited.

### 8.5 Multiple branches

A business can run many branches. In this document, a branch is an **outlet**. Multi-branch support is part of P1, because owners with 2–10 outlets are the core segment.

Structure and settlement:
- **FR-24** A business has one or more outlets. Outlets can be put into **groups** (for example an area: "Jakarta Selatan", or a type: "Mall"). There is one level of groups only.
- **FR-25** Each outlet chooses a **settlement mode**:
  - **Central:** the outlet settles to the business's bank account, under the business's sub-merchant. Adding the outlet needs no new KYC, only the outlet data that the aggregator asks for.
  - **Own account:** the outlet has its own sub-merchant, own KYC and own bank account. Use this for franchise or partner outlets, or outlets owned by a different legal entity.
- **FR-26** Static QRIS can be issued **per outlet** or **per business**, chosen when the QR is created.
  - **Per outlet** (recommended): the payment is attributed to that outlet automatically, with no cashier action, and is announced only on that outlet's devices.
  - **Per business:** one QR is printed at several outlets. The system cannot tell which outlet was paid. The payment is announced on the devices of the outlets the owner selects for that QR, and is reported on a separate line, "QRIS bisnis (tanpa outlet)", not in any outlet's total. The portal warns the owner that branch attribution is lost.

People and access:
- **FR-27** Portal roles: **Owner** (everything), **Admin** (everything except billing and ownership), **Area manager** (the outlets in their groups), **Outlet manager** (their outlets only). Every list, report and export is filtered to the outlets the user may see.
- **FR-28** One account per person (email and password) with a role per business: owner, admin, area manager, outlet manager or cashier, each scoped to outlets. Cashiers use only the POS app; owners and managers use the POS and the portal. On the outlet phone a person logs in with email and password and works at their assigned outlet (picking one if several); no pairing code or owner presence is needed. A shift always belongs to one outlet. Decided 2026-12-19.
- **FR-29** A device is bound to one outlet. Moving a phone to another outlet means pairing it again.

Menu, tax and receipts (Pro):
- **FR-30** One master menu per business. The price is resolved in this order: outlet price, then group price, then base price. An outlet can hide an item, mark it sold out, or have items of its own.
- **FR-31** Tax and service settings are per outlet: PB1 rate (or none, when the outlet is not registered), service charge, and rounding. PB1 is a regional tax, so the rate can differ by city.
- **FR-32** Receipt header per outlet: outlet name, address, phone, and NPWPD when it is set.

Reporting and billing:
- **FR-33** The portal has an outlet filter on every page: all outlets, one group, or one outlet. Reports show each outlet, each group, and the total, and compare outlets side by side.
- **FR-34** Each outlet has a **business day cut-off time** (for example 00:00, or 04:00 for an outlet open past midnight), read in the outlet's own time zone (WIB, WITA or WIT). "Today", daily recaps and reconciliation use that business day. Consolidated totals add up each outlet's own business day.
- **FR-35** The package is chosen per outlet, so a business can run Pro at some outlets and Basic at others. By default the business receives **one invoice** that lists every outlet. An own-account outlet can be billed separately to its own contact.
- **FR-36** For own-account outlets, the business owner sees sales and settlement status, always reported **per outlet** and never merged into the central outlets' settlement. Owner visibility is a setting per outlet (default on). The outlet's own manager sees only that outlet. BarraPOS reports sales for royalty purposes but does not calculate or collect royalties.

## 9. Money flow

```
Customer bank/e-wallet app
        │ scans QRIS (issued by aggregator for sub-merchant)
        ▼
QRIS switching (ASPI network)
        ▼
Aggregator (licensed PJP) ── settles T+0/T+1 ──▶ Merchant bank account
        │ payment webhook                         (BarraPOS never in path)
        ▼
BarraPOS backend ──▶ device announcement + ledger

Subscription: Merchant ──pays invoice──▶ Barraprima's own aggregator account
```

- MDR is charged by the aggregator to the merchant at the aggregator's published rate. BarraPOS shows the fee transparently.
- Refunds: QRIS refund support depends on the aggregator and the issuer. P1 records refunds made outside the system as ledger entries; it does not execute them.
- If the aggregator offers a revenue share or referral fee, it is extra income. The business plan does not depend on it.

## 10. System architecture

Summary only. [SYSTEM_DESIGN.md](SYSTEM_DESIGN.md) is the source of truth.

| Component | Tech | Notes |
|---|---|---|
| Backend API | Go (same conventions as `sigma-api`), Postgres | Multi-tenant: business, outlet, device, staff |
| Webhook ingress | Go service, separate deploy | Signature verification, idempotent store, queue. Must stay up while the API deploys. |
| Realtime push | Own WebSocket gateway as primary, FCM high-priority as secondary | Device ACKs each announcement; server re-sends until ACK or limit |
| Device app | Flutter plus a **native Android module** (Kotlin) | Foreground service, WebSocket client, audio playback, boot receiver and Bluetooth printing in Kotlin; screens in Flutter. |
| Audio | Pre-recorded Bahasa Indonesia number clips stitched on the device; Android TTS `id-ID` as fallback | Works offline and sounds natural |
| Owner portal | Next.js | Same stack as `barraprima-web` |
| Notifications | FCM push and in-portal recap; no WhatsApp Business API | |
| Files | S3-compatible private bucket | KYC documents encrypted, short-lived presigned URLs |

### 10.1 Payment event pipeline
1. Aggregator sends a webhook. Ingress verifies the signature or callback token.
2. Ingress stores the raw event with a **unique key on the provider transaction ID**. Duplicates return 200 and are dropped.
3. Ingress optionally re-checks status with the aggregator's GET API before treating the payment as final.
4. Ingress writes a ledger entry and resolves the outlet.
5. Backend sends a delivery to each of the outlet's devices over the WebSocket, and FCM in parallel.
6. Device plays the announcement once per transaction ID (device-side dedupe as well) and ACKs.
7. With no ACK within 10 s, the backend re-publishes up to N times, then flags the device as unhealthy on the owner dashboard.
8. A reconciliation job compares the ledger with the aggregator's transaction report daily and alerts on mismatches.

## 11. Non-functional requirements

| Area | Requirement |
|---|---|
| Latency | Webhook-to-sound p95 under 5 s, p99 under 15 s |
| Correctness | 0 double announcements; 0 announcements without a confirmed payment |
| Availability | Webhook ingress 99.9%; missed webhooks recovered through the aggregator's retry and daily reconciliation |
| Device battery | Under 5% battery per 12-hour shift from the background service |
| Data usage | Under 50 MB/month per device |
| Security | Device tokens revocable; staff PIN rate-limited; webhook secrets in a secret manager; KYC files encrypted at rest |
| Privacy | Compliant with UU PDP (Law 27/2022): consent at signup, data processing records, KYC data retention policy |
| Android support | Android 9+. Tested on the top 5 OEMs in Indonesia. |

## 12. Packages and pricing (hypothesis, to validate in P0/P1)

Two packages per outlet, plus add-ons. Build phases (section 7) are not packages: P2 (mini kasir) and P3 (menu and ordering) ship together as **Pro**.

### 12.1 Basic: "Soundbox"

**Rp 49.000 / outlet / month.** For outlets that already know their prices and only need to confirm payments.

- Static QRIS: printed standee at the counter; payments are announced automatically, with no cashier action.
- Dynamic QRIS from the amount keypad.
- Voice announcement for both static and dynamic payments.
- Cash entry, shifts, cash count with variance.
- Owner portal: live dashboard, transactions, settlement view, daily recap (portal and push).
- 1 device included.

### 12.2 Pro: "Kasir & Order"

**Rp 149.000 / outlet / month.** Everything in Basic, plus:

- **Menu:** one catalog per business, shared by outlets, with categories, variants, add-ons, price per outlet and a sold-out toggle.
- **Kasir:** cart, split payment (QRIS, cash or both), discounts, tax and service charge, void and refund records.
- **Receipts:** digital receipt link included (the cashier can share it through their own WhatsApp with a `wa.me` link, no API cost); Bluetooth thermal printer supported.
- **Ordering:** table or counter QR opens a web menu; the customer orders and pays by dynamic QRIS, or chooses "pay at cashier".
- **Kitchen:** order tickets on the device or a printer, with order status.
- **Reports:** sales per product, per category and per cashier.
- 2 devices included (cashier plus kitchen or second counter).

### 12.3 Why menu, receipt and ordering are one package

- They share one dependency: the **menu**. A receipt needs item lines, and ordering needs a menu. Selling them separately means three set-up costs for the merchant and three upgrade conversations for us.
- Small F&B buyers compare against "a POS". One Pro tier is easy to explain: Basic confirms money, Pro runs the counter.
- Table ordering is the most visible feature in Pro and pulls the rest along.

### 12.4 Add-ons

| Add-on | Price (hypothesis) |
|---|---|
| Extra device per outlet | Rp 15.000 / month |
| Hardware: Bluetooth thermal printer | One-off sale or rental, at cost plus margin |
| Hardware: Android POS with built-in printer | Rental bundle, price to be set with the supplier |
| Printed QR table stickers (set) | One-off |

### 12.5 Trial and upgrade path

- A new outlet starts with a **30-day Pro trial**, then drops to Basic unless it upgrades. The merchant sees Pro features with their own data first.
- Downgrade keeps all data. Menu and order history stay readable but cannot be edited on Basic.
- Annual prepayment: 2 months free.

### 12.6 Static QRIS in Pro

Static QRIS payments carry no order reference: the customer types the amount, and the flow is backend only (FR-8a). In Pro:
- Ordering and the kasir cart **always use dynamic QRIS**, so each payment closes its order automatically.
- Static QRIS keeps working unchanged: announced, counted in totals and in the end-of-shift report, never linked to an order.
- Owners who want every sale itemised should tell staff to use the cart. The owner report shows the share of sales that came through static QRIS.

### 12.7 Paying from the customer's own phone (web menu)

A customer ordering on their own phone cannot scan a QR shown on that same screen. The web menu therefore offers:
1. **E-wallet direct payment** (GoPay, OVO, DANA, ShopeePay) through the aggregator's e-wallet checkout, which opens the wallet app. Confirm fees and support with the aggregator.
2. **QRIS via "save QR"**: the customer saves the dynamic QR image and scans it from the gallery in their banking app.
3. **Pay at the cashier**: the order goes to the kitchen queue only after the cashier takes payment, or immediately, as the outlet chooses.

## 13. Success metrics

| Metric | P1 target (6 months after launch) |
|---|---|
| Paying outlets | 200 |
| Trial to paid conversion | ≥ 30% |
| Monthly outlet churn | < 4% |
| Missed announcement rate (no ACK) | < 0.5% |
| Signup to first live payment | median ≤ 3 business days |
| Support tickets per outlet per month | < 0.5 |

## 14. Aggregator selection criteria

Shortlist: Xendit, Midtrans, DOKU, Duitku, and others. Score each on:
1. Sub-merchant or platform model with **direct settlement to the sub-merchant's bank**.
2. Onboarding API for sub-merchant KYC, its turnaround time and rejection transparency.
3. Static QRIS per sub-merchant and per outlet, not only dynamic.
4. Webhook reliability, retry policy, signature scheme, and a status query API.
5. QRIS MDR passed to merchants, and settlement time (T+0 compared with T+1).
6. Refund support for QRIS.
7. Revenue share or partner terms.
8. Sandbox quality and technical support responsiveness.

## 15. Operational challenges

These are the problems that will hit once real merchants are live. Most are not code problems; they need process, staffing or policy.

### 15.1 Onboarding and KYC
- **Informal merchants lack documents.** Many small F&B businesses have no NIB, no business NPWP, or a bank account in a family member's name. The aggregator rejects these. Have a guided checklist and help with OSS (NIB) registration; decide early whether personal-name accounts are acceptable to the partner.
- **KYC turnaround belongs to the aggregator.** Merchants blame BarraPOS when approval takes a week. Set expectations at signup, show status honestly, and escalate through a named partner contact.
- **MCC and business category mistakes** cause rejections or wrong fees. Pre-fill for F&B and review before submission.
- **Field onboarding.** Printing and placing standees, pairing phones and training cashiers may need in-person visits for the first cohorts. Budget for it, or recruit resellers.

### 15.2 Money questions (even though BarraPOS never touches money)
- **"The phone said paid but the money isn't in my account."** Settlement timing (T+1, weekends, bank holidays) causes most tickets. Show the settlement schedule per transaction and the aggregator's settlement report in the portal.
- **Fee surprise.** The aggregator's QRIS fee can be higher than what a bank offers the same merchant. Disclose the fee before signup, not after the first settlement.
- **Refunds.** A customer pays twice or the order is cancelled. QRIS refunds are limited; most will be cash refunds at the counter. Define the process and record it in the ledger.
- **Frozen sub-merchant accounts.** The aggregator can hold settlement over a fraud flag or incomplete KYC. BarraPOS has no control over this but gets the complaint. Keep a partner escalation path and template messages.
- **Reconciliation mismatches** between the BarraPOS ledger and the aggregator report (missed webhooks, timezone boundaries). Run daily automated reconciliation and investigate each mismatch.

### 15.3 Device and field reliability ("own phone" risks)
- **Android OEM battery management** (Xiaomi, Oppo, Vivo, Realme) kills the background service, so announcements stop. Use a per-OEM setup wizard for autostart and battery exemption, show a health indicator, and alert the owner when a device goes silent.
- **Phone not at the counter.** The owner's phone leaves with the owner, or staff use their personal phone. Recommend a dedicated cheap Android phone per outlet (Rp 1–1,5 jt) and consider bundling or renting one.
- **Silent or misrouted audio.** Media volume at 0, Do Not Disturb, Bluetooth earbuds or a car connected, or another app playing music. Check volume and audio route before each announcement and show an on-screen alert too.
- **Connectivity at the outlet.** Weak 4G in basements, food courts and markets. The WebSocket reconnects with backoff; the server re-pushes after reconnect, but late announcements confuse cashiers. Show the time the payment happened, not the time it was announced.
- **Shared phones and staff turnover.** Cashiers leave with PINs known. Make PIN reset easy for owners and keep an audit log per staff.
- **App updates.** Merchants rarely update apps. Use a forced minimum version for breaking changes and Play in-app updates.
- **Play Store policy.** Android 14+ requires a declared foreground service type and justification. Prepare the declaration and a demo video. A rejection blocks releases.

### 15.4 Fraud at the outlet
- **Static QRIS sticker swap.** A fraudster covers the outlet's QRIS standee with their own. Payments never reach the merchant and nothing is announced. Train cashiers: "no sound means not paid". Prefer dynamic QRIS on screen for every sale.
- **Fake screenshots.** Solved only if staff actually wait for the announcement. This is a training and owner-policy issue; the daily variance report makes it visible.
- **Cashier skips the system for cash sales.** Unrecorded cash cannot be detected by software alone. Shift cash counts and P2 itemised sales reduce it but do not remove it.
- **Collusion through the "check payment" lookup.** Limit lookups to recent payments, log every lookup, and show them to the owner.

### 15.5 Support
- **F&B hours are evenings and weekends.** Support must cover peak times (11:00–14:00 and 17:00–22:00, 7 days), which is outside office hours. Plan a WhatsApp-first support rotation from day one.
- **Most tickets will be about money and silent devices,** not features. Build internal tools to look up an outlet's device health, recent webhooks and settlement status in one screen.
- **Language and skill level.** Support content in simple Bahasa Indonesia, with short videos.

### 15.6 Subscription collection
- **Auto-debit is uncommon** for small merchants. Monthly invoices by QRIS/VA need reminders by WhatsApp. Expect late payment.
- **Do not cut off announcements for non-payment** (see FR-23). Cutting them off creates disputes at the till and reputation damage. Restrict portal features instead.
- **Tax.** Once Barraprima is a PKP, subscription invoices carry PPN and need e-Faktur. Some merchants will ask for formal invoices for their own bookkeeping.

### 15.7 Dependency and business risk
- **Single aggregator dependency.** An outage, a policy change or a fee increase hits every merchant at once. Design the payment provider as an interface from day one; plan a second provider for P2.
- **Aggregator webhook outages.** Rely on their retry plus polling of recent transactions as a fallback.
- **Competition from free soundboxes and free POS.** Keep the pitch on fraud prevention and owner visibility. Measure churn reasons.

### 15.8 Team and operating load
- An on-call rotation is needed for webhook ingress and the push pipeline. A silent outage at lunch hour is the worst-case incident.
- Status page and broadcast channel (WhatsApp) for incidents.
- Runbooks: aggregator down, push gateway down, mass device silence after an app release, reconciliation mismatch.

## 16. Open questions

1. ~~Which aggregator?~~ Decided 2026-12-19: Midtrans. Easy self-serve merchant onboarding. Each merchant has its own Midtrans account and connects it with its Server Key; settlement goes from Midtrans to the merchant. See SYSTEM_DESIGN section 4.1.
2. Does the chosen aggregator issue one static QRIS per outlet, or only per sub-account?
3. Are personal bank accounts acceptable for sole-proprietor merchants?
4. Is there partner revenue share, and does it change pricing?
5. Should a dedicated device bundle (phone plus standee) be offered from P1 to reduce "phone not at counter" issues?
6. ~~WhatsApp Business API~~ Decided 2026-12-19: not used.
7. Brand name: keep "BarraPOS" or choose a consumer-facing name?
8. Does the aggregator support a static QRIS per outlet **with a payment webhook**? Static mode in Basic depends on it. Midtrans: GoPay Static QRIS sends a notification per payment; the notification fields and one QR per outlet still need a sandbox test.
9. Pro price point: Rp 149.000 against what pilot merchants pay for their current POS.
10. Under one sub-merchant, can the aggregator issue a static QRIS **per outlet** that settles to the same bank account (FR-25, central mode)? If it cannot, the choice is one sub-account per outlet, or a per-business static QR (FR-26).
