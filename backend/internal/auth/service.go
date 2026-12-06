package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/auth/authdb"
	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/mailer"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

// fieldTOTPSecret is the fieldcrypt field name of users.totp_secret.
const fieldTOTPSecret = "users.totp_secret" //nolint:gosec // G101: a column name, not a credential

// User statuses (users.status).
const (
	userStatusInvited = "invited"
	userStatusActive  = "active"
)

// ErrNoSession means the request has no valid session: no cookie, an
// unknown token, or an expired session.
var ErrNoSession = errors.New("auth: no valid session")

// ManagerResolver places an employee in the reporting line of the active
// jobs (employee_jobs.manager_employee_id): whether the employee manages
// another employee's active job, and who manages the employee's own job.
// Atasan is derived, not stored as a role: IsManager becomes
// rbac.Subject.IsManager (the Manager grantee of the permission matrix)
// and is_manager of GET /auth/me; ReportsTo gives Karyawan their own team
// on the org chart. employee_jobs arrives in HRIS-008, whose employee
// module implements this and is wired with WithManagerResolver in cmd/api;
// until then the default answers the zero Reporting. Reporting runs inside
// the request's tenant transaction (tx), so RLS applies.
type ManagerResolver interface {
	Reporting(ctx context.Context, tx pgx.Tx, employeeID uuid.UUID) (rbac.Reporting, error)
}

type noManagers struct{}

func (noManagers) Reporting(context.Context, pgx.Tx, uuid.UUID) (rbac.Reporting, error) {
	return rbac.Reporting{}, nil
}

// Service holds the auth rules. It is safe for concurrent use.
type Service struct {
	db       platform.TxBeginner
	keys     *fieldcrypt.Keyring
	mail     mailer.Sender
	baseURL  *url.URL
	log      *slog.Logger
	managers ManagerResolver
	argon2   Argon2Params
	now      func() time.Time

	mailWG sync.WaitGroup
}

// Option configures a Service.
type Option func(*Service)

// WithClock replaces time.Now (tests).
func WithClock(now func() time.Time) Option { return func(s *Service) { s.now = now } }

// WithManagerResolver sets how is_manager is derived (HRIS-005, HRIS-008).
func WithManagerResolver(m ManagerResolver) Option { return func(s *Service) { s.managers = m } }

// WithArgon2Params replaces the password hashing cost (tests).
func WithArgon2Params(p Argon2Params) Option { return func(s *Service) { s.argon2 = p } }

