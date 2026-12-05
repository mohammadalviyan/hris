package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

func TestRouter(t *testing.T) {
	tests := []struct {
		name        string
		method      string
		path        string
		wantStatus  int
		wantType    string // problem type; "" = not a problem response
		wantCSRFSet bool
	}{
		{name: "healthz ok", method: http.MethodGet, path: "/healthz", wantStatus: http.StatusOK},
		{name: "healthz rejects post", method: http.MethodPost, path: "/healthz", wantStatus: http.StatusMethodNotAllowed, wantType: httpapi.ProblemTypeMethodNotAllowed},
		{name: "unknown path", method: http.MethodGet, path: "/nope", wantStatus: http.StatusNotFound, wantType: httpapi.ProblemTypeNotFound},
		{name: "unknown api path gets a csrf cookie", method: http.MethodGet, path: "/api/v1/nope", wantStatus: http.StatusNotFound, wantType: httpapi.ProblemTypeNotFound, wantCSRFSet: true},
		{name: "api write without csrf token", method: http.MethodPost, path: "/api/v1/nope", wantStatus: http.StatusForbidden, wantType: httpapi.ProblemTypeCSRF, wantCSRFSet: true},
	}

	h, err := newRouter(slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("newRouter: %v", err)
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil))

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
		})
	}
}

func TestHealthz(t *testing.T) {
	h, err := newRouter(slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("newRouter: %v", err)
	}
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
