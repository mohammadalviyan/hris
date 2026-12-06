package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOperationMatcher(t *testing.T) {
	spec, err := GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	match, err := NewOperationMatcher(spec)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		method, path string
		want         string // "" = no operation
	}{
		{http.MethodGet, "/api/v1/auth/me", "GetMe"},
		{http.MethodPost, "/api/v1/auth/login", "Login"},
		{http.MethodGet, "/healthz", "GetHealthz"},
		{http.MethodGet, "/api/v1/auth/login", ""},
		{http.MethodGet, "/api/v1/nope", ""},
	}
	for _, tc := range tests {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			var got string
			var ok bool
			h := match(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				got, ok = OperationIDFrom(r.Context())
			}))
			req := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil)
			req.Host = "nusantara.localhost:5173"
			h.ServeHTTP(httptest.NewRecorder(), req)
			if got != tc.want || ok != (tc.want != "") {
				t.Errorf("operation = %q (%v), want %q", got, ok, tc.want)
			}
		})
	}
}
