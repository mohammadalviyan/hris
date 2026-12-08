package httpapi_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

func decodeProblem(t *testing.T, rec *httptest.ResponseRecorder) httpapi.Problem {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != httpapi.ProblemContentType {
		t.Fatalf("Content-Type = %q, want %q; body %s", ct, httpapi.ProblemContentType, rec.Body)
	}
	var p httpapi.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("decode problem %q: %v", rec.Body, err)
	}
	if int(p.Status) != rec.Code {
		t.Errorf("problem status = %d, response status = %d", p.Status, rec.Code)
	}
	if p.Title == "" || p.Type == "" {
		t.Errorf("problem without type or title: %+v", p)
	}
	return p
}

func TestErrorWriterWriteError(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantType   string
		wantDetail string
		wantFields int
	}{
		{
			name:       "validation error keeps every field",
			err:        httpapi.NewValidationError(httpapi.FieldError{Field: "email", Code: "taken", Message: "Email sudah dipakai."}, httpapi.FieldError{Field: "nik", Code: "required", Message: "Wajib diisi."}),
			wantStatus: http.StatusUnprocessableEntity,
			wantType:   httpapi.ProblemTypeValidation,
			wantFields: 2,
		},
		{
			name:       "wrapped API error is found",
			err:        fmt.Errorf("load employee: %w", httpapi.NewNotFoundError("Karyawan tidak ditemukan.")),
			wantStatus: http.StatusNotFound,
			wantType:   httpapi.ProblemTypeNotFound,
			wantDetail: "Karyawan tidak ditemukan.",
		},
		{
			name:       "conflict",
			err:        httpapi.NewConflictError("Run sudah dikunci."),
			wantStatus: http.StatusConflict,
			wantType:   httpapi.ProblemTypeConflict,
		},
		{
			name:       "unknown error hides its message",
			err:        errors.New("pq: relation employees does not exist"),
			wantStatus: http.StatusInternalServerError,
			wantType:   httpapi.ProblemTypeInternal,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			ew := httpapi.NewErrorWriter(slog.New(slog.NewJSONHandler(&logs, nil)))
			h := httpapi.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ew.WriteError(w, r, tc.err)
			}))
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/employees/1", nil)
			req.Header.Set(httpapi.RequestIDHeader, "req-123")
			h.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			p := decodeProblem(t, rec)
			if p.Type != tc.wantType {
				t.Errorf("type = %q, want %q", p.Type, tc.wantType)
			}
			if p.RequestID == nil || *p.RequestID != "req-123" {
				t.Errorf("request_id = %v, want req-123", p.RequestID)
			}
			if p.Instance == nil || *p.Instance != "/api/v1/employees/1" {
				t.Errorf("instance = %v", p.Instance)
			}
			if tc.wantDetail != "" && (p.Detail == nil || *p.Detail != tc.wantDetail) {
				t.Errorf("detail = %v, want %q", p.Detail, tc.wantDetail)
			}
			gotFields := 0
			if p.Errors != nil {
				gotFields = len(*p.Errors)
			}
			if gotFields != tc.wantFields {
				t.Errorf("errors = %d, want %d", gotFields, tc.wantFields)
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
			}

			if tc.wantStatus >= 500 {
				if strings.Contains(rec.Body.String(), "relation") {
					t.Errorf("500 body leaks the internal error: %s", rec.Body)
				}
				if !strings.Contains(logs.String(), "relation employees") || !strings.Contains(logs.String(), "req-123") {
					t.Errorf("500 cause not logged with request id: %s", logs.String())
				}
			} else if logs.Len() != 0 {
				t.Errorf("4xx should not be logged as error: %s", logs.String())
			}
		})
	}
}

func TestErrorWriterWriteRequestError(t *testing.T) {
	ew := httpapi.NewErrorWriter(discardLogger())
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantField  string
	}{
		{name: "decode error is a bad request", err: errors.New("can't decode JSON body: unexpected EOF"), wantStatus: http.StatusBadRequest},
		{name: "generated param error names the field", err: &httpapi.InvalidParamFormatError{ParamName: "limit", Err: errors.New("bad")}, wantStatus: http.StatusUnprocessableEntity, wantField: "limit"},
		{name: "missing required param", err: &httpapi.RequiredParamError{ParamName: "year"}, wantStatus: http.StatusUnprocessableEntity, wantField: "year"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			ew.WriteRequestError(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/x", nil), tc.err)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			p := decodeProblem(t, rec)
			if tc.wantField == "" {
				return
			}
			if p.Errors == nil || len(*p.Errors) != 1 || (*p.Errors)[0].Field != tc.wantField {
				t.Errorf("errors = %+v, want one for %q", p.Errors, tc.wantField)
			}
		})
	}
}

func TestErrorWriterRouterHandlers(t *testing.T) {
	ew := httpapi.NewErrorWriter(discardLogger())

	rec := httptest.NewRecorder()
	ew.NotFound(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/nope", nil))
	if rec.Code != http.StatusNotFound || decodeProblem(t, rec).Type != httpapi.ProblemTypeNotFound {
		t.Errorf("NotFound: status %d body %s", rec.Code, rec.Body)
	}

	rec = httptest.NewRecorder()
	ew.MethodNotAllowed(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/healthz", nil))
	if rec.Code != http.StatusMethodNotAllowed || decodeProblem(t, rec).Type != httpapi.ProblemTypeMethodNotAllowed {
		t.Errorf("MethodNotAllowed: status %d body %s", rec.Code, rec.Body)
	}
}

func TestTooManyRequestsSetsRetryAfter(t *testing.T) {
	ew := httpapi.NewErrorWriter(slog.New(slog.NewJSONHandler(io.Discard, nil)))
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/me/face-enrollments", nil)
	ew.WriteError(rec, req, httpapi.NewTooManyRequestsError("Coba lagi nanti.", 1500*time.Millisecond))
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "2" ||
		rec.Header().Get("Content-Type") != httpapi.ProblemContentType || !strings.Contains(rec.Body.String(), httpapi.ProblemTypeTooManyRequests) {
		t.Errorf("response = %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
}
