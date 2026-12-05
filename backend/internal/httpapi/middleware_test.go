package httpapi_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

func TestRequestID(t *testing.T) {
	tests := []struct {
		name     string
		incoming string
		wantSame bool
	}{
		{name: "generated when absent"},
		{name: "kept when safe", incoming: "lb-01.abc_DEF-9", wantSame: true},
		{name: "replaced when unsafe", incoming: "abc\ninjected"},
		{name: "replaced when too long", incoming: strings.Repeat("a", 129)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var inCtx string
			h := httpapi.RequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				inCtx = httpapi.RequestIDFrom(r.Context())
			}))
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			if tc.incoming != "" {
				req.Header.Set(httpapi.RequestIDHeader, tc.incoming)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			got := rec.Header().Get(httpapi.RequestIDHeader)
			if got == "" || got != inCtx {
				t.Fatalf("header %q, context %q", got, inCtx)
			}
			if tc.wantSame != (got == tc.incoming) {
				t.Errorf("id = %q, incoming %q, wantSame %v", got, tc.incoming, tc.wantSame)
			}
		})
	}
}

func TestRecoverer(t *testing.T) {
	var logs bytes.Buffer
	ew := httpapi.NewErrorWriter(slog.New(slog.NewJSONHandler(&logs, nil)))
	h := httpapi.RequestID(httpapi.Recoverer(ew)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom: secret detail")
	})))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/x", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	p := decodeProblem(t, rec)
	if p.Type != httpapi.ProblemTypeInternal || p.RequestID == nil {
		t.Errorf("problem = %+v", p)
	}
	if strings.Contains(rec.Body.String(), "secret") {
		t.Errorf("panic value leaked: %s", rec.Body)
	}
	if !strings.Contains(logs.String(), "boom: secret detail") || !strings.Contains(logs.String(), *p.RequestID) {
		t.Errorf("panic not logged with request id: %s", logs.String())
	}
}

func TestRecovererRepanicsAbortHandler(t *testing.T) {
	h := httpapi.Recoverer(httpapi.NewErrorWriter(discardLogger()))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))
	defer func() {
		if rec := recover(); rec != http.ErrAbortHandler { //nolint:errorlint // sentinel identity.
			t.Errorf("recovered %v, want http.ErrAbortHandler", rec)
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
}

func TestAccessLog(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	h := httpapi.RequestID(httpapi.AccessLog(log)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/employees?q=Sri", nil))

	line := logs.String()
	for _, want := range []string{`"status":418`, `"path":"/api/v1/employees"`, `"request_id":`, `"method":"GET"`} {
		if !strings.Contains(line, want) {
			t.Errorf("log %s missing %s", line, want)
		}
	}
	if strings.Contains(line, "Sri") {
		t.Errorf("query string logged: %s", line)
	}
}

func TestForPathPrefix(t *testing.T) {
	mark := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Scoped", "yes")
			next.ServeHTTP(w, r)
		})
	}
	h := httpapi.ForPathPrefix("/api/", mark)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	for path, want := range map[string]string{"/api/v1/x": "yes", "/healthz": "", "/apix": ""} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		if got := rec.Header().Get("X-Scoped"); got != want {
			t.Errorf("%s: X-Scoped = %q, want %q", path, got, want)
		}
	}
}