// NewService returns the auth service. db is the hris_app pool; keys opens
// TOTP secrets; mail sends reset links; baseURL is TENANT_BASE_URL, under
// which tenant links are built.
func NewService(db platform.TxBeginner, keys *fieldcrypt.Keyring, mail mailer.Sender, baseURL *url.URL, log *slog.Logger, opts ...Option) *Service {
	s := &Service{
		db: db, keys: keys, mail: mail, baseURL: baseURL, log: log,
		managers: noManagers{}, argon2: DefaultArgon2Params, now: time.Now,
	}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Wait blocks until emails started in the background have been handed to
// the sender. Call it on shutdown (and in tests before reading a fake
// mailer).
func (s *Service) Wait() { s.mailWG.Wait() }

type userRow = authdb.GetUserByEmailForUpdateRow

func (s *Service) inTx(ctx context.Context, t tenant.Tenant, userID uuid.UUID, fn func(tx pgx.Tx, q *authdb.Queries) error) error {
	return platform.InTenantTx(ctx, s.db, t.Session(userID), pgx.TxOptions{}, func(tx pgx.Tx) error {
		return fn(tx, authdb.New(tx))
	})
}

func (s *Service) audit(ctx context.Context, tx pgx.Tx, t tenant.Tenant, actor uuid.UUID, meta RequestMeta, e audit.Entry) error {
	e.IP = meta.IP
	_, err := audit.Write(ctx, tx, t.Session(actor), e)
	return err
}

// actAs makes actor the transaction's user, so audit entries written next
// carry it (the audit_logs policy compares the actor with app.user_id).
func actAs(ctx context.Context, tx pgx.Tx, t tenant.Tenant, actor uuid.UUID) error {
	return platform.SetTenantSession(ctx, tx, t.Session(actor))
}

// SessionGrant is a new session token to put in the cookie.
type SessionGrant struct {
	Token             string
	Remember          bool
	AbsoluteExpiresAt time.Time
}

// LoginResult is the outcome of a correct password.
type LoginResult struct {
	Next    httpapi.AuthNext
	Session SessionGrant
}

// LoginInput is what the login form sends.
type LoginInput struct {
	Email    string
	Password string
	Remember bool
	// PreviousToken is the session cookie the browser still had; that
	// session is ended when the new one starts.
	PreviousToken string
}

// Login checks email and password. Wrong credentials, unknown emails,
// invited and inactive users all get the same 401. Five failures in a row
// lock the account for 15 minutes (423); the fifth failure already answers
// 423. A correct password resets the counter and starts a session, pending
// when a second factor is needed.
func (s *Service) Login(ctx context.Context, t tenant.Tenant, in LoginInput, meta RequestMeta) (LoginResult, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	now := s.now()

	var (
		res     LoginResult
		outcome error
	)
	err := s.inTx(ctx, t, uuid.Nil, func(tx pgx.Tx, q *authdb.Queries) error {
		u, err := q.GetUserByEmailForUpdate(ctx, email)
		if errors.Is(err, pgx.ErrNoRows) {
			burnPasswordCheck(in.Password)
			outcome = httpapi.NewInvalidCredentialsError()
			return nil
		}
		if err != nil {
			return fmt.Errorf("auth: load user: %w", err)
		}
		if u.Status != userStatusActive || u.PasswordHash == nil {
			burnPasswordCheck(in.Password)
			outcome = httpapi.NewInvalidCredentialsError()
			return nil
		}
		if u.LockedUntil != nil && u.LockedUntil.After(now) {
			outcome = httpapi.NewAccountLockedError(*u.LockedUntil)
			return nil
		}
		ok, err := VerifyPassword(in.Password, *u.PasswordHash)
		if err != nil {
			return fmt.Errorf("auth: verify password of user %s: %w", u.ID, err)
		}
		if !ok {
			lockedUntil, err := s.recordFailure(ctx, tx, q, t, u, now, meta, ActionLoginFailed)
			if err != nil {
				return err
			}
			outcome = httpapi.NewInvalidCredentialsError()
			if lockedUntil != nil {
				outcome = httpapi.NewAccountLockedError(*lockedUntil)
			}
			return nil
		}

		roles, err := q.ListUserRoleCodes(ctx, u.ID)
		if err != nil {
			return fmt.Errorf("auth: load roles: %w", err)
		}
		if err := q.SetLoginFailures(ctx, authdb.SetLoginFailuresParams{ID: u.ID}); err != nil {
			return fmt.Errorf("auth: reset failures: %w", err)
		}
		if in.PreviousToken != "" {
			if _, err := q.DeleteSessionByTokenHash(ctx, hashToken(in.PreviousToken)); err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("auth: end previous session: %w", err)
			}
		}

		var pending *string
		res.Next = httpapi.AuthNextDone
		switch {
		case u.TotpEnabledAt != nil:
			res.Next, pending = httpapi.AuthNextMfaVerify, new(PendingVerify)
		case requiresMFA(roles):
			res.Next, pending = httpapi.AuthNextMfaSetup, new(PendingSetup)
		}

		grant, err := s.createSession(ctx, q, t, u.ID, in.Remember, pending, now, meta)
		if err != nil {
			return err
		}
		res.Session = grant

		if err := actAs(ctx, tx, t, u.ID); err != nil {
			return err
		}
		if pending == nil {
			return s.audit(ctx, tx, t, u.ID, meta, audit.Entry{
				Action: ActionLogin, EntityType: auditEntityUser, EntityID: u.ID,
				After: map[string]any{"mfa": "none", "remember": in.Remember},
			})
		}
		return nil
	})
	if err != nil {
		return LoginResult{}, err
	}
	if outcome != nil {
		return LoginResult{}, outcome
	}
	return res, nil
}

// recordFailure counts a failed password or second factor. The fifth
// failure in a row locks the account, ends its pending sessions and returns
// when the lock ends; earlier failures return nil.
func (s *Service) recordFailure(ctx context.Context, tx pgx.Tx, q *authdb.Queries, t tenant.Tenant, u userRow, now time.Time, meta RequestMeta, action string) (*time.Time, error) {
	count := u.FailedLoginCount + 1
	var lockedUntil *time.Time
	if count >= MaxFailedLogins {
		lockedUntil = new(now.Add(LockDuration))
		count = 0
	}
	if err := q.SetLoginFailures(ctx, authdb.SetLoginFailuresParams{ID: u.ID, FailedLoginCount: count, LockedUntil: lockedUntil}); err != nil {
		return nil, fmt.Errorf("auth: record failure: %w", err)
	}
	// The person failing is not proven to be the user: no actor.
	if err := actAs(ctx, tx, t, uuid.Nil); err != nil {
		return nil, err
	}
	if err := s.audit(ctx, tx, t, uuid.Nil, meta, audit.Entry{
		Action: action, EntityType: auditEntityUser, EntityID: u.ID,
		After: map[string]any{"failed_count": u.FailedLoginCount + 1},
	}); err != nil {
		return nil, err
	}
	if lockedUntil != nil {
		if _, err := q.DeleteUserPendingSessions(ctx, u.ID); err != nil {
			return nil, fmt.Errorf("auth: end pending sessions: %w", err)
		}
		if err := s.audit(ctx, tx, t, uuid.Nil, meta, audit.Entry{
			Action: ActionAccountLocked, EntityType: auditEntityUser, EntityID: u.ID,
			After: map[string]any{"locked_until": lockedUntil.UTC().Format(time.RFC3339)},
		}); err != nil {
			return nil, err
		}
	}
	return lockedUntil, nil
}

