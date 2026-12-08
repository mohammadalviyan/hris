package auth

import (
	"errors"
	"net/http"
	"net/netip"
	"strings"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

const authPathPrefix = "/api/v1/auth/"

// errNoTenant is logged when the session middleware runs without the
// tenant middleware before it (a wiring bug).
var errNoTenant = errors.New("auth: session middleware needs the tenant middleware first")

// Middleware resolves the hris_session cookie of /api/ requests into a
// Principal (PrincipalFrom) and denies by default: an operation needs a
// complete session unless its rbac rule (rbac.RuleFor, looked up by the
// operationId httpapi.NewOperationMatcher found) says otherwise; requests
// that match no operation need one too. It answers 401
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

			need := rbac.AuthComplete
			if op, ok := httpapi.OperationIDFrom(r.Context()); ok {
				need = rbac.RuleFor(op).Authentication()
			}
			switch need {
			case rbac.AuthPublic:
			case rbac.AuthPending:
				if !hasSession {
					ew.WriteError(w, r, httpapi.NewUnauthorizedError("Silakan masuk terlebih dahulu."))
					return
				}
			case rbac.AuthComplete:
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

// LoadSubject is the rbac.SubjectLoader of the API: it loads the Subject of
// the request's signed-in user. Authorize calls it only for operations
// that need a permission or rbac.SignedInSubject, which always need a
// complete session, so the
// session middleware has already answered 401 for requests without one.
func (h *Handler) LoadSubject(r *http.Request) (rbac.Subject, error) {
	ctx := r.Context()
	t, err := tenantFrom(ctx)
	if err != nil {
		return rbac.Subject{}, err
	}
	p, ok := PrincipalFrom(ctx)
	if !ok || !p.Complete() {
		return rbac.Subject{}, errNoPrincipal
	}
	return h.svc.Subject(ctx, t, p)
}
