package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

// Handler serves the /api/v1/auth endpoints of the strict server. Embed
// it in the type passed to httpapi.NewStrictHandlerWithOptions.
type Handler struct {
	svc *Service
	now func() time.Time
}

// NewHandler returns the auth handlers for svc.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc, now: func() time.Time { return svc.now() }}
}

var errNoPrincipal = errors.New("auth: handler reached without a session")

func tenantFrom(ctx context.Context) (tenant.Tenant, error) {
	t, ok := tenant.FromContext(ctx)
	if !ok {
		return tenant.Tenant{}, errNoTenant
	}
	return t, nil
}

func principalFrom(ctx context.Context) (Principal, error) {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		// The middleware lets no request through here without one.
		return Principal{}, errNoPrincipal
	}
	return p, nil
}

func (h *Handler) GetAuthTenant(ctx context.Context, _ httpapi.GetAuthTenantRequestObject) (httpapi.GetAuthTenantResponseObject, error) {
	t, err := tenantFrom(ctx)
	if err != nil {
		return nil, err
	}
	name, err := h.svc.CompanyName(ctx, t)
	if err != nil {
		return nil, err
	}
	return httpapi.GetAuthTenant200JSONResponse{Slug: t.Slug, Name: name}, nil
}

func (h *Handler) Login(ctx context.Context, req httpapi.LoginRequestObject) (httpapi.LoginResponseObject, error) {
	t, err := tenantFrom(ctx)
	if err != nil {
		return nil, err
	}
	state := requestStateFrom(ctx)
	in := LoginInput{
		Email:         string(req.Body.Email),
		Password:      req.Body.Password,
		Remember:      req.Body.Remember != nil && *req.Body.Remember,
		PreviousToken: state.token,
	}
	res, err := h.svc.Login(ctx, t, in, state.meta)
	if err != nil {
		return nil, err
	}
	return loginResponse{body: httpapi.Login200JSONResponse{Next: res.Next}, grant: res.Session, now: h.now()}, nil
}

func (h *Handler) VerifyTwoFactor(ctx context.Context, req httpapi.VerifyTwoFactorRequestObject) (httpapi.VerifyTwoFactorResponseObject, error) {
	t, err := tenantFrom(ctx)
	if err != nil {
		return nil, err
	}
	p, err := principalFrom(ctx)
	if err != nil {
		return nil, err
	}
	var code, recovery string
	if req.Body.Code != nil {
		code = *req.Body.Code
	}
	if req.Body.RecoveryCode != nil {
		recovery = *req.Body.RecoveryCode
	}
	grant, err := h.svc.VerifyMFA(ctx, t, p, code, recovery, requestStateFrom(ctx).meta)
	if err != nil {
		return nil, err
	}
	return verifyResponse{grant: grant, now: h.now()}, nil
}

func (h *Handler) SetupTwoFactor(ctx context.Context, _ httpapi.SetupTwoFactorRequestObject) (httpapi.SetupTwoFactorResponseObject, error) {
	t, err := tenantFrom(ctx)
	if err != nil {
		return nil, err
	}
	p, err := principalFrom(ctx)
	if err != nil {
		return nil, err
	}
	s, err := h.svc.SetupMFA(ctx, t, p)
	if err != nil {
		return nil, err
	}
	return httpapi.SetupTwoFactor200JSONResponse{Secret: s.Secret, OtpauthURI: s.OTPAuthURI, QrCode: s.QRCode}, nil
}

func (h *Handler) EnableTwoFactor(ctx context.Context, req httpapi.EnableTwoFactorRequestObject) (httpapi.EnableTwoFactorResponseObject, error) {
	t, err := tenantFrom(ctx)
	if err != nil {
		return nil, err
	}
	p, err := principalFrom(ctx)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.EnableMFA(ctx, t, p, req.Body.Code, requestStateFrom(ctx).meta)
	if err != nil {
		return nil, err
	}
	return enableResponse{body: httpapi.EnableTwoFactor200JSONResponse{RecoveryCodes: res.RecoveryCodes}, grant: res.Session, now: h.now()}, nil
}

func (h *Handler) RegenerateRecoveryCodes(ctx context.Context, req httpapi.RegenerateRecoveryCodesRequestObject) (httpapi.RegenerateRecoveryCodesResponseObject, error) {
	t, err := tenantFrom(ctx)
	if err != nil {
		return nil, err
	}
	p, err := principalFrom(ctx)
	if err != nil {
		return nil, err
	}
	codes, err := h.svc.RegenerateRecoveryCodes(ctx, t, p, req.Body.Code, requestStateFrom(ctx).meta)
	if err != nil {
		return nil, err
	}
	return httpapi.RegenerateRecoveryCodes200JSONResponse{RecoveryCodes: codes}, nil
}

