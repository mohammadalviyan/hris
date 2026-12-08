package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/uuid"

	"github.com/mohammadalviyan/hris/backend/internal/attendance"
	"github.com/mohammadalviyan/hris/backend/internal/auth"
	"github.com/mohammadalviyan/hris/backend/internal/employee"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/mailer"
	"github.com/mohammadalviyan/hris/backend/internal/org"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/platform/dbtest"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

const (
	tenantHost  = "nusantara.localhost:5173"
	unknownHost = "tidakada.localhost:5173"
	brokenHost  = "rusak.localhost:5173"
)

var nusantara = tenant.Tenant{ID: uuid.MustParse("0193a8f2-0000-7000-8000-000000000001"), Slug: "nusantara", Name: "PT Nusantara Teknologi", Status: tenant.StatusActive}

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
	// No database: these tests send no session cookie, so the auth service
	// never queries. Flows with sessions are in auth_integration_test.go.
	return newRouterOn(t, nil)
}

// newDBTestRouter is newTestRouter with the hris_app pool, for public
// endpoints that read tenant data (GET /auth/tenant reads the company
// profile). The fake tenants have no rows, so the registered name shows.
func newDBTestRouter(t *testing.T) http.Handler {
	t.Helper()
	app, _ := dbtest.Open(t)
	return newRouterOn(t, app)
}

func newRouterOn(t *testing.T, db platform.TxBeginner) http.Handler {
	t.Helper()
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	svc := auth.NewService(db, nil, &mailer.Fake{}, &url.URL{Scheme: "http", Host: "localhost:5173"}, log)
	h, err := newRouter(log, fakeTenants{}, "localhost", auth.NewHandler(svc), org.NewHandler(org.NewService(db, nil)), employee.NewHandler(employee.NewService(db, nil)), attendance.NewHandler(attendance.NewService(db)))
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
		needsDB     bool // reads tenant data: runs against TEST_DATABASE_URL
	}{
		{name: "healthz without a tenant", method: http.MethodGet, host: "localhost:8081", path: "/healthz", wantStatus: http.StatusOK},
		{name: "healthz on an unknown subdomain", method: http.MethodGet, host: unknownHost, path: "/healthz", wantStatus: http.StatusOK},
		{name: "healthz rejects post", method: http.MethodPost, host: "localhost:8081", path: "/healthz", wantStatus: http.StatusMethodNotAllowed, wantType: httpapi.ProblemTypeMethodNotAllowed},
		{name: "unknown path", method: http.MethodGet, host: "localhost:8081", path: "/nope", wantStatus: http.StatusNotFound, wantType: httpapi.ProblemTypeNotFound},

		{name: "api on an unknown subdomain", method: http.MethodGet, host: unknownHost, path: "/api/v1/nope", wantStatus: http.StatusNotFound, wantType: httpapi.ProblemTypeNotFound, wantTitle: "Perusahaan tidak ditemukan"},
		{name: "api without a subdomain", method: http.MethodGet, host: "localhost:8081", path: "/api/v1/nope", wantStatus: http.StatusNotFound, wantType: httpapi.ProblemTypeNotFound, wantTitle: "Perusahaan tidak ditemukan"},
		{name: "api write on an unknown subdomain is 404 before csrf", method: http.MethodPost, host: unknownHost, path: "/api/v1/nope", wantStatus: http.StatusNotFound, wantType: httpapi.ProblemTypeNotFound, wantTitle: "Perusahaan tidak ditemukan"},
		{name: "api when the tenant lookup fails", method: http.MethodGet, host: brokenHost, path: "/api/v1/nope", wantStatus: http.StatusInternalServerError, wantType: httpapi.ProblemTypeInternal},

		{name: "known tenant, unknown api path needs a session", method: http.MethodGet, host: tenantHost, path: "/api/v1/nope", wantStatus: http.StatusUnauthorized, wantType: httpapi.ProblemTypeUnauthorized},
		{name: "me without a session", method: http.MethodGet, host: tenantHost, path: "/api/v1/auth/me", wantStatus: http.StatusUnauthorized, wantType: httpapi.ProblemTypeUnauthorized},
		{name: "public endpoint passes the session check", method: http.MethodGet, host: tenantHost, path: "/api/v1/auth/tenant", wantStatus: http.StatusOK, wantCSRFSet: true, needsDB: true},
		{name: "organization operation without a session", method: http.MethodGet, host: tenantHost, path: "/api/v1/entities", wantStatus: http.StatusUnauthorized, wantType: httpapi.ProblemTypeUnauthorized},
		{name: "login without csrf token", method: http.MethodPost, host: tenantHost, path: "/api/v1/auth/login", wantStatus: http.StatusForbidden, wantType: httpapi.ProblemTypeCSRF, wantCSRFSet: true},
	}

	h := newTestRouter(t)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := h
			if tc.needsDB {
				h = newDBTestRouter(t)
			}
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
	h := newDBTestRouter(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/auth/tenant", nil)
	req.Host = tenantHost
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body %s", rec.Code, rec.Body)
	}
	var got httpapi.AuthTenant
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Slug != nusantara.Slug || got.Name != nusantara.Name {
		t.Errorf("tenant = %+v, want nusantara", got)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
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
