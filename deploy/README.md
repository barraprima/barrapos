# Deploy (AWS Lightsail, Singapore)

One server runs every backend role in Docker Compose behind Caddy, and
talks to a managed Postgres over Lightsail's private network. See
docs/SYSTEM_DESIGN.md section 11.

| File | Runs where | Purpose |
|---|---|---|
| `provision.sh` | laptop, once | Creates server `barrapos-1`, static IP `barrapos-ip`, DB `barrapos-db`, firewall, SSH keys |
| `launch.sh` | server, first boot | Docker, swap, `deploy` user, `/opt/barrapos`, `/etc/barrapos` |
| `init-env.sh` | laptop, once | Writes secrets to `/etc/barrapos/env` on the server |
| `ship.sh` | laptop or CI | Build image, copy over SSH, migrate, `up --wait` |
| `compose.yml`, `Caddyfile` | server | The stack. One host: `/hooks/*` ingress, `/v1/ws` push, rest api |

AWS CLI profile: `barrapos`. Public host: `api.barraprima.com` (Cloudflare
DNS, A record to the static IP, DNS only until the certificate is issued).

First setup:

1. `deploy/provision.sh`
2. Cloudflare: `api` A record to the printed IP.
3. Wait for the database (`available`, ~15 min), then `deploy/init-env.sh api.barraprima.com`.
4. `SSH_OPTS="-i ~/.ssh/barrapos_deploy" deploy/ship.sh deploy@<ip>`
5. GitHub secrets for `.github/workflows/deploy.yml`: `DEPLOY_HOST`,
   `DEPLOY_SSH_KEY`, `DEPLOY_KNOWN_HOSTS`.

SSH (port 22) is open only to the IP that ran `provision.sh`. Re-run it
from a new network to update the rule. CI deploys need SSH too, so the
GitHub runner IPs are a known gap (see the deploy workflow).
