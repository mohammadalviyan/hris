package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

const (
	tenantHost  = "nusantara.localhost:5173"
	unknownHost = "tidakada.localhost:5173"
	brokenHost  = "rusak.localhost:5173"
)

var nusantara = tenant.Tenant{ID: uuid.MustParse("0193a8f2-0000-7000-8000-000000000001"), Slug: "nusantara", Status: tenant.StatusActive}

// fakeTenants knows the tenant nusantara; the slug "rusak" fails like a
// broken database.
type fakeTenants struct{}

func (fakeTenants) Resolve(_ context.Context, slug string) (tenant.Tenant, error) {
	switch slug {
	case "nusantara":
		return nusantara, nil
	case "rusak":
		return tenant.Tenant{}, errors.New("connection refused")
	default:
		return tenant.Tenant{}, tenant.ErrNotFound
	}
}

func newTestRouter(t *testing.T) http.Handler {
	t.Helper()
	h, err := newRouter(slog.New(slog.NewJSONHandler(io.Discard, nil)), fakeTenants{}, "localhost")
	if err != nil {
		t.Fatalf("newRouter: %v", err)
	}
	return h
}

func TestRouter(t *testing.T) {
	tests := []struct {
		name        string
		method      string
		host        string
		path        string
		wantStatus  int
		wantType    string // problem type; "" = not a problem response
		wantTitle   string
		wantCSRFSet bool
	}{
		{name: "healthz without a tenant", method: http.MethodGet, host: "localhost:8081", path: "/healthz", wantStatus: http.StatusOK},
		{name: "healthz on an unknown subdomain", method: http.MethodGet, host: unknownHost, path: "/healthz", wantStatus: http.StatusOK},
		{name: "healthz rejects post", method: http.MethodPost, host: "localhost:8081", path: "/healthz", wantStatus: http.StatusMethodNotAllowed, wantType: httpapi.ProblemTypeMethodNotAllowed},
		{name: "unknown path", method: http.MethodGet, host: "localhost:8081", path: "/nope", wantStatus: http.StatusNotFound, wantType: httpapi.ProblemTypeNotFound},

		{name: "api on an unknown subdomain", method: http.MethodGet, host: unknownHost, path: "/api/v1/nope", wantStatus: http.StatusNotFound, wantType: httpapi.ProblemTypeNotFound, wantTitle: "Perusahaan tidak ditemukan"},
		{name: "api without a subdomain", method: http.MethodGet, host: "localhost:8081", path: "/api/v1/nope", wantStatus: http.StatusNotFound, wantType: httpapi.ProblemTypeNotFound, wantTitle: "Perusahaan tidak ditemukan"},
		{name: "api write on an unknown subdomain is 404 before csrf", method: http.MethodPost, host: unknownHost, path: "/api/v1/nope", wantStatus: http.StatusNotFound, wantType: httpapi.ProblemTypeNotFound, wantTitle: "Perusahaan tidak ditemukan"},
		{name: "api when the tenant lookup fails", method: http.MethodGet, host: brokenHost, path: "/api/v1/nope", wantStatus: http.StatusInternalServerError, wantType: httpapi.ProblemTypeInternal},

		{name: "known tenant, unknown api path", method: http.MethodGet, host: tenantHost, path: "/api/v1/nope", wantStatus: http.StatusNotFound, wantType: httpapi.ProblemTypeNotFound, wantTitle: "Alamat tidak ditemukan", wantCSRFSet: true},
		{name: "known tenant, write without csrf token", method: http.MethodPost, host: tenantHost, path: "/api/v1/nope", wantStatus: http.StatusForbidden, wantType: httpapi.ProblemTypeCSRF, wantCSRFSet: true},
	}

	h := newTestRouter(t)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil)
			req.Host = tc.host
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tc.wantStatus, rec.Body)
			}
			if rec.Header().Get(httpapi.RequestIDHeader) == "" {
				t.Error("missing X-Request-Id")
			}
			var csrfSet bool
			for _, c := range rec.Result().Cookies() {
				csrfSet = csrfSet || c.Name == httpapi.CSRFCookieName
			}
			if csrfSet != tc.wantCSRFSet {
				t.Errorf("hris_csrf set = %v, want %v", csrfSet, tc.wantCSRFSet)
			}

			if tc.wantType == "" {
				return
			}
			if ct := rec.Header().Get("Content-Type"); ct != httpapi.ProblemContentType {
				t.Errorf("Content-Type = %q, want %q", ct, httpapi.ProblemContentType)
			}
			var p httpapi.Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
				t.Fatalf("decode problem: %v", err)
			}
			if p.Type != tc.wantType {
				t.Errorf("type = %q, want %q", p.Type, tc.wantType)
			}
			if tc.wantTitle != "" && p.Title != tc.wantTitle {
				t.Errorf("title = %q, want %q", p.Title, tc.wantTitle)
			}
			if p.RequestID == nil || *p.RequestID != rec.Header().Get(httpapi.RequestIDHeader) {
				t.Errorf("request_id = %v, want the X-Request-Id header", p.RequestID)
			}
		})
	}
}

func TestRouterPutsTenantInContext(t *testing.T) {
	h := newTestRouter(t)
	r, ok := h.(chi.Router)
	if !ok {
		t.Fatalf("newRouter returned %T, want a chi.Router", h)
	}
	var got tenant.Tenant
	var found bool
	r.Get("/api/v1/test-probe", func(w http.ResponseWriter, r *http.Request) {
		got, found = tenant.FromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/test-probe", nil)
	req.Host = tenantHost
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d; body %s", rec.Code, rec.Body)
	}
	if !found || got.ID != nusantara.ID {
		t.Errorf("tenant in context = %+v (found %v), want nusantara", got, found)
	}
}

func TestHealthz(t *testing.T) {
	h := newTestRouter(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q", got)
	}
	var body httpapi.Health
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Status != httpapi.HealthStatusOk {
		t.Errorf("body = %q (%v), want status ok", rec.Body, err)
	}
}
