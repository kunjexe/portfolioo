# Portfolio + live systems lab

Kunj's portfolio site and the Go backend it talks to. The site's hero has a marble run where every marble
is a real request going through a Redis rate limiter into Postgres.

- `web/` the static site (Cloudflare Pages). Runs on a local simulation until `API` is set in `index.html`.
- `api/openapi.yaml` the API contract.
- `docs/milestone-1.md` what to build first: `/healthz` and the rate-limited `POST /api/v1/lab/ping`.
- `docs/milestone-2.md` deploying it: one VPS, Caddy with HTTPS, `compose.prod.yaml`.
- `docs/DESIGN.md` design notes for the site.
- `scripts/acceptance-m1.sh` tests for milestone 1: `./scripts/acceptance-m1.sh http://localhost:8080`.

Run everything: `docker compose up -d --build --wait`, then `./scripts/acceptance-m1.sh`.
For a fast edit loop instead, start only the stores (`docker compose up -d --wait postgres redis`) and run `go run ./cmd/lab`.

Stack: Go (stdlib net/http, pgx, go-redis), Postgres 17, Redis 7, Docker Compose, Caddy on one VPS.

## Decisions

- **Rate limiter fails open.** If Redis is down, `POST /api/v1/lab/ping` lets the request through and logs it:
  for a portfolio demo, staying up matters more than strict limiting, and Postgres's own connection limit is the backstop.
