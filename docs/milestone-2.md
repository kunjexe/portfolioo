# Milestone 2: put it on a server with HTTPS

**Goal:** `https://<your domain>` shows the site, and the marble run hits the real Go backend.
One small VPS runs everything with Docker Compose; Caddy is the only thing the internet can reach.

```
visitor ──HTTPS──▶ Caddy :443 ──┬── /api/*  ──▶ api:8080 ──▶ postgres, redis
                                └── else    ──▶ web/ (static files)
```

New files: `Caddyfile`, `compose.prod.yaml`, `.env.example`. The site now calls `/api/v1` on its own domain,
so there's no CORS in production at all.

## Done when

- `https://<domain>` loads with a valid certificate, and `http://` redirects to it.
- The lab says "Live: these requests hit the Go backend."
- `./scripts/acceptance-m1.sh https://<domain>` gives **10 passed, 2 failed**. The 2 failures are the
  `/healthz` checks: it isn't public on purpose, so a 404 there is correct.
- From your Mac, `nc -zv <server-ip> 5432` and `nc -zv <server-ip> 6379` are refused.

## 1. Server and domain (you, about 20 minutes)

1. Buy the VPS: Ubuntu 24.04 LTS, in Germany or France, and paste your Mac's public SSH key
   (`cat ~/.ssh/id_ed25519.pub`; no key yet? `ssh-keygen -t ed25519`).
2. Buy a domain, or use a subdomain of one you have.
3. At the domain's DNS provider add an **A record**: name `@` (or e.g. `lab`), value = the server's IPv4.
   Add an **AAAA** record too if the server has IPv6. Check with `dig +short <domain>`.

## 2. Lock the server down (10 minutes)

```bash
ssh root@<server-ip>

adduser kunj && usermod -aG sudo kunj
rsync -a ~/.ssh /home/kunj/ && chown -R kunj:kunj /home/kunj/.ssh

# keys only, no root login
sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication no/; s/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config
systemctl restart ssh

ufw allow OpenSSH && ufw allow 80/tcp && ufw allow 443 && ufw enable
```

Open a **second** terminal and check `ssh kunj@<server-ip>` works before you close the root session.

Why `compose.prod.yaml` removes the Postgres, Redis and API ports: Docker writes its own firewall rules and
**bypasses ufw**, so a published port is open to the internet whatever ufw says. Not publishing it is the only fix.

## 3. Install Docker and deploy

```bash
ssh kunj@<server-ip>
curl -fsSL https://get.docker.com | sudo sh
sudo usermod -aG docker kunj && exit      # log in again so the group applies
ssh kunj@<server-ip>

git clone https://github.com/kunjexe/portfolioo.git && cd portfolioo
cp .env.example .env
nano .env        # API_DOMAIN=<domain>, IP_SALT=<output of: openssl rand -hex 32>

docker compose -f compose.yaml -f compose.prod.yaml up -d --build --wait
docker compose -f compose.yaml -f compose.prod.yaml logs -f caddy    # watch it get the certificate
```

The DNS record must already point at the server, or Let's Encrypt can't verify the domain.

## 4. Check it (from your Mac)

```bash
curl -I http://<domain>                    # 308 redirect to https
curl -X POST https://<domain>/api/v1/lab/ping
./scripts/acceptance-m1.sh https://<domain>
nc -zv <server-ip> 5432                    # must fail
```

## Updating later

```bash
cd portfolioo && git pull
docker compose -f compose.yaml -f compose.prod.yaml up -d --build --wait
```

## Things to know (interview questions)

- **Why the API trusts `X-Forwarded-For` now:** every request reaches Go from Caddy, so `RemoteAddr` is always
  Caddy. Caddy doesn't trust the header a visitor sends; it writes the real address itself, so faking it gets you nothing.
- **Why `caddy_data` is a volume:** it holds the certificates. Lose it and Caddy asks Let's Encrypt again on every
  restart, and Let's Encrypt rate-limits you.
- **What the `Strict-Transport-Security` header does:** tells browsers to use HTTPS for this domain for a year,
  even if someone types `http://`.

## Stretch

- Nightly `pg_dump` to a file the server copies off-box (a backup that never leaves the server isn't one).
- Unattended security updates: `sudo apt install unattended-upgrades`.
- A GitHub Action that runs `go vet` and the acceptance script on every PR.
