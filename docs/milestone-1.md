# Milestone 1: health check and the rate-limited ping

**Goal:** the smallest backend that makes the portfolio's hero terminal and marble run go live.
Two endpoints, one Go binary, Postgres and Redis in Docker Compose. You write the code; this file
says what "done" means.

Contract: [`api/openapi.yaml`](../api/openapi.yaml). Tests: [`scripts/acceptance-m1.sh`](../scripts/acceptance-m1.sh).
Deploying to the VPS behind Caddy is milestone 2, so nothing here needs a server yet.

## Done when

- `docker compose up` starts Postgres, Redis and your API, and the API waits until Postgres accepts connections.
- `./scripts/acceptance-m1.sh` prints `12 passed, 0 failed` against a freshly started stack.
- Setting `API = "http://localhost:8080/api/v1"` in `web/index.html` and opening the page makes the marble run
  and the terminal card use your server (the page says "Live: these requests hit the Go backend.").
- `docker compose stop api` shuts the server down cleanly within 10 seconds, without cutting off a request in flight.

## Endpoints

### `GET /healthz`

Ping Postgres and Redis, each with a 1 second deadline. Both answer: `200 {"status":"ok","postgres":"ok","redis":"ok"}`.
Either fails: `503` with `"status":"degraded"` and `"down"` on the one that failed. It sits outside `/api/v1`
because it's for Docker and Caddy, not for the public.

### `POST /api/v1/lab/ping`

No body. In order:

1. Work out the client key from the IP address (see "Client identity").
2. Ask the Redis token bucket for one token. Bucket: **capacity 8, refill 3 tokens per second**, one bucket per client.
3. No token: `429`, header `Retry-After: 1`, body `{"error":"rate_limited","retry_after_ms":N}`
   where N is the time until the next whole token. Don't touch Postgres.
4. Token taken: insert one row into `pings` and return `200`
   `{"id":42,"status":"stored","latency_ms":14,"tokens_left":5}`.
   `id` is the row's identity value, `tokens_left` is the whole tokens left after this request (rounded down),
   and `latency_ms` is the server's own time from the start of the handler to the row being stored.
5. Every response is JSON, with header `RateLimit-Remaining`.

Any other method on this path is `405`.

## Data

One table, in `migrations/0001_pings.sql`:

| column | type | note |
|---|---|---|
| `id` | `bigint generated always as identity primary key` | returned to the client |
| `client_hash` | `text not null` | SHA-256 of salt + IP, never the raw IP |
| `created_at` | `timestamptz not null default now()` | |

Why hash the IP: you live in Germany, and a raw IP is personal data under GDPR. A salted hash still lets
you count distinct visitors later, which milestone 3's live stats will want.

## Redis token bucket

Store two values per client, `tokens` and `last_refill`, in one hash with a TTL a bit over the time it takes
to refill a full bucket (so idle clients cost nothing). On each request: add `elapsed × 3` tokens, cap at 8,
take one if there is one, save.

**The trap this milestone is really about:** if Go reads the hash, does the maths, then writes it back,
two requests arriving together both read "1 token" and both get in. Test 5 in the script fires 40 requests
at once to catch exactly that. The read-modify-write has to happen inside Redis in one step. Look up
`EVAL` / Lua scripts in Redis (go-redis has `redis.NewScript`) and use Redis's own clock (`TIME`) so two
API instances can't disagree about the time. Before you write it, explain to yourself why `INCR` + `EXPIRE`
(a fixed window) would be simpler but would let a client send 16 requests in a burst across a window boundary.

**Decide and write down:** what happens when Redis is down? Fail open (let requests through, log it) or
fail closed (return 503)? For a portfolio demo I'd fail open, but put your choice and one sentence of reasoning
in the README, because interviewers ask.

## Client identity

Locally, use the connection's remote address. Behind Caddy (milestone 2) every request comes from Caddy, so
you'll need `X-Forwarded-For`, but only when `TRUST_PROXY=true`, because anyone can send that header.
Build the switch now, default `false`.

## Config (environment only)

| var | example |
|---|---|
| `PORT` | `8080` |
| `DATABASE_URL` | `postgres://lab:lab@postgres:5432/lab?sslmode=disable` |
| `REDIS_URL` | `redis://redis:6379/0` |
| `ALLOWED_ORIGIN` | `http://localhost:5500` (the site's origin, for CORS) |
| `TRUST_PROXY` | `false` |
| `IP_SALT` | any long random string, from `.env` (already git-ignored) |

## CORS

The site is on a different origin from the API, so the browser needs `Access-Control-Allow-Origin: <ALLOWED_ORIGIN>`
on responses, plus `Access-Control-Expose-Headers: Retry-After, RateLimit-Remaining` if the page is to read them.
A bodyless POST with no custom headers is a "simple request", so there's no preflight. Answering `OPTIONS` with 204
anyway is cheap. Don't use `*`.

## Suggested layout

Keep it flat until it hurts. Same stack as the inventory project: stdlib `net/http` (Go 1.22+ method patterns
like `"POST /api/v1/lab/ping"`), `pgx/v5` with `pgxpool`, `go-redis/v9`.

```
web/index.html          the site (done)
api/openapi.yaml        the contract (done)
scripts/acceptance-m1.sh
migrations/0001_pings.sql
cmd/lab/main.go         config, wiring, http.Server, shutdown
cmd/lab/ping.go         the handler
cmd/lab/limiter.go      the Lua script and the Go wrapper
Dockerfile              multi-stage, static binary, distroless or scratch final image
compose.yaml            postgres:17, redis:7, api (with depends_on + healthcheck)
```

## Things to get right (each is a likely interview question)

- `http.Server` with `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout` set. Know what each one stops.
- Graceful shutdown: `signal.NotifyContext` for SIGINT/SIGTERM, then `srv.Shutdown(ctx)` with a deadline, then close the pool.
- Pass `r.Context()` into every Postgres and Redis call so a client that hangs up cancels its work.
- 500s never leak error text to the client; log it with `log/slog` instead.
- One structured log line per request: method, path, status, duration, whether the limiter allowed it.

## Stretch (only once the 12 pass)

- `latency_ms` histogram in Postgres: `select percentile_cont(0.95) within group (order by ...)`. Needs a column for it.
- A Go unit test for the limiter that runs against a real Redis from Compose (no mocks).
- `GET /lab/events` (Server-Sent Events) from `docs/DESIGN.md`, which is where milestone 3 starts.

## When you're stuck

Push what you have to a branch and ask for a review. I'll point at the problem rather than rewrite it.
