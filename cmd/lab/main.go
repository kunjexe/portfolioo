// Command lab is the backend for the portfolio's "live systems lab".
// Step 1: routes, JSON responses, and the 405 the router gives us for free.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealth)
	mux.HandleFunc("POST /api/v1/lab/ping", handlePing)

	log.Printf("listening on :%s", port)
	// Step 6 replaces this with an http.Server that has timeouts and graceful shutdown.
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	// Hardcoded for now; step 3 pings Postgres and Redis for real.
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type pingResponse struct {
	Status string `json:"status"`
}

func handlePing(w http.ResponseWriter, r *http.Request) {
	// Stub; steps 2 and 4 add the Postgres insert and the rate limiter.
	writeJSON(w, http.StatusOK, pingResponse{Status: "stored"})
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
