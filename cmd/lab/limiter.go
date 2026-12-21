package main

import (
	"context"

	"github.com/redis/go-redis/v9"
)

// Token bucket per client: holds up to bucketCapacity tokens, refills at
// refillPerSecond, and each request takes one.
const (
	bucketCapacity  = 8
	refillPerSecond = 3
)

// The whole read-refill-take-write runs inside Redis as one script. Redis runs
// one script at a time, so two requests can't both read "1 token left" and both
// get in, which is what happens if Go reads, does the maths, then writes back.
// TIME is Redis's clock, so every API instance agrees on "now".
var tokenBucket = redis.NewScript(`
local capacity = tonumber(ARGV[1])
local rate     = tonumber(ARGV[2])

local t   = redis.call('TIME')
local now = tonumber(t[1]) + tonumber(t[2]) / 1000000

local saved  = redis.call('HMGET', KEYS[1], 'tokens', 'last_refill')
local tokens = tonumber(saved[1]) or capacity   -- new client: full bucket
local last   = tonumber(saved[2]) or now

tokens = math.min(capacity, tokens + (now - last) * rate)

local allowed, wait_ms = 0, 0
if tokens >= 1 then
  tokens  = tokens - 1
  allowed = 1
else
  wait_ms = math.ceil((1 - tokens) / rate * 1000)
end

redis.call('HSET', KEYS[1], 'tokens', tokens, 'last_refill', now)
-- An idle client's bucket is full again after capacity/rate seconds, so the
-- key can expire then: idle clients cost no memory.
redis.call('EXPIRE', KEYS[1], math.ceil(capacity / rate) + 1)

return {allowed, math.floor(tokens), wait_ms}
`)

type limitResult struct {
	allowed    bool
	tokensLeft int64 // whole tokens left after this request
	waitMS     int64 // when refused: ms until the next whole token
}

func (a *app) take(ctx context.Context, client string) (limitResult, error) {
	v, err := tokenBucket.Run(ctx, a.rdb, []string{"bucket:" + client},
		bucketCapacity, refillPerSecond).Int64Slice()
	if err != nil {
		return limitResult{}, err
	}
	return limitResult{allowed: v[0] == 1, tokensLeft: v[1], waitMS: v[2]}, nil
}
