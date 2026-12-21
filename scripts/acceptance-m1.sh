#!/usr/bin/env bash
# Milestone 1 acceptance tests. Needs only bash and curl.
# Usage: ./scripts/acceptance-m1.sh [base-url]   (default http://localhost:8080)
# Run it against a freshly started server; it sleeps between tests so the bucket refills.
set -u
BASE="${1:-http://localhost:8080}"
PING="$BASE/api/v1/lab/ping"
TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
pass=0; fail=0
ok()  { echo "PASS  $1"; pass=$((pass+1)); }
bad() { echo "FAIL  $1"; fail=$((fail+1)); }
check() { if (eval "$2"); then ok "$1"; else bad "$1"; fi; }

# post N: one POST, sets $code, $body, $hdrs
post() { code=$(curl -s -X POST -D "$TMP/h" -o "$TMP/b" -w '%{http_code}' "$PING"); body=$(cat "$TMP/b"); hdrs=$(cat "$TMP/h"); }
field() { sed -n "s/.*\"$1\": *\([0-9]*\).*/\1/p" <<<"$body"; }

echo "== $BASE"

# 1. health
code=$(curl -s -o "$TMP/b" -w '%{http_code}' "$BASE/healthz"); body=$(cat "$TMP/b")
check "GET /healthz is 200"                 '[ "$code" = 200 ]'
check "healthz body says status ok"          'grep -q "\"status\": *\"ok\"" <<<"$body"'

# 2. wrong method
code=$(curl -s -o /dev/null -w '%{http_code}' "$PING")
check "GET on the ping route is 405"         '[ "$code" = 405 ]'

# 3. burst of 10 from a full bucket: 8 allowed, then 429
sleep 3
codes=(); lefts=(); ids=()
for i in $(seq 1 10); do
  post; codes+=("$code")
  if [ "$code" = 200 ]; then lefts+=("$(field tokens_left)"); ids+=("$(field id)"); fi
  [ "$i" = 1 ] && { check "200 has JSON content type" 'grep -qi "^content-type: *application/json" <<<"$hdrs"'; check "200 body has id, status, latency_ms, tokens_left" 'for f in "\"id\"" "\"status\": *\"stored\"" "\"latency_ms\"" "\"tokens_left\""; do grep -q "$f" <<<"$body" || exit 1; done'; }
  [ "$i" = 9 ] && { check "429 has a Retry-After header" 'grep -qi "^retry-after: *[1-9]" <<<"$hdrs"'; check "429 body has error rate_limited" 'grep -q "\"error\": *\"rate_limited\"" <<<"$body"'; }
done
check "first 8 of 10 are 200, last 2 are 429 (got ${codes[*]})" '[ "${codes[*]}" = "200 200 200 200 200 200 200 200 429 429" ]'
check "tokens_left counts 7 down to 0 (got ${lefts[*]})"         '[ "${lefts[*]}" = "7 6 5 4 3 2 1 0" ]'
check "ids strictly increase (got ${ids[*]})" 'prev=0; for x in "${ids[@]}"; do [ "$x" -gt "$prev" ] || exit 1; prev=$x; done'

# 4. refill: after 1 second, 3 tokens are back
sleep 1
codes=(); for i in 1 2 3 4; do post; codes+=("$code"); done
check "after 1s: 3 allowed, 4th refused (got ${codes[*]})"       '[ "${codes[*]}" = "200 200 200 429" ]'

# 5. concurrency: 40 parallel requests against a full bucket must not over-admit
sleep 3
seq 40 | xargs -P 40 -I{} curl -s -o /dev/null -w '%{http_code}\n' -X POST "$PING" > "$TMP/par"
n200=$(grep -c '^200$' "$TMP/par"); n429=$(grep -c '^429$' "$TMP/par")
check "40 parallel: 8 allowed, 9 at most if the burst took >1/3 s (got $n200 x 200, $n429 x 429)" '[ "$n200" -ge 8 ] && [ "$n200" -le 9 ] && [ $((n200+n429)) = 40 ]'

echo; echo "$pass passed, $fail failed"; [ "$fail" = 0 ]
