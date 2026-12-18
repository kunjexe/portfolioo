// Command lab is the backend for the portfolio's "live systems lab".
package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// app holds what every handler needs. Handlers are methods on it,
// so there are no globals.
type app struct {
	db *pgxpool.Pool
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://lab:lab@localhost:5432/lab?sslmode=disable"
	}

	// A pool keeps a few connections open and lends one to each query,
	// so a request never pays for a fresh TCP + auth handshake.
	pool, err := pgxpool.New(context.Background(), dbURL)
	if err != nil {
		log.Fatalf("bad DATABASE_URL: %v", err)
	}
	defer pool.Close()
	// pgxpool.New connects lazily; Ping fails fast if Postgres isn't reachable.
	if err := pool.Ping(context.Background()); err != nil {
		log.Fatalf("postgres unreachable: %v", err)
	}

	a := &app{db: pool}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealth)
	mux.HandleFunc("POST /api/v1/lab/ping", a.handlePing)

	log.Printf("listening on :%s", port)
	// Step 6 replaces this with an http.Server that has timeouts and graceful shutdown.
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	// Hardcoded for now; step 3 pings Postgres and Redis for real.
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type pingResponse struct {
	ID        int64  `json:"id"`
	Status    string `json:"status"`
	LatencyMS int64  `json:"latency_ms"`
}

func (a *app) handlePing(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	// Step 5 replaces this placeholder with sha256(salt + client IP).
	clientHash := "unknown"

	var id int64
	// $1 is a bind parameter: the value travels separately from the SQL text,
	// so it can never be read as SQL (no injection). RETURNING hands back the new id
	// in the same round trip. r.Context() cancels the query if the client hangs up.
	err := a.db.QueryRow(r.Context(),
		`insert into pings (client_hash) values ($1) returning id`, clientHash,
	).Scan(&id)
	if err != nil {
		// Details go to the log, never to the client.
		log.Printf("insert ping: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}

	writeJSON(w, http.StatusOK, pingResponse{
		ID:        id,
		Status:    "stored",
		LatencyMS: time.Since(start).Milliseconds(),
	})
}

// writeJSON sets the header, then the status, then the body. That order matters:
// headers set after WriteHeader are silently dropped.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write response: %v", err)
	}
}
