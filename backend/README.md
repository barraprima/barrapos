# BarraPOS backend

One Go binary, run as separate processes (roles). Design: [docs/SYSTEM_DESIGN.md](../docs/SYSTEM_DESIGN.md).

| Role | Default address | Job |
|---|---|---|
| `ingress` | :8081 | Aggregator webhooks: verify, store, enqueue |
| `api` | :8080 | REST for the app, portal and ops |
| `push` | :8082 | WebSocket gateway to devices |
| `worker` | :8083 (health only) | River jobs: payments, announcements, resends |
| `migrate` | n/a | Schema migrations, run before each deploy |
| `all` | all of the above | Local development in one process |

## What works now (P0)

Static QRIS, end to end:

1. Aggregator webhook to `POST /hooks/midtrans/{account_id}/payment` (Midtrans, per merchant account) or `POST /hooks/sandbox/payment` (test provider).
2. Event stored once per provider event ID, job queued in the same transaction.
3. Worker resolves the static QR (outlet scope or business scope), stores the payment once per provider transaction, publishes `PaymentConfirmed`.
4. Push creates one delivery per cashier device of the announce outlets, notifies the gateway, and re-sends until the device ACKs, then marks it failed.
5. Device receives it over the WebSocket and ACKs. Devices that connect later get it through catch-up.

One `X-Request-Id` follows the whole chain in the logs (SYSTEM_DESIGN §15).

## Run locally

Requires Go 1.24+ and Docker (or a local Postgres 16).

```bash
cp .env.example .env
make db          # Postgres on localhost:5433
make dev         # migrate, then every role in one process
```

Create test data with the ops API (`BARRAPOS_ADMIN_TOKEN`), pair a fake device and send a payment:

```bash
A='Authorization: Bearer dev-admin'; J='Content-Type: application/json'
BIZ=$(curl -s -XPOST localhost:8080/v1/ops/businesses -H "$A" -H "$J" -d '{"name":"Kopi Senja"}' | jq -r .id)
OUT=$(curl -s -XPOST localhost:8080/v1/ops/businesses/$BIZ/outlets -H "$A" -H "$J" -d '{"name":"Tebet","business_day_cutoff":"04:00"}' | jq -r .id)
curl -s -XPOST localhost:8080/v1/ops/businesses/$BIZ/static-qrs -H "$A" -H "$J" \
  -d "{\"provider\":\"sandbox\",\"provider_qr_ref\":\"QR-TEBET\",\"scope\":\"outlet\",\"outlet_id\":\"$OUT\"}"
CODE=$(curl -s -XPOST localhost:8080/v1/ops/outlets/$OUT/pairing-codes -H "$A" -H "$J" -d '{}' | jq -r .code)
RT=$(curl -s -XPOST localhost:8080/v1/app/pair -H "$J" -d "{\"code\":\"$CODE\"}" | jq -r .refresh_token)

./bin/barrapos dev-device -refresh $RT            # terminal 2: acts as the cashier phone
./bin/barrapos dev-webhook -qr QR-TEBET -amount 25000   # terminal 3: aggregator says "paid"
```

## Test

```bash
make test        # unit, architecture rules, end-to-end pipeline against Postgres
```

`internal/archtest` fails the build when a module imports another module or touches another module's schema (SYSTEM_DESIGN §14).

## API so far

| Method | Path | Auth |
|---|---|---|
| POST | `/hooks/midtrans/{account_id}/payment` | Midtrans `signature_key` with that account's Server Key |
| POST | `/hooks/sandbox/payment` | `X-Sandbox-Signature` (dev and tests) |
| POST | `/v1/auth/otp`, `/v1/auth/verify`, `/v1/auth/logout` | none / session |
| GET | `/v1/portal/me` | Session (cookie `bp_session` or Bearer) |
| POST | `/v1/portal/businesses` | Session; creator becomes owner |
| GET | `/v1/portal/businesses/{id}` and `/outlets`, `/groups`, `/members`, `/devices`, `/staff`, `/shifts`, `/transactions`, `/summary` | Session + role scope |
| GET, POST, DELETE | `/v1/portal/businesses/{id}/payment-accounts` | Session, owner or admin. Connect a Midtrans account (Server Key checked, stored encrypted); returns the notification URL to set in Midtrans |
| POST | `/v1/portal/businesses/{id}/outlets`, `/groups`, `/members`, `/static-qrs`, `/staff`, `/outlets/{id}/pairing-codes`, `/devices/{id}/revoke` | Session + role scope |
| PUT | `/v1/portal/businesses/{id}/outlets/{id}/group` | Owner or admin |
| POST | `/v1/app/pair`, `/v1/app/token` | Pairing code / refresh token |
| GET | `/v1/app/staff`, `/v1/app/feed`, `/v1/app/shifts/current` | Device token |
| POST | `/v1/app/staff/sign-in` | Device token + PIN |
| POST | `/v1/app/shifts/open`, `/shifts/close`, `/cash-sales`, `/payment-intents`, `/staff/sign-out` | Device token + `X-Staff-Token` |
| GET | `/v1/app/me` | Device token. Device, outlet and business names |
| GET, POST | `/v1/app/payment-intents/{id}`, `/payment-intents/{id}/cancel` | Device token (own intents only) |
| GET | `/v1/ws` | Device access token |
| POST | `/v1/ops/...` | Admin token (internal, temporary) |
| GET | `/healthz` | none (every role) |

