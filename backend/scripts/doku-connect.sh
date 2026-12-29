#!/usr/bin/env bash
set -euo pipefail

for name in BARRAPOS_ADMIN_TOKEN DOKU_BUSINESS_ID DOKU_MERCHANT_ID DOKU_CLIENT_ID \
    DOKU_CLIENT_SECRET DOKU_PRIVATE_KEY_FILE DOKU_TERMINAL_ID DOKU_POSTAL_CODE; do
    if [[ -z "${!name:-}" ]]; then
        echo "Set $name in backend/.env" >&2
        exit 1
    fi
done
if [[ ${DOKU_ENVIRONMENT:-} != sandbox || ! $DOKU_BUSINESS_ID =~ ^[a-zA-Z0-9_-]+$ ]]; then
    echo "Expected sandbox and a valid business ID" >&2
    exit 1
fi

# Keep both the private key and the bearer token out of command arguments.
payload=$(jq -n --rawfile pem "$DOKU_PRIVATE_KEY_FILE" '{
    provider: "doku", environment: env.DOKU_ENVIRONMENT,
    merchant_id: env.DOKU_MERCHANT_ID,
    doku: {
        client_id: env.DOKU_CLIENT_ID, client_secret: env.DOKU_CLIENT_SECRET,
        private_key: $pem, terminal_id: env.DOKU_TERMINAL_ID,
        postal_code: env.DOKU_POSTAL_CODE
    }
} + (if (env.DOKU_OUTLET_ID // "") == "" then {} else {outlet_id: env.DOKU_OUTLET_ID} end)')
curl -q --noproxy '*' --fail-with-body --silent --show-error \
    --header @- --header 'Content-Type: application/json' \
    --data-binary @/dev/fd/3 \
    "http://127.0.0.1:8080/v1/ops/businesses/$DOKU_BUSINESS_ID/payment-accounts" \
    3<<<"$payload" <<<"Authorization: Bearer $BARRAPOS_ADMIN_TOKEN"
