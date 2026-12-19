#!/bin/sh
# Lightsail launch script: runs once as root on the first boot of the
# server. Installs Docker, adds swap, and creates the deploy user that
# ship.sh connects as. DEPLOY_PUBKEY is filled in by provision.sh.
set -eux  # POSIX sh: Lightsail runs launch scripts with /bin/sh
DEPLOY_PUBKEY="__DEPLOY_PUBKEY__"

export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y docker.io docker-compose-v2 unattended-upgrades
systemctl enable --now docker

# 2 GB swap: Go builds nothing here, but it keeps a memory spike from
# killing a role on the 2 GB server.
if [ ! -f /swapfile ]; then
  fallocate -l 2G /swapfile && chmod 600 /swapfile && mkswap /swapfile && swapon /swapfile
  echo '/swapfile none swap sw 0 0' >> /etc/fstab
fi

# deploy: may run docker (root-equivalent), used only by ship.sh.
id deploy >/dev/null 2>&1 || useradd -m -s /bin/bash -G docker deploy
install -d -m 700 -o deploy -g deploy /home/deploy/.ssh
echo "$DEPLOY_PUBKEY" > /home/deploy/.ssh/authorized_keys
chown deploy:deploy /home/deploy/.ssh/authorized_keys && chmod 600 /home/deploy/.ssh/authorized_keys

install -d -m 755 -o deploy -g deploy /opt/barrapos
install -d -m 750 -o root -g deploy /etc/barrapos
