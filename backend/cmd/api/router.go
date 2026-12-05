package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// newRouter builds the HTTP routes. HRIS-002 mounts the generated
// /api/v1 handlers and the request id, recovery and problem+json middleware
// here.
func newRouter() http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", healthz)
	return r
}

// healthz is the liveness probe: it answers 200 while the process can serve
// HTTP and does not touch the database.
func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}
