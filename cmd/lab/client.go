package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"strings"
)

// clientIP returns the visitor's IP address.
//
// Locally, the TCP connection comes straight from the visitor, so RemoteAddr is it.
// Behind Caddy (milestone 2), every connection comes from Caddy, and the visitor's
// IP is in X-Forwarded-For. But anyone can send that header, so it is only read
// when TRUST_PROXY=true, i.e. when we know a proxy we control sits in front.
func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		// "X-Forwarded-For: <whatever the client claimed>, ..., <added by our proxy>".
		// Each proxy appends the address it saw, so only the LAST entry was
		// written by Caddy; anything to its left the visitor could have typed.
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// hashIP turns an IP into a stable pseudonym. The same IP always gives the same
// hash (so we can still rate-limit and count distinct visitors), but without the
// salt nobody can reverse it by hashing all ~4 billion IPv4 addresses.
func hashIP(salt, ip string) string {
	sum := sha256.Sum256([]byte(salt + ip))
	return hex.EncodeToString(sum[:])
}

// withCORS lets the portfolio site (a different origin) read our responses.
// Browsers enforce this, not servers: without the header the request still
// arrives, but the page's JavaScript is not allowed to see the answer.
func withCORS(allowedOrigin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", allowedOrigin)
		h.Set("Access-Control-Expose-Headers", "Retry-After, RateLimit-Remaining")
		h.Add("Vary", "Origin") // tells caches the answer depends on the Origin header
		if r.Method == http.MethodOptions {
			// Preflight. Our bodyless POST doesn't need one, but answering is cheap.
			h.Set("Access-Control-Allow-Methods", "GET, POST")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
