// Package auth signs users in and keeps their sessions: password login,
// TOTP 2FA with recovery codes, the session cookie and its middleware, and
// password reset (screens A01, A02; rules in docs/06-modules.md#auth).
//
// Layers: Handler (HTTP, cookies) → Service (rules, transactions) → authdb
// (sqlc). Every query runs in a tenant transaction, so Row Level Security
// keeps users, sessions, recovery codes and tokens inside the tenant of
// the request's subdomain.
//
// Sessions: the cookie hris_session holds a random 256-bit token; the
// database keeps only its SHA-256. A session expires after 8 hours without
// activity or 7 days after login, whichever comes first. A session created
// by a correct password for a user who needs a second factor is "pending"
// (sessions.mfa_pending): it reaches only the 2FA endpoints and logout,
// expires 15 minutes after login, and gets a new token once the second
// factor succeeds.
package auth

import (
	"context"
	"net/netip"
	"time"

	"github.com/google/uuid"
)

// Session and lockout limits (docs/06-modules.md#auth).
const (
	SessionIdleTTL     = 8 * time.Hour
	SessionAbsoluteTTL = 7 * 24 * time.Hour
	// PendingMFATTL bounds a session that waits for its second factor.
	PendingMFATTL = 15 * time.Minute
	// sessionTouchInterval limits idle-window updates to one write per
	// minute per session.
	sessionTouchInterval = time.Minute

	MaxFailedLogins = 5
	LockDuration    = 15 * time.Minute

	PasswordResetTTL = 30 * time.Minute
	// PasswordResetPath is the web app route that sets a new password; the
	// token travels in the fragment so it never reaches server logs.
	PasswordResetPath = "/atur-ulang-password" //nolint:gosec // G101: a route, not a credential
)

// Pending second factor of a session (sessions.mfa_pending).
const (
	PendingVerify = "verify"
	PendingSetup  = "setup"
)

// Token kinds (user_tokens.kind).
const (
	tokenKindInvite        = "invite"
	tokenKindPasswordReset = "password_reset"
)

// FieldCodeSameAsEmail is the validation code of a password equal to the
// email address.
const FieldCodeSameAsEmail = "same_as_email"

// FieldCodeInvalidToken is the validation code of an unknown, expired or
// used link token.
const FieldCodeInvalidToken = "invalid_token"

// Audit actions written by this package.
const (
	ActionLogin                   = "auth.login"
	ActionLoginFailed             = "auth.login_failed"
	ActionAccountLocked           = "auth.account_locked"
	ActionLogout                  = "auth.logout"
	ActionMFAFailed               = "auth.mfa_failed"
	ActionMFAEnable               = "auth.mfa_enable"
	ActionRecoveryCodeUse         = "auth.recovery_code_use"
	ActionRecoveryCodesRegenerate = "auth.recovery_codes_regenerate"
	ActionPasswordResetRequest    = "auth.password_reset_request"
	ActionPasswordReset           = "auth.password_reset"
	ActionInviteAccept            = "user.invite_accept"
	auditEntityUser               = "user"
	auditEntitySession            = "session"
)

// Principal is the signed-in user of a request, set by the session
// middleware.
type Principal struct {
	SessionID uuid.UUID
	UserID    uuid.UUID
	// Pending is PendingVerify or PendingSetup while the second factor is
	// missing, else "".
	Pending           string
	Remember          bool
	AbsoluteExpiresAt time.Time
}

// Complete reports whether the session passed every factor it needs.
func (p Principal) Complete() bool { return p.Pending == "" }

// RequestMeta is what the service records about the client.
type RequestMeta struct {
	IP        netip.Addr
	UserAgent string
}

type principalKey struct{}

type requestKey struct{}

// requestState is what the session middleware learns about a request.
type requestState struct {
	meta RequestMeta
	// token is the raw hris_session cookie value, "" when absent.
	token string
}

// WithPrincipal returns a copy of ctx carrying p.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// PrincipalFrom returns the signed-in user of the request, if any. Pending
// sessions are returned too; check Complete.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

func withRequestState(ctx context.Context, s requestState) context.Context {
	return context.WithValue(ctx, requestKey{}, s)
}

// RequestMetaFrom returns what the session middleware recorded about the
// client of the request (address, user agent), for audit entries of other
// modules. It is zero outside the /api/ chain.
func RequestMetaFrom(ctx context.Context) RequestMeta {
	return requestStateFrom(ctx).meta
}

func requestStateFrom(ctx context.Context) requestState {
	s, _ := ctx.Value(requestKey{}).(requestState)
	return s
}
