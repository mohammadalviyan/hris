package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

func newCSRFHandler() http.Handler {
	csrf := httpapi.NewCSRF(httpapi.NewErrorWriter(discardLogger()))
	return csrf.Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
}

func csrfCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	var found *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == httpapi.CSRFCookieName {
			if found != nil {
				t.Fatalf("hris_csrf set twice: %v", rec.Header().Values("Set-Cookie"))
			}
			found = c
		}
	}
	return found
}

const (
	sessionToken = "session-token-from-hris-004"
	host         = "nusantara.localhost:5173"
)

func TestCSRF(t *testing.T) {
	preLogin := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	bound := httpapi.SessionCSRFToken(sessionToken)

	tests := []struct {
		name       string
		method     string
		session    string // hris_session cookie
		cookie     string // hris_csrf cookie
		header     string // X-CSRF-Token
		fetchSite  string // Sec-Fetch-Site
		origin     string
		wantStatus int
		wantCookie string // expected hris_csrf Set-Cookie; "new" = any fresh token, "" = none
	}{
		{name: "GET without cookie issues a token", method: http.MethodGet, wantStatus: http.StatusNoContent, wantCookie: "new"},
		{name: "GET with valid cookie keeps it", method: http.MethodGet, cookie: preLogin, wantStatus: http.StatusNoContent},
		{name: "GET with a session moves the cookie to the bound token", method: http.MethodGet, session: sessionToken, cookie: preLogin, wantStatus: http.StatusNoContent, wantCookie: bound},
		{name: "GET with malformed cookie replaces it", method: http.MethodGet, cookie: "x", wantStatus: http.StatusNoContent, wantCookie: "new"},

		{name: "pre-login POST with header equal to cookie", method: http.MethodPost, cookie: preLogin, header: preLogin, wantStatus: http.StatusNoContent},
		{name: "pre-login POST without header", method: http.MethodPost, cookie: preLogin, wantStatus: http.StatusForbidden},
		{name: "pre-login POST with other header", method: http.MethodPost, cookie: preLogin, header: bound, wantStatus: http.StatusForbidden},
		{name: "POST without any cookie is rejected and gets a cookie for the retry", method: http.MethodPost, header: preLogin, wantStatus: http.StatusForbidden, wantCookie: "new"},

		{name: "session POST with bound token", method: http.MethodPost, session: sessionToken, cookie: bound, header: bound, wantStatus: http.StatusNoContent},
		{name: "session DELETE with bound token", method: http.MethodDelete, session: sessionToken, cookie: bound, header: bound, wantStatus: http.StatusNoContent},
		{name: "session POST with a planted pre-login cookie and header", method: http.MethodPost, session: sessionToken, cookie: preLogin, header: preLogin, wantStatus: http.StatusForbidden, wantCookie: bound},
		{name: "session PATCH without header", method: http.MethodPatch, session: sessionToken, cookie: bound, wantStatus: http.StatusForbidden},

		{name: "same-origin fetch passes", method: http.MethodPost, cookie: preLogin, header: preLogin, fetchSite: "same-origin", origin: "http://" + host, wantStatus: http.StatusNoContent},
		{name: "cross-site POST is rejected even with a token", method: http.MethodPost, cookie: preLogin, header: preLogin, fetchSite: "cross-site", wantStatus: http.StatusForbidden},
		{name: "sibling tenant subdomain is rejected", method: http.MethodPost, cookie: preLogin, header: preLogin, fetchSite: "same-site", wantStatus: http.StatusForbidden},
		{name: "foreign Origin without Sec-Fetch-Site is rejected", method: http.MethodPut, cookie: preLogin, header: preLogin, origin: "http://evil.localhost:5173", wantStatus: http.StatusForbidden},
	}

	h := newCSRFHandler()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), tc.method, "http://"+host+"/api/v1/things", nil)
			if tc.session != "" {
				req.AddCookie(&http.Cookie{Name: httpapi.SessionCookieName, Value: tc.session})
			}
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: httpapi.CSRFCookieName, Value: tc.cookie})
			}
			if tc.header != "" {
				req.Header.Set(httpapi.CSRFHeaderName, tc.header)
			}
			if tc.fetchSite != "" {
				req.Header.Set("Sec-Fetch-Site", tc.fetchSite)
			}
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tc.wantStatus, rec.Body)
			}
			if rec.Code == http.StatusForbidden {
				if p := decodeProblem(t, rec); p.Type != httpapi.ProblemTypeCSRF {
					t.Errorf("type = %q, want %q", p.Type, httpapi.ProblemTypeCSRF)
				}
			}

			c := csrfCookie(t, rec)
			switch tc.wantCookie {
			case "":
				if c != nil && tc.fetchSite != "cross-site" && tc.fetchSite != "same-site" && tc.origin == "" {
					t.Errorf("unexpected hris_csrf cookie %q", c.Value)
				}
			case "new":
				if c == nil || len(c.Value) != 43 || c.Value == preLogin {
					t.Fatalf("want a fresh hris_csrf cookie, got %+v", c)
				}
			default:
				if c == nil || c.Value != tc.wantCookie {
					t.Fatalf("hris_csrf = %+v, want %q", c, tc.wantCookie)
				}
			}
			if c != nil && (!c.Secure || c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Domain != "") {
				t.Errorf("cookie attributes = %+v", c)
			}
		})
	}
}

func TestSetCSRFCookieReplacesEarlierValue(t *testing.T) {
	rec := httptest.NewRecorder()
	http.SetCookie(rec, &http.Cookie{Name: httpapi.SessionCookieName, Value: "s"})
	httpapi.SetCSRFCookie(rec, "first")
	httpapi.SetCSRFCookie(rec, "second")

	if c := csrfCookie(t, rec); c == nil || c.Value != "second" {
		t.Fatalf("hris_csrf = %+v, want second", c)
	}
	if n := len(rec.Header().Values("Set-Cookie")); n != 2 {
		t.Errorf("Set-Cookie count = %d, want 2 (session + csrf)", n)
	}
}

func TestSessionCSRFToken(t *testing.T) {
	a := httpapi.SessionCSRFToken("session-a")
	if a != httpapi.SessionCSRFToken("session-a") {
		t.Error("token is not deterministic per session")
	}
	if a == httpapi.SessionCSRFToken("session-b") {
		t.Error("different sessions share a token")
	}
	if len(a) != 43 {
		t.Errorf("len = %d, want 43", len(a))
	}
}