func (h *Handler) Logout(ctx context.Context, _ httpapi.LogoutRequestObject) (httpapi.LogoutResponseObject, error) {
	t, err := tenantFrom(ctx)
	if err != nil {
		return nil, err
	}
	state := requestStateFrom(ctx)
	if err := h.svc.Logout(ctx, t, state.token, state.meta); err != nil {
		return nil, err
	}
	return logoutResponse{}, nil
}

func (h *Handler) GetMe(ctx context.Context, _ httpapi.GetMeRequestObject) (httpapi.GetMeResponseObject, error) {
	t, err := tenantFrom(ctx)
	if err != nil {
		return nil, err
	}
	p, err := principalFrom(ctx)
	if err != nil {
		return nil, err
	}
	me, err := h.svc.Me(ctx, t, p)
	if err != nil {
		return nil, err
	}
	noStore := "no-store"
	return httpapi.GetMe200JSONResponse{Body: me, Headers: httpapi.GetMe200ResponseHeaders{CacheControl: &noStore}}, nil
}

func (h *Handler) ForgotPassword(ctx context.Context, req httpapi.ForgotPasswordRequestObject) (httpapi.ForgotPasswordResponseObject, error) {
	t, err := tenantFrom(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.ForgotPassword(ctx, t, string(req.Body.Email), requestStateFrom(ctx).meta); err != nil {
		return nil, err
	}
	return httpapi.ForgotPassword202Response{}, nil
}

func (h *Handler) ResetPassword(ctx context.Context, req httpapi.ResetPasswordRequestObject) (httpapi.ResetPasswordResponseObject, error) {
	t, err := tenantFrom(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.ResetPassword(ctx, t, req.Body.Token, req.Body.Password, requestStateFrom(ctx).meta); err != nil {
		return nil, err
	}
	return httpapi.ResetPassword204Response{}, nil
}

// Responses that also set cookies. The generated types write the body; these
// add hris_session and a matching hris_csrf first.

type loginResponse struct {
	body  httpapi.Login200JSONResponse
	grant SessionGrant
	now   time.Time
}

func (r loginResponse) VisitLoginResponse(w http.ResponseWriter) error {
	setSessionCookies(w, r.grant, r.now)
	return r.body.VisitLoginResponse(w)
}

type verifyResponse struct {
	grant SessionGrant
	now   time.Time
}

func (r verifyResponse) VisitVerifyTwoFactorResponse(w http.ResponseWriter) error {
	setSessionCookies(w, r.grant, r.now)
	return httpapi.VerifyTwoFactor204Response{}.VisitVerifyTwoFactorResponse(w)
}

type enableResponse struct {
	body  httpapi.EnableTwoFactor200JSONResponse
	grant *SessionGrant
	now   time.Time
}

func (r enableResponse) VisitEnableTwoFactorResponse(w http.ResponseWriter) error {
	if r.grant != nil {
		setSessionCookies(w, *r.grant, r.now)
	}
	return r.body.VisitEnableTwoFactorResponse(w)
}

type logoutResponse struct{}

func (logoutResponse) VisitLogoutResponse(w http.ResponseWriter) error {
	clearSessionCookie(w)
	// Back to a double-submit token that no longer derives from the ended
	// session.
	if token, _, err := newSecretToken(); err == nil {
		httpapi.SetCSRFCookie(w, token)
	}
	return httpapi.Logout204Response{}.VisitLogoutResponse(w)
}

// setSessionCookies sets hris_session to the raw token and hris_csrf to the
// token bound to it (docs/04-api.md#sesi-dan-csrf). Without "remember me"
// the session cookie has no expiry and ends with the browser.
func setSessionCookies(w http.ResponseWriter, g SessionGrant, now time.Time) {
	c := &http.Cookie{
		Name:     httpapi.SessionCookieName,
		Value:    g.Token,
		Path:     "/",
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
	if g.Remember {
		c.Expires = g.AbsoluteExpiresAt.UTC()
		c.MaxAge = max(int(g.AbsoluteExpiresAt.Sub(now)/time.Second), 1)
	}
	replaceCookie(w, c)
	httpapi.SetCSRFCookie(w, httpapi.SessionCSRFToken(g.Token))
}

func clearSessionCookie(w http.ResponseWriter) {
	replaceCookie(w, &http.Cookie{
		Name:     httpapi.SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// replaceCookie sets c, dropping a cookie of the same name set earlier in
// the response (the middleware clears a stale session cookie before login
// sets a new one).
func replaceCookie(w http.ResponseWriter, c *http.Cookie) {
	h := w.Header()
	if prev := h.Values("Set-Cookie"); len(prev) > 0 {
		kept := prev[:0:0]
		for _, v := range prev {
			if !strings.HasPrefix(v, c.Name+"=") {
				kept = append(kept, v)
			}
		}
		h["Set-Cookie"] = kept
	}
	http.SetCookie(w, c)
}
