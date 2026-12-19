#!/usr/bin/env bash
# Create the Lightsail resources once (AWS profile "barrapos", Singapore).
# Safe to re-run: each step skips what already exists.
#
#   server   barrapos-1   Ubuntu 24.04, 2 GB (small_3_0, $12/mo)
#   ip       barrapos-ip  static IP (free while attached)
#   database barrapos-db  managed Postgres 16, 1 GB (micro_2_0, $15/mo), private
#
# Keys made on this laptop (never committed):
#   ~/.ssh/barrapos_admin   ubuntu@server, for people
#   ~/.ssh/barrapos_deploy  deploy@server, for GitHub Actions
# The DB master password is written to ~/.barrapos/db-password (0600)
# until init-env.sh moves it to the server.
set -euo pipefail
export AWS_PROFILE=${AWS_PROFILE:-barrapos} AWS_REGION=${AWS_REGION:-ap-southeast-1}
AZ=${AWS_REGION}a
HERE=$(cd "$(dirname "$0")" && pwd)
LS="aws lightsail --output text"

for k in barrapos_admin barrapos_deploy; do
  [ -f ~/.ssh/$k ] || ssh-keygen -t ed25519 -N '' -C "$k" -f ~/.ssh/$k
done

if ! $LS get-key-pair --key-pair-name barrapos-admin >/dev/null 2>&1; then
  $LS import-key-pair --key-pair-name barrapos-admin --public-key-base64 "$(cat ~/.ssh/barrapos_admin.pub)" >/dev/null
fi

if ! $LS get-instance --instance-name barrapos-1 >/dev/null 2>&1; then
  sed "s|__DEPLOY_PUBKEY__|$(cat ~/.ssh/barrapos_deploy.pub)|" "$HERE/launch.sh" > /tmp/barrapos-launch.sh
  $LS create-instances --instance-names barrapos-1 --availability-zone "$AZ" \
    --blueprint-id ubuntu_24_04 --bundle-id small_3_0 --key-pair-name barrapos-admin \
    --user-data file:///tmp/barrapos-launch.sh \
    --add-ons 'addOnType=AutoSnapshot,autoSnapshotAddOnRequest={snapshotTimeOfDay=20:00}' \
    --tags key=project,value=barrapos >/dev/null
  rm -f /tmp/barrapos-launch.sh
  echo "waiting for barrapos-1 to run..."
  until [ "$($LS get-instance-state --instance-name barrapos-1 --query state.name)" = running ]; do sleep 5; done
fi

if ! $LS get-static-ip --static-ip-name barrapos-ip >/dev/null 2>&1; then
  $LS allocate-static-ip --static-ip-name barrapos-ip >/dev/null
  $LS attach-static-ip --static-ip-name barrapos-ip --instance-name barrapos-1 >/dev/null
fi
IP=$($LS get-static-ip --static-ip-name barrapos-ip --query staticIp.ipAddress)

# Firewall: web open, SSH only from this laptop's current public IP.
MYIP=$(curl -fsS https://checkip.amazonaws.com | tr -d '\n')
$LS put-instance-public-ports --instance-name barrapos-1 --port-infos \
  "fromPort=80,toPort=80,protocol=tcp" \
  "fromPort=443,toPort=443,protocol=tcp" \
  "fromPort=443,toPort=443,protocol=udp" \
  "fromPort=22,toPort=22,protocol=tcp,cidrs=$MYIP/32" >/dev/null

if ! $LS get-relational-database --relational-database-name barrapos-db >/dev/null 2>&1; then
  install -d -m 700 ~/.barrapos
  umask 077
  openssl rand -base64 36 | tr -d '/+=\n' | cut -c1-40 > ~/.barrapos/db-password
  $LS create-relational-database --relational-database-name barrapos-db \
    --availability-zone "$AZ" --relational-database-blueprint-id postgres_16 \
    --relational-database-bundle-id micro_2_0 \
    --master-database-name barrapos --master-username barrapos \
    --master-user-password "$(cat ~/.barrapos/db-password)" \
    --no-publicly-accessible \
    --preferred-backup-window 19:00-19:30 \
    --preferred-maintenance-window 'sun:20:00-sun:20:30' \
    --tags key=project,value=barrapos >/dev/null
  echo "database is being created (takes ~15 min)"
fi

echo "server IP: $IP   (SSH allowed from $MYIP)"
echo "next: add DNS A record api -> $IP (Cloudflare, DNS only), then run deploy/init-env.sh"
