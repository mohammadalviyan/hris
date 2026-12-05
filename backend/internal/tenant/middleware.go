package tenant

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
)

// Lookup resolves a slug to an active tenant. *Resolver satisfies it.
type Lookup interface {
	Resolve(ctx context.Context, slug string) (Tenant, error)
}

// ErrorWriter writes the response for a request whose tenant could not be
// resolved: status is 404 (unknown subdomain) or 500 (lookup failed).
type ErrorWriter func(w http.ResponseWriter, r *http.Request, status int)

// Option configures Middleware.
type Option func(*middleware)

// WithLogger logs lookup failures (500) to log. The default discards them.
func WithLogger(log *slog.Logger) Option {
	return func(m *middleware) { m.log = log }
}

// WithErrorWriter replaces the default problem+json error responses, e.g.
// with the API's shared error writer.
func WithErrorWriter(fn ErrorWriter) Option {
	return func(m *middleware) { m.writeError = fn }
}

type middleware struct {
	lookup     Lookup
	baseDomain string
	log        *slog.Logger
	writeError ErrorWriter
}

// Middleware resolves the tenant from the Host header for baseDomain
// ("localhost" in development) and stores it in the request context
// (FromContext). A host that is not {slug}.<baseDomain> or whose slug has
// no active tenant gets 404 without reaching next.
func Middleware(lookup Lookup, baseDomain string, opts ...Option) func(http.Handler) http.Handler {
	m := &middleware{
		lookup:     lookup,
		baseDomain: baseDomain,
		log:        slog.New(slog.DiscardHandler),
		writeError: writeProblem,
	}
	for _, opt := range opts {
		opt(m)
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			slug, ok := SlugFromHost(r.Host, m.baseDomain)
			if !ok {
				m.writeError(w, r, http.StatusNotFound)
				return
			}
			t, err := m.lookup.Resolve(r.Context(), slug)
			if errors.Is(err, ErrNotFound) {
				m.writeError(w, r, http.StatusNotFound)
				return
			}
			if err != nil {
				// The slug is not logged: log lines carry ids only.
				m.log.ErrorContext(r.Context(), "resolve tenant", slog.Any("error", err))
				m.writeError(w, r, http.StatusInternalServerError)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithTenant(r.Context(), t)))
		})
	}
}

type problem struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// writeProblem writes an application/problem+json body (docs/04-api.md).
func writeProblem(w http.ResponseWriter, _ *http.Request, status int) {
	p := problem{Type: "about:blank", Status: status}
	switch status {
	case http.StatusNotFound:
		p.Title = "Perusahaan tidak ditemukan"
		p.Detail = "Alamat ini tidak terdaftar sebagai perusahaan di HRIS. Periksa kembali alamat yang Anda buka."
	default:
		p.Title = "Terjadi kesalahan di server"
		p.Detail = "Coba lagi beberapa saat lagi."
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(p)
}