Scope: owner and admin see all outlets of their business; area managers see outlets in their groups; outlet managers see their outlets. Business-scope static QRIS (no outlet) is visible to owner and admin only, as `outlet_id=unassigned`.

## Next

- Real aggregator adapter (after the PRD §14 evaluation). Dynamic QRIS runs on the sandbox provider until then.
- Gap detector and daily reconciliation jobs; canary on staging.
- FCM wake-up (currently logged only).

## DOKU SNAP dynamic QRIS

Use the [DOKU QRIS integration guide](https://developers.doku.com/accept-payments/direct-api/snap/integration-guide/qris) and [B2B token guide](https://developers.doku.com/accept-payments/direct-api/snap/integration-guide/get-token-api/b2b). Enable QRIS for the merchant and register the RSA public key with DOKU. Run the API and worker with the same persistent `BARRAPOS_SECRETS_KEY` (32 bytes encoded as base64).

For local setup, copy the DOKU section of `.env.example` into `.env` and fill in the values. Set `DOKU_PRIVATE_KEY_FILE` to the absolute path of the merchant PEM. Leave `DOKU_OUTLET_ID` empty for a business account. With `make dev` running, run `make doku-connect` from `backend` in another terminal. This uses `jq`, `curl` and `BARRAPOS_ADMIN_TOKEN` to create one sandbox account on the local API. Remove the setup credentials from `.env` after success. Restarting the server does not update stored accounts.

For remote setup, send an authenticated HTTPS request to `POST /v1/ops/businesses/{business_id}/payment-accounts` with the admin bearer token. Keep the credentials in ops. The owner portal reads QRIS readiness without receiving keys.

```json
{
  "provider": "doku",
  "environment": "sandbox",
  "merchant_id": "47435",
  "doku": {
    "client_id": "MCH-EXAMPLE",
    "client_secret": "<client secret>",
    "private_key": "-----BEGIN PRIVATE KEY-----\n<PEM data>\n-----END PRIVATE KEY-----",
    "terminal_id": "A01",
    "postal_code": "12190"
  }
}
```

- Replace the examples with the merchant's mall ID, SNAP credentials, terminal ID and postal code. Use an unencrypted RSA private key in PKCS#1 or PKCS#8 PEM format of at least 2048 bits. The backend encrypts the account configuration before storage.
- Omit `outlet_id` for central settlement. For an outlet with `own_account`, supply its ID at the top level. Each scope supports one active account. Central outlets share the configured terminal and postal code.
- Connection checks the [B2B token](https://developers.doku.com/accept-payments/direct-api/snap/integration-guide/get-token-api/b2b). Verify the client secret and QRIS configuration by generating a cashier QR and paying through the [sandbox simulator](https://sandbox.doku.com/qris-simulator/). Check that the cashier receives one payment and that cancelling a separate unpaid QR expires it. Use separate production credentials and `production` only after sandbox validation.
- The worker queries DOKU for status. No inbound DOKU webhook is enabled. It schedules the first query after three seconds and requests another after five seconds while pending. Cancelled or expired intents use a 15-second interval through one minute past expiry. Queue delays and provider retries can extend these times. Check provider rate limits before rollout and reconcile later settlements separately.
- Only successful status `00` with matching references and IDR amount enters the existing payment, ledger and announcement flow. Static QRIS stickers, refunds and customer-presented payments are outside this integration.
