#!/usr/bin/env bash
# Write /etc/barrapos/env (root:deploy 0640; docker compose reads it as
# deploy) on the server once the database is available.
# Generates every secret on the spot; nothing secret is printed or
# committed. Re-running keeps the existing file unless FORCE=1.
#
#   deploy/init-env.sh api.barraprima.com
set -euo pipefail
DOMAIN=${1:?usage: init-env.sh <domain>}
export AWS_PROFILE=${AWS_PROFILE:-barrapos} AWS_REGION=${AWS_REGION:-ap-southeast-1}
LS="aws lightsail --output text"
IP=$($LS get-static-ip --static-ip-name barrapos-ip --query staticIp.ipAddress)
STATE=$($LS get-relational-database --relational-database-name barrapos-db --query relationalDatabase.state)
[ "$STATE" = available ] || { echo "database is $STATE; wait until available"; exit 1; }
DBHOST=$($LS get-relational-database --relational-database-name barrapos-db --query relationalDatabase.masterEndpoint.address)
SSH="ssh -i $HOME/.ssh/barrapos_admin -o StrictHostKeyChecking=accept-new ubuntu@$IP"

if $SSH 'sudo test -f /etc/barrapos/env' && [ "${FORCE:-}" != 1 ]; then
  echo "/etc/barrapos/env exists; FORCE=1 to replace"; exit 0
fi
PW=$(cat ~/.barrapos/db-password)
{
  echo "BARRAPOS_ENV=staging"
  echo "BARRAPOS_DATABASE_URL=postgres://barrapos:$PW@$DBHOST:5432/barrapos?sslmode=require"
  echo "BARRAPOS_LOG_LEVEL=info"
  echo "BARRAPOS_JWT_SECRET=$(openssl rand -hex 32)"
  echo "BARRAPOS_SECRETS_KEY=$(openssl rand -base64 32)"
  echo "BARRAPOS_ADMIN_TOKEN=$(openssl rand -hex 24)"
  echo "BARRAPOS_SANDBOX_SECRET=$(openssl rand -hex 24)"
  echo "BARRAPOS_HOOK_BASE_URL=https://$DOMAIN"
  echo "BARRAPOS_MIDTRANS_ACQUIRER=gopay"
} | $SSH 'sudo install -m 640 -o root -g deploy /dev/stdin /etc/barrapos/env'
echo "BARRAPOS_DOMAIN=$DOMAIN" | $SSH 'sudo install -m 644 -o deploy -g deploy /dev/stdin /opt/barrapos/.env'
echo "server env written. Keep ~/.barrapos/db-password until the first deploy works, then delete it."
