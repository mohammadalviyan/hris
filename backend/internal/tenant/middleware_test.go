package tenant_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/uuid"

	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

func TestSlugFromHost(t *testing.T) {
	tests := []struct {
		host, base string
		want       string
		ok         bool
	}{
		{"nusantara.localhost", "localhost", "nusantara", true},
		{"nusantara.localhost:5173", "localhost", "nusantara", true},
		{"Nusantara.LOCALHOST.", "localhost", "nusantara", true},
		{"pt-maju-1.hris.example.id:443", "hris.example.id", "pt-maju-1", true},
		{"localhost:8081", "localhost", "", false},
		{"a.b.localhost", "localhost", "", false},
		{"nusantara.example.com", "localhost", "", false},
		{"nusantaralocalhost", "localhost", "", false},
		{"-bad.localhost", "localhost", "", false},
		{"under_score.localhost", "localhost", "", false},
		{"127.0.0.1:8081", "localhost", "", false},
		{"[::1]:8081", "localhost", "", false},
		{"", "localhost", "", false},
		{"nusantara.localhost", "", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.host, func(t *testing.T) {
			got, ok := tenant.SlugFromHost(tc.host, tc.base)
			if got != tc.want || ok != tc.ok {
				t.Errorf("SlugFromHost(%q, %q) = %q, %v; want %q, %v", tc.host, tc.base, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestValidateSlug(t *testing.T) {
	for _, ok := range []string{"nusantara", "pt-maju-1", "a", "x1"} {
		if err := tenant.ValidateSlug(ok); err != nil {
			t.Errorf("ValidateSlug(%q) = %v, want nil", ok, err)
		}
	}
	for _, bad := range []string{"", "Nusantara", "-a", "a-", "a_b", "a.b", "www", "api", string(make([]byte, 64))} {
		if err := tenant.ValidateSlug(bad); !errors.Is(err, tenant.ErrInvalidSlug) {
			t.Errorf("ValidateSlug(%q) = %v, want ErrInvalidSlug", bad, err)
		}
	}
}

type fakeLookup map[string]tenant.Tenant

var errLookup = errors.New("database down")

func (f fakeLookup) Resolve(_ context.Context, slug string) (tenant.Tenant, error) {
	if slug == "broken" {
		return tenant.Tenant{}, errLookup
	}
	t, ok := f[slug]
	if !ok {
		return tenant.Tenant{}, tenant.ErrNotFound
	}
	return t, nil
}

func TestMiddleware(t *testing.T) {
	nusantara := tenant.Tenant{ID: uuid.New(), Slug: "nusantara", Name: "PT Nusantara", Status: tenant.StatusActive}
	lookup := fakeLookup{"nusantara": nusantara}

	var seen tenant.Tenant
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok := tenant.FromContext(r.Context())
		if !ok {
			t.Error("next called without a tenant in the context")
		}
		seen = got
		w.WriteHeader(http.StatusNoContent)
	})
	h := tenant.Middleware(lookup, "localhost")(next)

	tests := []struct {
		name, host string
		wantStatus int
		wantTenant bool
	}{
		{name: "known tenant", host: "nusantara.localhost:5173", wantStatus: http.StatusNoContent, wantTenant: true},
		{name: "unknown slug", host: "tidakada.localhost:5173", wantStatus: http.StatusNotFound},
		{name: "bare domain", host: "localhost:8081", wantStatus: http.StatusNotFound},
		{name: "other domain", host: "nusantara.evil.test", wantStatus: http.StatusNotFound},
		{name: "lookup fails", host: "broken.localhost", wantStatus: http.StatusInternalServerError},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			seen = tenant.Tenant{}
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/auth/me", nil)
			req.Host = tc.host
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if tc.wantTenant {
				if seen != nusantara {
					t.Errorf("tenant in context = %+v, want %+v", seen, nusantara)
				}
				return
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
				t.Errorf("Content-Type = %q, want application/problem+json", ct)
			}
			var body struct {
				Status int    `json:"status"`
				Title  string `json:"title"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Status != tc.wantStatus || body.Title == "" {
				t.Errorf("body = %s (%v), want problem with status %d", rec.Body, err, tc.wantStatus)
			}
		})
	}
}

func TestMiddlewareErrorWriter(t *testing.T) {
	var gotStatus int
	h := tenant.Middleware(fakeLookup{}, "localhost", tenant.WithErrorWriter(func(w http.ResponseWriter, _ *http.Request, status int) {
		gotStatus = status
		w.WriteHeader(http.StatusTeapot)
	}))(http.NotFoundHandler())

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	req.Host = "x.localhost"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if gotStatus != http.StatusNotFound || rec.Code != http.StatusTeapot {
		t.Errorf("error writer got %d, response %d; want 404 passed to the custom writer", gotStatus, rec.Code)
	}
}

func TestInviteURL(t *testing.T) {
	base, _ := url.Parse("http://localhost:5173")
	if got, want := tenant.URL(base, "nusantara").String(), "http://nusantara.localhost:5173"; got != want {
		t.Errorf("URL() = %q, want %q", got, want)
	}
	if got, want := tenant.InviteURL(base, "nusantara", "abc"), "http://nusantara.localhost:5173/undangan#token=abc"; got != want {
		t.Errorf("InviteURL() = %q, want %q", got, want)
	}
}
