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

1. Aggregator webhook to `POST /hooks/{provider}/payment` (sandbox provider for now).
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
| POST | `/hooks/{provider}/payment` | Provider signature |
| POST | `/v1/ops/businesses` | Admin token |
| POST | `/v1/ops/businesses/{id}/outlets` | Admin token |
| POST | `/v1/ops/businesses/{id}/static-qrs` | Admin token |
| POST | `/v1/ops/outlets/{id}/pairing-codes` | Admin token |
| POST | `/v1/app/pair` | Pairing code |
| POST | `/v1/app/token` | Device refresh token |
| GET | `/v1/ws` | Device access token |
| GET | `/healthz` | none (every role) |

## Next

- Real aggregator adapter (after the PRD §14 evaluation), dynamic QRIS and payment intents.
- Owner sign-up and portal auth (replaces the admin token), staff PINs and shifts, ledger.
- Gap detector and daily reconciliation jobs; canary on staging.
- FCM wake-up (currently logged only).