func (s *Service) createSession(ctx context.Context, q *authdb.Queries, t tenant.Tenant, userID uuid.UUID, remember bool, pending *string, now time.Time, meta RequestMeta) (SessionGrant, error) {
	token, hash, err := newSecretToken()
	if err != nil {
		return SessionGrant{}, err
	}
	absolute := now.Add(SessionAbsoluteTTL)
	idle := now.Add(SessionIdleTTL)
	if pending != nil {
		idle = now.Add(PendingMFATTL)
	}
	p := authdb.CreateSessionParams{
		TenantID: t.ID, UserID: userID, TokenHash: hash, Remember: remember, CreatedAt: now,
		IdleExpiresAt: idle, AbsoluteExpiresAt: absolute, MfaPending: pending,
	}
	if meta.IP.IsValid() {
		p.Ip = new(meta.IP)
	}
	if ua := truncate(meta.UserAgent, 512); ua != "" {
		p.UserAgent = &ua
	}
	if _, err := q.CreateSession(ctx, p); err != nil {
		return SessionGrant{}, fmt.Errorf("auth: create session: %w", err)
	}
	return SessionGrant{Token: token, Remember: remember, AbsoluteExpiresAt: absolute}, nil
}

// Authenticate resolves a session token. Expired sessions and sessions of
// users who are no longer active are deleted and give ErrNoSession. A
// complete session's idle window is extended at most once a minute.
func (s *Service) Authenticate(ctx context.Context, t tenant.Tenant, token string) (Principal, error) {
	if token == "" {
		return Principal{}, ErrNoSession
	}
	now := s.now()
	var (
		p     Principal
		found bool
	)
	err := s.inTx(ctx, t, uuid.Nil, func(_ pgx.Tx, q *authdb.Queries) error {
		row, err := q.GetSessionByTokenHash(ctx, hashToken(token))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("auth: load session: %w", err)
		}
		if !now.Before(row.IdleExpiresAt) || !now.Before(row.AbsoluteExpiresAt) || row.UserStatus != userStatusActive {
			if err := q.DeleteSession(ctx, row.ID); err != nil {
				return fmt.Errorf("auth: delete expired session: %w", err)
			}
			return nil
		}
		found = true
		p = Principal{SessionID: row.ID, UserID: row.UserID, Remember: row.Remember, AbsoluteExpiresAt: row.AbsoluteExpiresAt}
		if row.MfaPending != nil {
			p.Pending = *row.MfaPending
			return nil
		}
		if now.Sub(row.LastSeenAt) >= sessionTouchInterval {
			idle := minTime(now.Add(SessionIdleTTL), row.AbsoluteExpiresAt)
			if err := q.TouchSession(ctx, authdb.TouchSessionParams{ID: row.ID, LastSeenAt: now, IdleExpiresAt: idle}); err != nil {
				return fmt.Errorf("auth: touch session: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return Principal{}, err
	}
	if !found {
		return Principal{}, ErrNoSession
	}
	return p, nil
}

// VerifyMFA completes a session pending PendingVerify with a TOTP code or
// a recovery code. A wrong code counts as a failed login. On success the
// session gets a new token.
func (s *Service) VerifyMFA(ctx context.Context, t tenant.Tenant, p Principal, code, recoveryCode string, meta RequestMeta) (SessionGrant, error) {
	if p.Pending != PendingVerify {
		return SessionGrant{}, httpapi.NewConflictError("Sesi ini tidak sedang menunggu kode verifikasi dua langkah.")
	}
	field := "code"
	switch {
	case code != "" && recoveryCode != "":
		return SessionGrant{}, httpapi.NewValidationError(httpapi.FieldError{Field: "recovery_code", Code: httpapi.FieldCodeInvalid,
			Message: "Isi kode authenticator atau kode pemulihan, tidak keduanya."})
	case code == "" && recoveryCode == "":
		return SessionGrant{}, httpapi.NewValidationError(httpapi.FieldError{Field: "code", Code: httpapi.FieldCodeRequired,
			Message: "Masukkan kode 6 digit dari aplikasi authenticator."})
	case recoveryCode != "":
		field = "recovery_code"
	}

	now := s.now()
	var (
		grant   SessionGrant
		outcome error
	)
	err := s.inTx(ctx, t, uuid.Nil, func(tx pgx.Tx, q *authdb.Queries) error {
		u, err := s.lockUser(ctx, q, p.UserID)
		if err != nil {
			return err
		}
		if u.LockedUntil != nil && u.LockedUntil.After(now) {
			if err := q.DeleteSession(ctx, p.SessionID); err != nil {
				return fmt.Errorf("auth: end pending session: %w", err)
			}
			outcome = httpapi.NewAccountLockedError(*u.LockedUntil)
			return nil
		}
		if u.TotpEnabledAt == nil {
			outcome = httpapi.NewConflictError("Verifikasi dua langkah belum aktif untuk akun ini.")
			return nil
		}

		method := "totp"
		ok := false
		if recoveryCode != "" {
			method = "recovery_code"
			_, err := q.UseRecoveryCode(ctx, authdb.UseRecoveryCodeParams{UserID: u.ID, CodeHash: hashRecoveryCode(u.ID, recoveryCode), UsedAt: &now})
			switch {
			case err == nil:
				ok = true
			case !errors.Is(err, pgx.ErrNoRows):
				return fmt.Errorf("auth: use recovery code: %w", err)
			}
		} else {
			secret, err := s.openTOTPSecret(ctx, tx, t, u.TotpSecret)
			if err != nil {
				return err
			}
			var step int64
			if step, ok = verifyTOTP(secret, code, now, u.TotpLastStep); ok {
				if err := q.SetTOTPLastStep(ctx, authdb.SetTOTPLastStepParams{ID: u.ID, TotpLastStep: &step}); err != nil {
					return fmt.Errorf("auth: store totp step: %w", err)
				}
			}
		}
		if !ok {
			lockedUntil, err := s.recordFailure(ctx, tx, q, t, u, now, meta, ActionMFAFailed)
			if err != nil {
				return err
			}
			if lockedUntil != nil {
				outcome = httpapi.NewAccountLockedError(*lockedUntil)
				return nil
			}
			outcome = httpapi.NewValidationError(httpapi.FieldError{Field: field, Code: httpapi.FieldCodeInvalid,
				Message: invalidCodeMessage(field)})
			return nil
		}

		if err := q.SetLoginFailures(ctx, authdb.SetLoginFailuresParams{ID: u.ID}); err != nil {
			return fmt.Errorf("auth: reset failures: %w", err)
		}
		grant, err = s.completeSession(ctx, q, p, now)
		if err != nil {
			return err
		}
		if err := actAs(ctx, tx, t, u.ID); err != nil {
			return err
		}
		if method == "recovery_code" {
			left, err := q.CountUnusedRecoveryCodes(ctx, u.ID)
			if err != nil {
				return fmt.Errorf("auth: count recovery codes: %w", err)
			}
			if err := s.audit(ctx, tx, t, u.ID, meta, audit.Entry{
				Action: ActionRecoveryCodeUse, EntityType: auditEntityUser, EntityID: u.ID,
				After: map[string]any{"remaining": left},
			}); err != nil {
				return err
			}
		}
		return s.audit(ctx, tx, t, u.ID, meta, audit.Entry{
			Action: ActionLogin, EntityType: auditEntityUser, EntityID: u.ID,
			After: map[string]any{"mfa": method, "remember": p.Remember},
		})
	})
	if err != nil {
		return SessionGrant{}, err
	}
	if outcome != nil {
		return SessionGrant{}, outcome
	}
	return grant, nil
}

func invalidCodeMessage(field string) string {
	if field == "recovery_code" {
		return "Kode pemulihan salah atau sudah dipakai."
	}
	return "Kode salah atau sudah kedaluwarsa. Masukkan kode terbaru dari aplikasi authenticator."
}

func (s *Service) lockUser(ctx context.Context, q *authdb.Queries, id uuid.UUID) (userRow, error) {
	row, err := q.GetUserForUpdate(ctx, id)
	if err != nil {
		return userRow{}, fmt.Errorf("auth: load user %s: %w", id, err)
	}
	return userRow(row), nil
}

// completeSession turns a pending session into a complete one under a new
// token.
func (s *Service) completeSession(ctx context.Context, q *authdb.Queries, p Principal, now time.Time) (SessionGrant, error) {
	token, hash, err := newSecretToken()
	if err != nil {
		return SessionGrant{}, err
	}
	if err := q.CompleteSessionMFA(ctx, authdb.CompleteSessionMFAParams{
		ID: p.SessionID, TokenHash: hash, MfaVerifiedAt: &now,
		IdleExpiresAt: minTime(now.Add(SessionIdleTTL), p.AbsoluteExpiresAt),
	}); err != nil {
		return SessionGrant{}, fmt.Errorf("auth: complete session: %w", err)
	}
	return SessionGrant{Token: token, Remember: p.Remember, AbsoluteExpiresAt: p.AbsoluteExpiresAt}, nil
}

func (s *Service) openTOTPSecret(ctx context.Context, tx pgx.Tx, t tenant.Tenant, sealed []byte) ([]byte, error) {
	c, err := s.keys.ForTenant(ctx, tx, t.ID)
	if err != nil {
		return nil, fmt.Errorf("auth: tenant cipher: %w", err)
	}
	secret, err := c.Open(fieldTOTPSecret, sealed)
	if err != nil {
		return nil, fmt.Errorf("auth: open totp secret: %w", err)
	}
	return secret, nil
}

// TOTPSetup is a new, not yet active TOTP secret.
type TOTPSetup struct {
	Secret     string
	OTPAuthURI string
	QRCode     string
}

// SetupMFA creates a new pending TOTP secret for the user, replacing a
// pending one. It is refused (409) once 2FA is active and for a session
// that should verify a code instead.
func (s *Service) SetupMFA(ctx context.Context, t tenant.Tenant, p Principal) (TOTPSetup, error) {
	if p.Pending == PendingVerify {
		return TOTPSetup{}, httpapi.NewConflictError("Masukkan kode dari aplikasi authenticator untuk menyelesaikan login.")
	}
	var out TOTPSetup
	err := s.inTx(ctx, t, p.UserID, func(tx pgx.Tx, q *authdb.Queries) error {
		u, err := s.lockUser(ctx, q, p.UserID)
		if err != nil {
			return err
		}
		if u.TotpEnabledAt != nil {
			return httpapi.NewConflictError("Verifikasi dua langkah sudah aktif.")
		}
		secret, err := newTOTPSecret()
		if err != nil {
			return err
		}
		c, err := s.keys.ForTenant(ctx, tx, t.ID)
		if err != nil {
			return fmt.Errorf("auth: tenant cipher: %w", err)
		}
		sealed, err := c.Seal(fieldTOTPSecret, secret)
		if err != nil {
			return fmt.Errorf("auth: seal totp secret: %w", err)
		}
		if err := q.SetPendingTOTPSecret(ctx, authdb.SetPendingTOTPSecretParams{ID: u.ID, TotpSecret: sealed}); err != nil {
			return fmt.Errorf("auth: store totp secret: %w", err)
		}
		uri := otpauthURI(secret, "HRIS "+t.Name, u.Email)
		qrCode, err := qrDataURI(uri)
		if err != nil {
			return err
		}
		out = TOTPSetup{Secret: totpEncoding.EncodeToString(secret), OTPAuthURI: uri, QRCode: qrCode}
		return nil
	})
	return out, err
}

// EnableResult carries the recovery codes and, when the session was
// pending setup, its new token.
type EnableResult struct {
	RecoveryCodes []string
	Session       *SessionGrant
}

// EnableMFA activates the pending TOTP secret with its first code and
// issues recovery codes. A session pending setup becomes complete.
func (s *Service) EnableMFA(ctx context.Context, t tenant.Tenant, p Principal, code string, meta RequestMeta) (EnableResult, error) {
	if p.Pending == PendingVerify {
		return EnableResult{}, httpapi.NewConflictError("Masukkan kode dari aplikasi authenticator untuk menyelesaikan login.")
	}
	now := s.now()
	var out EnableResult
	err := s.inTx(ctx, t, p.UserID, func(tx pgx.Tx, q *authdb.Queries) error {
		u, err := s.lockUser(ctx, q, p.UserID)
		if err != nil {
			return err
		}
		if u.TotpEnabledAt != nil {
			return httpapi.NewConflictError("Verifikasi dua langkah sudah aktif.")
		}
		if u.TotpSecret == nil {
			return httpapi.NewConflictError("Mulai aktivasi verifikasi dua langkah terlebih dahulu.")
		}
		secret, err := s.openTOTPSecret(ctx, tx, t, u.TotpSecret)
		if err != nil {
			return err
		}
		step, ok := verifyTOTP(secret, code, now, nil)
		if !ok {
			return httpapi.NewValidationError(httpapi.FieldError{Field: "code", Code: httpapi.FieldCodeInvalid,
				Message: invalidCodeMessage("code")})
		}
		if err := q.EnableTOTP(ctx, authdb.EnableTOTPParams{ID: u.ID, TotpEnabledAt: &now, TotpLastStep: &step}); err != nil {
			return fmt.Errorf("auth: enable totp: %w", err)
		}
		if out.RecoveryCodes, err = s.replaceRecoveryCodes(ctx, q, t, u.ID); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, t, u.ID, meta, audit.Entry{
			Action: ActionMFAEnable, EntityType: auditEntityUser, EntityID: u.ID,
			After: map[string]any{"method": "totp", "recovery_codes": RecoveryCodeCount},
		}); err != nil {
			return err
		}
		if p.Pending == PendingSetup {
			grant, err := s.completeSession(ctx, q, p, now)
			if err != nil {
				return err
			}
			out.Session = &grant
			return s.audit(ctx, tx, t, u.ID, meta, audit.Entry{
				Action: ActionLogin, EntityType: auditEntityUser, EntityID: u.ID,
				After: map[string]any{"mfa": "totp_setup", "remember": p.Remember},
			})
		}
		return nil
	})
	if err != nil {
		return EnableResult{}, err
	}
	return out, nil
}

// RegenerateRecoveryCodes replaces all recovery codes after checking a
// current TOTP code. Only complete sessions may call it.
func (s *Service) RegenerateRecoveryCodes(ctx context.Context, t tenant.Tenant, p Principal, code string, meta RequestMeta) ([]string, error) {
	now := s.now()
	var codes []string
	err := s.inTx(ctx, t, p.UserID, func(tx pgx.Tx, q *authdb.Queries) error {
		u, err := s.lockUser(ctx, q, p.UserID)
		if err != nil {
			return err
		}
		if u.TotpEnabledAt == nil {
			return httpapi.NewConflictError("Verifikasi dua langkah belum aktif.")
		}
		secret, err := s.openTOTPSecret(ctx, tx, t, u.TotpSecret)
		if err != nil {
			return err
		}
		step, ok := verifyTOTP(secret, code, now, u.TotpLastStep)
		if !ok {
			return httpapi.NewValidationError(httpapi.FieldError{Field: "code", Code: httpapi.FieldCodeInvalid,
				Message: invalidCodeMessage("code")})
		}
		if err := q.SetTOTPLastStep(ctx, authdb.SetTOTPLastStepParams{ID: u.ID, TotpLastStep: &step}); err != nil {
			return fmt.Errorf("auth: store totp step: %w", err)
		}
		if codes, err = s.replaceRecoveryCodes(ctx, q, t, u.ID); err != nil {
			return err
		}
		return s.audit(ctx, tx, t, u.ID, meta, audit.Entry{
			Action: ActionRecoveryCodesRegenerate, EntityType: auditEntityUser, EntityID: u.ID,
			After: map[string]any{"recovery_codes": RecoveryCodeCount},
		})
	})
	return codes, err
}

func (s *Service) replaceRecoveryCodes(ctx context.Context, q *authdb.Queries, t tenant.Tenant, userID uuid.UUID) ([]string, error) {
	codes, err := newRecoveryCodes()
	if err != nil {
		return nil, err
	}
	if err := q.DeleteRecoveryCodes(ctx, userID); err != nil {
		return nil, fmt.Errorf("auth: delete recovery codes: %w", err)
	}
	for _, c := range codes {
		if err := q.InsertRecoveryCode(ctx, authdb.InsertRecoveryCodeParams{
			TenantID: t.ID, UserID: userID, CodeHash: hashRecoveryCode(userID, c),
		}); err != nil {
			return nil, fmt.Errorf("auth: insert recovery code: %w", err)
		}
	}
	return codes, nil
}

// Logout ends the session of token, if it still exists.
func (s *Service) Logout(ctx context.Context, t tenant.Tenant, token string, meta RequestMeta) error {
	if token == "" {
		return nil
	}
	return s.inTx(ctx, t, uuid.Nil, func(tx pgx.Tx, q *authdb.Queries) error {
		row, err := q.DeleteSessionByTokenHash(ctx, hashToken(token))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("auth: delete session: %w", err)
		}
		if err := actAs(ctx, tx, t, row.UserID); err != nil {
			return err
		}
		return s.audit(ctx, tx, t, row.UserID, meta, audit.Entry{
			Action: ActionLogout, EntityType: auditEntitySession, EntityID: row.ID,
		})
	})
}

// CompanyName is the name the login page shows: the display name of the
// company profile (company_profiles, S01) or, while there is none, the
// registered tenant name. tenants itself stays read-only.
func (s *Service) CompanyName(ctx context.Context, t tenant.Tenant) (string, error) {
	name := t.Name
	err := s.inTx(ctx, t, uuid.Nil, func(_ pgx.Tx, q *authdb.Queries) error {
		n, err := q.GetCompanyDisplayName(ctx, t.ID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return nil
		case err != nil:
			return fmt.Errorf("auth: load company display name: %w", err)
		}
		name = n
		return nil
	})
	return name, err
}

// Subject loads what authorization needs about the signed-in user: roles,
// user_scopes, the linked employee and its reporting line
// (ManagerResolver).
func (s *Service) Subject(ctx context.Context, t tenant.Tenant, p Principal) (rbac.Subject, error) {
	var sub rbac.Subject
	err := s.inTx(ctx, t, p.UserID, func(tx pgx.Tx, q *authdb.Queries) error {
		u, err := q.GetUser(ctx, p.UserID)
		if err != nil {
			return fmt.Errorf("auth: load user: %w", err)
		}
		sub, err = s.loadSubject(ctx, tx, q, u.ID, u.EmployeeID)
		return err
	})
	return sub, err
}

func (s *Service) loadSubject(ctx context.Context, tx pgx.Tx, q *authdb.Queries, userID uuid.UUID, employeeID *uuid.UUID) (rbac.Subject, error) {
	roles, err := q.ListUserRoleCodes(ctx, userID)
	if err != nil {
		return rbac.Subject{}, fmt.Errorf("auth: load roles: %w", err)
	}
	rows, err := q.ListUserScopes(ctx, userID)
	if err != nil {
		return rbac.Subject{}, fmt.Errorf("auth: load scopes: %w", err)
	}
	scopes := make([]rbac.ScopeRow, 0, len(rows))
	for _, r := range rows {
		scopes = append(scopes, rbac.ScopeRow{Type: rbac.ScopeType(r.ScopeType), ID: r.ScopeID})
	}
	var rep rbac.Reporting
	if employeeID != nil {
		if rep, err = s.managers.Reporting(ctx, tx, *employeeID); err != nil {
			return rbac.Subject{}, fmt.Errorf("auth: reporting line: %w", err)
		}
	}
	return rbac.NewSubject(userID, employeeID, roles, scopes, rep), nil
}

// Me describes the signed-in user for GET /auth/me. Roles, is_manager,
// scope and menu come from the same rbac.Subject that authorization uses.
func (s *Service) Me(ctx context.Context, t tenant.Tenant, p Principal) (httpapi.Me, error) {
	var me httpapi.Me
	err := s.inTx(ctx, t, p.UserID, func(tx pgx.Tx, q *authdb.Queries) error {
		u, err := q.GetUser(ctx, p.UserID)
		if err != nil {
			return fmt.Errorf("auth: load user: %w", err)
		}
		sub, err := s.loadSubject(ctx, tx, q, u.ID, u.EmployeeID)
		if err != nil {
			return err
		}
		me = httpapi.Me{
			User: httpapi.MeUser{
				ID: u.ID, Email: openapi_types.Email(u.Email), EmployeeID: u.EmployeeID,
				TotpEnabled: u.TotpEnabledAt != nil,
			},
			Roles:     make([]httpapi.RoleCode, 0, len(sub.Roles)),
			IsManager: sub.IsManager,
			Scope: httpapi.MeScope{
				All:           sub.Scope.All,
				EntityIds:     nonNilIDs(sub.Scope.EntityIDs),
				BranchIds:     nonNilIDs(sub.Scope.BranchIDs),
				DepartmentIds: nonNilIDs(sub.Scope.DepartmentIDs),
			},
			Menu: sub.Menu(),
		}
		for _, r := range sub.Roles {
			me.Roles = append(me.Roles, httpapi.RoleCode(r))
		}
		return nil
	})
	return me, err
}

func nonNilIDs(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}

// ForgotPassword emails a reset link to an active user with that email.
// Unknown, invited and inactive emails do nothing; the caller answers the
// same in every case. The email is sent in the background so the response
// time does not depend on the outcome either.
func (s *Service) ForgotPassword(ctx context.Context, t tenant.Tenant, email string, meta RequestMeta) error {
	email = strings.ToLower(strings.TrimSpace(email))
	now := s.now()
	var msg *mailer.Message
	err := s.inTx(ctx, t, uuid.Nil, func(tx pgx.Tx, q *authdb.Queries) error {
		u, err := q.GetUserByEmailForUpdate(ctx, email)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("auth: load user: %w", err)
		}
		if u.Status != userStatusActive {
			return nil
		}
		token, hash, err := newSecretToken()
		if err != nil {
			return err
		}
		if err := q.DeleteOpenUserTokens(ctx, authdb.DeleteOpenUserTokensParams{UserID: u.ID, Kind: tokenKindPasswordReset}); err != nil {
			return fmt.Errorf("auth: drop old reset links: %w", err)
		}
		expires := now.Add(PasswordResetTTL)
		if err := q.CreateUserToken(ctx, authdb.CreateUserTokenParams{
			TenantID: t.ID, UserID: u.ID, Kind: tokenKindPasswordReset, TokenHash: hash, ExpiresAt: expires, CreatedAt: now,
		}); err != nil {
			return fmt.Errorf("auth: create reset link: %w", err)
		}
		if err := s.audit(ctx, tx, t, uuid.Nil, meta, audit.Entry{
			Action: ActionPasswordResetRequest, EntityType: auditEntityUser, EntityID: u.ID,
		}); err != nil {
			return err
		}
		msg = new(resetMessage(t, s.baseURL, u.Email, token))
		return nil
	})
	if err != nil {
		return err
	}
	if msg != nil {
		s.sendInBackground(ctx, *msg)
	}
	return nil
}

