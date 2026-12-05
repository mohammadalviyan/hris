package httpapi

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"strings"
	"time"
)

// Cookie and header names of the session and CSRF protection. The session
// cookie itself is created by the auth module (HRIS-004); CSRF only reads it.
const (
	SessionCookieName = "hris_session"
	CSRFCookieName    = "hris_csrf"
	CSRFHeaderName    = "X-CSRF-Token"
)

// csrfCookieMaxAge matches the absolute session lifetime (7 days), so the
// cookie outlives a browser restart together with a "remember me" session.
const csrfCookieMaxAge = 7 * 24 * time.Hour

// csrfTokenLen is the length of a token: 32 bytes in unpadded base64url.
const csrfTokenLen = 43

// csrfDerivationLabel separates the CSRF token from any other value derived
// from the session token.
const csrfDerivationLabel = "hris csrf v1"

// CSRF protects state-changing requests (POST, PUT, PATCH, DELETE) in two
// layers:
//
//  1. net/http's CrossOriginProtection rejects requests that browsers mark
//     as cross-origin (Sec-Fetch-Site, or Origin not matching Host). Sibling
//     tenant subdomains count as cross-origin.
//  2. The X-CSRF-Token header must equal the expected token:
//     - with a session cookie: SessionCSRFToken(session token), an HMAC
//     keyed by the secret session token, so the CSRF token is bound to
//     the session and needs no storage;
//     - without one (login, forgot and reset password): the value of the
//     hris_csrf cookie (double-submit).
//
// On every request the middleware makes the readable hris_csrf cookie hold
// the expected token, so the SPA always copies that cookie into the header.
// The decision is recorded in docs/04-api.md.
type CSRF struct {
	ew          *ErrorWriter
	crossOrigin *http.CrossOriginProtection
}

// NewCSRF returns the CSRF middleware. Rejections are written by ew.
func NewCSRF(ew *ErrorWriter) *CSRF {
	c := &CSRF{ew: ew, crossOrigin: http.NewCrossOriginProtection()}
	c.crossOrigin.SetDenyHandler(http.HandlerFunc(c.deny))
	return c
}

// Handler wraps next with both CSRF layers.
func (c *CSRF) Handler(next http.Handler) http.Handler {
	return c.crossOrigin.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		expected := expectedCSRFToken(r)
		if cookie, err := r.Cookie(CSRFCookieName); err != nil || cookie.Value != expected {
			SetCSRFCookie(w, expected)
		}

		if !isSafeMethod(r.Method) {
			got := r.Header.Get(CSRFHeaderName)
			if len(got) != len(expected) || subtle.ConstantTimeCompare([]byte(got), []byte(expected)) != 1 {
				c.deny(w, r)
				return
			}
		}
		next.ServeHTTP(w, r)
	}))
}

func (c *CSRF) deny(w http.ResponseWriter, r *http.Request) {
	c.ew.write(w, r, newCSRFError())
}

// SessionCSRFToken is the CSRF token bound to a session token. The auth
// module calls it when it creates a session and passes the result to
// SetCSRFCookie in the same response.
func SessionCSRFToken(sessionToken string) string {
	mac := hmac.New(sha256.New, []byte(sessionToken))
	mac.Write([]byte(csrfDerivationLabel))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// SetCSRFCookie sets the readable hris_csrf cookie to token, replacing a
// hris_csrf cookie set earlier in the same response. Attributes follow the
// session cookie: Secure, SameSite=Lax, no Domain, so the cookie stays on
// one tenant subdomain.
func SetCSRFCookie(w http.ResponseWriter, token string) {
	h := w.Header()
	if prev := h.Values("Set-Cookie"); len(prev) > 0 {
		kept := prev[:0:0]
		for _, v := range prev {
			if !strings.HasPrefix(v, CSRFCookieName+"=") {
				kept = append(kept, v)
			}
		}
		h["Set-Cookie"] = kept
	}
	//nolint:gosec // G124: HttpOnly is off on purpose; the SPA copies the cookie into X-CSRF-Token.
	http.SetCookie(w, &http.Cookie{
		Name:     CSRFCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(csrfCookieMaxAge / time.Second),
		Secure:   true,
		HttpOnly: false, // the SPA reads it to fill X-CSRF-Token
		SameSite: http.SameSiteLaxMode,
	})
}

// expectedCSRFToken is the token the X-CSRF-Token header must carry.
func expectedCSRFToken(r *http.Request) string {
	if s, err := r.Cookie(SessionCookieName); err == nil && s.Value != "" {
		return SessionCSRFToken(s.Value)
	}
	if c, err := r.Cookie(CSRFCookieName); err == nil && validCSRFToken(c.Value) {
		return c.Value
	}
	return newCSRFToken()
}

func newCSRFToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails: crypto/rand.Read crashes the program instead
	return base64.RawURLEncoding.EncodeToString(b)
}

func validCSRFToken(s string) bool {
	if len(s) != csrfTokenLen {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(s)
	return err == nil
}

func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	default:
		return false
	}
}
