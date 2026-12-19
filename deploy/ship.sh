#!/usr/bin/env bash
# Build the backend image, copy it to the server and roll it out.
# Used by GitHub Actions and by hand:
#
#   deploy/ship.sh deploy@<server-ip> [tag]
#
# Steps: build (linux/amd64) -> docker save | ssh docker load -> copy
# compose files -> migrate -> up --wait. A failed migrate or an unhealthy
# role stops the rollout; the previous containers keep running until
# compose replaces them.
set -euo pipefail
HOST=${1:?usage: ship.sh deploy@host [tag]}
ROOT=$(cd "$(dirname "$0")/.." && pwd)
TAG=${2:-$(git -C "$ROOT" rev-parse --short=12 HEAD)}
SSH="ssh -o StrictHostKeyChecking=accept-new ${SSH_OPTS:-}"

echo "==> build barrapos:$TAG"
docker buildx build --platform linux/amd64 --load -t "barrapos:$TAG" "$ROOT/backend"

echo "==> copy image to $HOST"
docker save "barrapos:$TAG" | gzip | $SSH "$HOST" 'gunzip | docker load'

echo "==> copy stack files"
scp -o StrictHostKeyChecking=accept-new ${SSH_OPTS:-} "$ROOT/deploy/compose.yml" "$ROOT/deploy/Caddyfile" "$HOST:/opt/barrapos/"

echo "==> migrate and roll out"
# The tag goes into /opt/barrapos/.env so plain "docker compose ps/logs"
# works on the server.
$SSH "$HOST" "cd /opt/barrapos && sed -i '/^BARRAPOS_TAG=/d' .env && echo BARRAPOS_TAG=$TAG >> .env && \
  docker compose run --rm migrate && \
  docker compose up -d --wait --remove-orphans && \
  echo $TAG > current-tag && \
  docker image ls barrapos --format '{{.Tag}}' | grep -v -x $TAG | tail -n +3 | xargs -r -I{} docker image rm barrapos:{}"

echo "==> deployed barrapos:$TAG"