// ResetURL is the password reset link for token at the tenant's address.
func ResetURL(base *url.URL, slug, token string) string {
	u := tenant.URL(base, slug)
	u.Path = PasswordResetPath
	u.Fragment = "token=" + token
	return u.String()
}

func resetMessage(t tenant.Tenant, base *url.URL, to, token string) mailer.Message {
	link := ResetURL(base, t.Slug, token)
	return mailer.Message{
		To:      to,
		Subject: "Atur ulang password HRIS",
		Link:    link,
		Text: "Kami menerima permintaan untuk mengatur ulang password akun HRIS Anda di " + t.Name + ".\n\n" +
			"Buka tautan berikut dalam 30 menit untuk membuat password baru:\n" + link + "\n\n" +
			"Tautan hanya bisa dipakai sekali. Abaikan email ini bila Anda tidak memintanya; password Anda tidak berubah.\n",
	}
}

func (s *Service) sendInBackground(ctx context.Context, m mailer.Message) {
	ctx = context.WithoutCancel(ctx)
	s.mailWG.Go(func() {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if err := s.mail.Send(ctx, m); err != nil {
			s.log.ErrorContext(ctx, "send email", slog.String("subject", m.Subject), slog.Any("error", err))
		}
	})
}

// ResetPassword sets a new password from a reset or invitation link. The
// link is used up, the lock is cleared, an invited user becomes active, and
// every session of the user ends.
func (s *Service) ResetPassword(ctx context.Context, t tenant.Tenant, token, password string, meta RequestMeta) error {
	now := s.now()
	invalid := httpapi.NewValidationError(httpapi.FieldError{Field: "token", Code: FieldCodeInvalidToken,
		Message: "Tautan sudah kedaluwarsa atau sudah dipakai. Minta tautan baru."})
	return s.inTx(ctx, t, uuid.Nil, func(tx pgx.Tx, q *authdb.Queries) error {
		tok, err := q.GetUserTokenForUpdate(ctx, hashToken(token))
		if errors.Is(err, pgx.ErrNoRows) {
			return invalid
		}
		if err != nil {
			return fmt.Errorf("auth: load link: %w", err)
		}
		if tok.UsedAt != nil || !now.Before(tok.ExpiresAt) {
			return invalid
		}
		u, err := s.lockUser(ctx, q, tok.UserID)
		if err != nil {
			return err
		}
		switch {
		case tok.Kind == tokenKindInvite && u.Status != userStatusInvited,
			tok.Kind == tokenKindPasswordReset && u.Status != userStatusActive:
			return invalid
		}
		if errs := ValidatePassword("password", password, u.Email); len(errs) > 0 {
			return httpapi.NewValidationError(errs...)
		}

		hash, err := HashPassword(password, s.argon2)
		if err != nil {
			return err
		}
		if err := q.SetPassword(ctx, authdb.SetPasswordParams{ID: u.ID, PasswordHash: &hash}); err != nil {
			return fmt.Errorf("auth: set password: %w", err)
		}
		if err := q.MarkUserTokenUsed(ctx, authdb.MarkUserTokenUsedParams{ID: tok.ID, UsedAt: &now}); err != nil {
			return fmt.Errorf("auth: use link: %w", err)
		}
		for _, kind := range []string{tokenKindInvite, tokenKindPasswordReset} {
			if err := q.DeleteOpenUserTokens(ctx, authdb.DeleteOpenUserTokensParams{UserID: u.ID, Kind: kind}); err != nil {
				return fmt.Errorf("auth: drop open links: %w", err)
			}
		}
		ended, err := q.DeleteUserSessions(ctx, u.ID)
		if err != nil {
			return fmt.Errorf("auth: end sessions: %w", err)
		}

		action := ActionPasswordReset
		if tok.Kind == tokenKindInvite {
			action = ActionInviteAccept
		}
		if err := actAs(ctx, tx, t, u.ID); err != nil {
			return err
		}
		return s.audit(ctx, tx, t, u.ID, meta, audit.Entry{
			Action: action, EntityType: auditEntityUser, EntityID: u.ID,
			After: map[string]any{"sessions_ended": ended},
		})
	})
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func utf8RuneStart(b byte) bool { return b&0xC0 != 0x80 }
