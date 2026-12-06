package auth

import (
	"errors"
	"net/http"
	"net/netip"
	"strings"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

// access is what an operation needs from the session.
type access int

const (
	// accessComplete needs a session that passed every factor. It is the
	// default: an operation not listed in operationAccess needs it.
	accessComplete access = iota
	// accessAnySession accepts a session still waiting for 2FA.
	accessAnySession
	// accessPublic needs no session; one is still resolved when present.
	accessPublic
)

// operationAccess lists the operations that do not need a complete
// session. Everything else under /api/ is denied without one.
var operationAccess = map[string]access{
	"GET /api/v1/auth/tenant":           accessPublic,
	"POST /api/v1/auth/login":           accessPublic,
	"POST /api/v1/auth/logout":          accessPublic,
	"POST /api/v1/auth/password/forgot": accessPublic,
	"POST /api/v1/auth/password/reset":  accessPublic,
	"POST /api/v1/auth/2fa/verify":      accessAnySession,
	"POST /api/v1/auth/2fa/setup":       accessAnySession,
	"POST /api/v1/auth/2fa/enable":      accessAnySession,
}

const authPathPrefix = "/api/v1/auth/"

// errNoTenant is logged when the session middleware runs without the
// tenant middleware before it (a wiring bug).
var errNoTenant = errors.New("auth: session middleware needs the tenant middleware first")

// Middleware resolves the hris_session cookie of /api/ requests into a
// Principal (PrincipalFrom) and denies by default: an operation needs a
// complete session unless operationAccess says otherwise. It answers 401
// urn:hris:problem:unauthorized without a valid session and 401
// urn:hris:problem:mfa-required for a session still waiting for 2FA. It
// runs after tenant resolution and before CSRF.
func (h *Handler) Middleware(ew *httpapi.ErrorWriter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t, ok := tenant.FromContext(r.Context())
			if !ok {
				ew.WriteError(w, r, errNoTenant)
				return
			}
			if strings.HasPrefix(r.URL.Path, authPathPrefix) {
				w.Header().Set("Cache-Control", "no-store")
			}

			state := requestState{meta: requestMeta(r)}
			if c, err := r.Cookie(httpapi.SessionCookieName); err == nil {
				state.token = c.Value
			}
			ctx := withRequestState(r.Context(), state)

			var (
				p          Principal
				hasSession bool
			)
			if state.token != "" {
				var err error
				p, err = h.svc.Authenticate(ctx, t, state.token)
				switch {
				case err == nil:
					hasSession = true
					ctx = WithPrincipal(ctx, p)
				case errors.Is(err, ErrNoSession):
					clearSessionCookie(w)
				default:
					ew.WriteError(w, r, err)
					return
				}
			}

			switch operationAccess[r.Method+" "+r.URL.Path] {
			case accessPublic:
			case accessAnySession:
				if !hasSession {
					ew.WriteError(w, r, httpapi.NewUnauthorizedError("Silakan masuk terlebih dahulu."))
					return
				}
			case accessComplete:
				if !hasSession {
					ew.WriteError(w, r, httpapi.NewUnauthorizedError("Silakan masuk terlebih dahulu."))
					return
				}
				if !p.Complete() {
					ew.WriteError(w, r, httpapi.NewMFARequiredError())
					return
				}
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// requestMeta takes the client address from the connection. A trusted
// proxy header is not read yet: production behind a load balancer needs
// it (docs/08-open-questions.md).
func requestMeta(r *http.Request) RequestMeta {
	m := RequestMeta{UserAgent: r.UserAgent()}
	if ap, err := netip.ParseAddrPort(r.RemoteAddr); err == nil {
		m.IP = ap.Addr().Unmap()
	}
	return m
}
