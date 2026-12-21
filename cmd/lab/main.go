// Command lab is the backend for the portfolio's "live systems lab".
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// app holds what every handler needs. Handlers are methods on it,
// so there are no globals.
type app struct {
	db         *pgxpool.Pool
	rdb        *redis.Client
	ipSalt     string
	trustProxy bool
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

// run holds the real main. It returns errors instead of calling os.Exit, so
// every defer (closing the pool and Redis) still runs on the way out.
func run() error {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://lab:lab@localhost:5432/lab?sslmode=disable"
	}
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		redisURL = "redis://localhost:6379/0"
	}
	allowedOrigin := os.Getenv("ALLOWED_ORIGIN")
	if allowedOrigin == "" {
		allowedOrigin = "http://localhost:5500"
	}
	trustProxy := os.Getenv("TRUST_PROXY") == "true"
	ipSalt := os.Getenv("IP_SALT")
	if ipSalt == "" {
		ipSalt = "dev-only-salt"
		slog.Warn("IP_SALT not set, using a dev salt; set it in production")
	}

	// ctx is cancelled when the process gets SIGINT (Ctrl+C) or SIGTERM (docker stop).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// A pool keeps a few connections open and lends one to each query,
	// so a request never pays for a fresh TCP + auth handshake.
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("bad DATABASE_URL: %w", err)
	}
	defer pool.Close()
	// pgxpool.New connects lazily; Ping fails fast if Postgres isn't reachable.
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("postgres unreachable: %w", err)
	}

	// Unlike Postgres, we don't refuse to start without Redis: the limiter
	// fails open, and /healthz reports Redis as down.
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return fmt.Errorf("bad REDIS_URL: %w", err)
	}
	rdb := redis.NewClient(opts)
	defer rdb.Close()

	a := &app{db: pool, rdb: rdb, ipSalt: ipSalt, trustProxy: trustProxy}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", a.handleHealth)
	mux.HandleFunc("POST /api/v1/lab/ping", a.handlePing)

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: withLogging(withCORS(allowedOrigin, mux)),
		// Each timeout stops a different way a slow or malicious client can
		// hold a connection (and a goroutine) open forever.
		ReadHeaderTimeout: 5 * time.Second,  // sending headers one byte a minute (Slowloris)
		ReadTimeout:       10 * time.Second, // dribbling the request body
		WriteTimeout:      10 * time.Second, // never reading our response
		IdleTimeout:       60 * time.Second, // keep-alive connection sitting unused
	}

	// ListenAndServe blocks, so run it in a goroutine and wait for either
	// a server error or a shutdown signal.
	errc := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", srv.Addr)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return err // e.g. port already in use
	case <-ctx.Done():
	}

	// Graceful shutdown: stop accepting new connections, let requests in flight
	// finish, and give up after 8s (Docker kills us at 10s).
	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

type healthResponse struct {
	Status   string `json:"status"`
	Postgres string `json:"postgres"`
	Redis    string `json:"redis"`
}

func (a *app) handleHealth(w http.ResponseWriter, r *http.Request) {
	resp := healthResponse{
		Status:   "ok",
		Postgres: check(r.Context(), a.db.Ping),
		Redis: check(r.Context(), func(ctx context.Context) error {
			return a.rdb.Ping(ctx).Err()
		}),
	}
	status := http.StatusOK
	if resp.Postgres != "ok" || resp.Redis != "ok" {
		resp.Status = "degraded"
		status = http.StatusServiceUnavailable
	}
	writeJSON(w, status, resp)
}

// check runs ping with a 1 second deadline and reports "ok" or "down".
// Without the deadline, a hung dependency would hang /healthz too, and
// Docker would wait forever for an answer instead of marking us unhealthy.
func check(parent context.Context, ping func(context.Context) error) string {
	ctx, cancel := context.WithTimeout(parent, time.Second)
	defer cancel() // frees the timer even when ping returns early
	if err := ping(ctx); err != nil {
		slog.Warn("health check failed", "err", err)
		return "down"
	}
	return "ok"
}

type pingResponse struct {
	ID         int64  `json:"id"`
	Status     string `json:"status"`
	LatencyMS  int64  `json:"latency_ms"`
	TokensLeft int64  `json:"tokens_left"`
}

type rateLimitedResponse struct {
	Error        string `json:"error"`
	RetryAfterMS int64  `json:"retry_after_ms"`
}

func (a *app) handlePing(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	// The raw IP never leaves this line: Redis and Postgres only see the hash.
	client := hashIP(a.ipSalt, clientIP(r, a.trustProxy))

	lim, err := a.take(r.Context(), client)
	if err != nil {
		// Fail open: if Redis is down, let the request through and log it.
		// A portfolio demo staying up beats strict limiting; Postgres still
		// has its own connection limit as a backstop.
		slog.Error("rate limiter unavailable, failing open", "err", err)
		lim = limitResult{allowed: true}
	}
	w.Header().Set("RateLimit-Remaining", strconv.FormatInt(lim.tokensLeft, 10))

	if !lim.allowed {
		// Cheap check failed, so we never touch Postgres.
		w.Header().Set("Retry-After", strconv.FormatInt((lim.waitMS+999)/1000, 10)) // whole seconds, rounded up
		writeJSON(w, http.StatusTooManyRequests, rateLimitedResponse{Error: "rate_limited", RetryAfterMS: lim.waitMS})
		return
	}

	var id int64
	// $1 is a bind parameter: the value travels separately from the SQL text,
	// so it can never be read as SQL (no injection). RETURNING hands back the new id
	// in the same round trip. r.Context() cancels the query if the client hangs up.
	err = a.db.QueryRow(r.Context(),
		`insert into pings (client_hash) values ($1) returning id`, client,
	).Scan(&id)
	if err != nil {
		// Details go to the log, never to the client.
		slog.Error("insert ping", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}

	writeJSON(w, http.StatusOK, pingResponse{
		ID:         id,
		Status:     "stored",
		LatencyMS:  time.Since(start).Milliseconds(),
		TokensLeft: lim.tokensLeft,
	})
}

// writeJSON sets the header, then the status, then the body. That order matters:
// headers set after WriteHeader are silently dropped.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("write response", "err", err)
	}
}

// statusRecorder remembers the status code a handler wrote, so the logger can see it.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// withLogging writes one structured line per request.
func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		slog.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
			"rate_limited", rec.status == http.StatusTooManyRequests,
		)
	})
}
