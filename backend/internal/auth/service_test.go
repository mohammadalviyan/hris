package auth

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
)

const (
	adminPassword    = "rahasia admin 2026"
	employeePassword = "rahasia karyawan 26"
)

func TestLoginEmployee(t *testing.T) {
	f := newFixture(t)
	id := f.createUser("budi@uji.test", employeePassword, RoleEmployee)

	res, err := f.login("  Budi@Uji.TEST ", employeePassword, true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Next != httpapi.AuthNextDone {
		t.Fatalf("next = %s, want done", res.Next)
	}
	if !res.Session.Remember || len(res.Session.Token) != 43 {
		t.Errorf("grant = %+v", res.Session)
	}
	if want := f.clock.Now().Add(SessionAbsoluteTTL); !res.Session.AbsoluteExpiresAt.Equal(want) {
		t.Errorf("absolute expiry = %v, want %v", res.Session.AbsoluteExpiresAt, want)
	}

	p := f.principal(res.Session.Token)
	if p.UserID != id || !p.Complete() || !p.Remember {
		t.Fatalf("principal = %+v", p)
	}

	// Only the token hash is stored.
	f.tx(func(tx pgx.Tx) error {
		var n int
		err := tx.QueryRow(f.ctx(), "SELECT count(*) FROM sessions WHERE user_id = $1 AND token_hash = $2", id, hashToken(res.Session.Token)).Scan(&n)
		if n != 1 {
			t.Errorf("sessions with the token hash = %d, want 1", n)
		}
		return err
	})

	me, err := f.svc.Me(f.ctx(), f.tenant, p)
	if err != nil {
		t.Fatal(err)
	}
	if string(me.User.Email) != "budi@uji.test" || me.User.TotpEnabled || me.IsManager || me.User.EmployeeID != nil || me.User.Name != nil {
		t.Errorf("me.user = %+v, is_manager %v", me.User, me.IsManager)
	}
	if len(me.Roles) != 1 || me.Roles[0] != httpapi.RoleCodeEmployee {
		t.Errorf("roles = %v", me.Roles)
	}
	if me.Scope.All || len(me.Scope.EntityIds)+len(me.Scope.BranchIds)+len(me.Scope.DepartmentIds) != 0 {
		t.Errorf("scope = %+v, want none", me.Scope)
	}
	if got := f.auditActions(id); got[ActionLogin] != 1 {
		t.Errorf("audit = %v, want one %s", got, ActionLogin)
	}
}

func TestMeScopes(t *testing.T) {
	f := newFixture(t)
	id := f.createUser("hr@uji.test", employeePassword, RoleHRAdmin)
	entity, branch := uuid.New(), uuid.New()
	f.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(f.ctx(), `INSERT INTO user_scopes (tenant_id, user_id, scope_type, scope_id)
			VALUES ($1, $2, 'entity', $3), ($1, $2, 'branch', $4)`, f.tenant.ID, id, entity, branch)
		return err
	})
	me, err := f.svc.Me(f.ctx(), f.tenant, Principal{UserID: id})
	if err != nil {
		t.Fatal(err)
	}
	if me.Scope.All || len(me.Scope.EntityIds) != 1 || me.Scope.EntityIds[0] != entity ||
		len(me.Scope.BranchIds) != 1 || me.Scope.BranchIds[0] != branch || len(me.Scope.DepartmentIds) != 0 {
		t.Errorf("scope = %+v", me.Scope)
	}

	f.activateAdmin(adminPassword)
	me, err = f.svc.Me(f.ctx(), f.tenant, Principal{UserID: f.adminID})
	if err != nil {
		t.Fatal(err)
	}
	if !me.Scope.All || len(me.Menu) == 0 || me.Menu[len(me.Menu)-1].Code != httpapi.MenuCodeAuditLog {
		t.Errorf("super admin scope %+v menu %+v", me.Scope, me.Menu)
	}
}

func TestLoginRejectsWithoutSayingWhy(t *testing.T) {
	f := newFixture(t)
	f.createUser("budi@uji.test", employeePassword, RoleEmployee)
	inactive := f.createUser("lama@uji.test", employeePassword, RoleEmployee)
	f.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(f.ctx(), "UPDATE users SET status = 'inactive' WHERE id = $1", inactive)
		return err
	})

	for name, creds := range map[string][2]string{
		"wrong password":            {"budi@uji.test", "bukan password nya"},
		"unknown email":             {"siapa@uji.test", employeePassword},
		"inactive user":             {"lama@uji.test", employeePassword},
		"invited user, no password": {f.adminEmail, adminPassword},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := f.login(creds[0], creds[1], false)
			e := wantProblem(t, err, http.StatusUnauthorized, httpapi.ProblemTypeInvalidLogin)
			if strings.Contains(strings.ToLower(e.Detail+e.Title), "tidak terdaftar") {
				t.Errorf("message reveals the account: %q", e.Detail)
			}
		})
	}
}

func TestLockoutAfterFiveFailures(t *testing.T) {
	f := newFixture(t)
	id := f.createUser("budi@uji.test", employeePassword, RoleEmployee)

	for i := 1; i <= 4; i++ {
		_, err := f.login("budi@uji.test", "salah salah salah", false)
		wantProblem(t, err, http.StatusUnauthorized, httpapi.ProblemTypeInvalidLogin)
	}
	_, err := f.login("budi@uji.test", "salah salah salah", false)
	e := wantProblem(t, err, http.StatusLocked, httpapi.ProblemTypeAccountLocked)
	until := f.clock.Now().Add(LockDuration).UTC().Format(time.RFC3339)
	if e.Extensions["locked_until"] != until {
		t.Errorf("locked_until = %v, want %s", e.Extensions["locked_until"], until)
	}
	if !strings.Contains(e.Detail, "Lupa password") {
		t.Errorf("detail %q does not explain how to unlock", e.Detail)
	}

	// The right password does not help while locked.
	_, err = f.login("budi@uji.test", employeePassword, false)
	wantProblem(t, err, http.StatusLocked, httpapi.ProblemTypeAccountLocked)

	f.clock.Advance(LockDuration - time.Second)
	_, err = f.login("budi@uji.test", employeePassword, false)
	wantProblem(t, err, http.StatusLocked, httpapi.ProblemTypeAccountLocked)

	f.clock.Advance(time.Second)
	f.mustLogin("budi@uji.test", employeePassword)

	got := f.auditActions(id)
	if got[ActionLoginFailed] != 5 || got[ActionAccountLocked] != 1 || got[ActionLogin] != 1 {
		t.Errorf("audit = %v", got)
	}

	// A success resets the counter: four new failures do not lock.
	for range 4 {
		_, err := f.login("budi@uji.test", "salah salah salah", false)
		wantProblem(t, err, http.StatusUnauthorized, httpapi.ProblemTypeInvalidLogin)
	}
	f.mustLogin("budi@uji.test", employeePassword)
}

func TestPasswordResetUnlocksAndEndsSessions(t *testing.T) {
	f := newFixture(t)
	id := f.createUser("budi@uji.test", employeePassword, RoleEmployee)
	s1 := f.mustLogin("budi@uji.test", employeePassword).Session.Token
	s2 := f.mustLogin("budi@uji.test", employeePassword).Session.Token
	for range MaxFailedLogins {
		_, _ = f.login("budi@uji.test", "salah salah salah", false)
	}

	if err := f.svc.ForgotPassword(f.ctx(), f.tenant, "BUDI@uji.test", testMeta); err != nil {
		t.Fatal(err)
	}
	f.svc.Wait()
	msgs := f.mail.To("budi@uji.test")
	if len(msgs) != 1 {
		t.Fatalf("emails = %d, want 1", len(msgs))
	}
	prefix := "http://" + f.tenant.Slug + ".localhost:5173/atur-ulang-password#token="
	if !strings.HasPrefix(msgs[0].Link, prefix) || !strings.Contains(msgs[0].Text, msgs[0].Link) || !strings.Contains(msgs[0].Text, "30 menit") {
		t.Fatalf("email = %+v", msgs[0])
	}
	token := strings.TrimPrefix(msgs[0].Link, prefix)

	// Rules are checked before the link is used up.
	wantFieldError(t, f.svc.ResetPassword(f.ctx(), f.tenant, token, "budi@uji.test", testMeta), "password", FieldCodeSameAsEmail)
	wantFieldError(t, f.svc.ResetPassword(f.ctx(), f.tenant, token, "pendek", testMeta), "password", httpapi.FieldCodeTooShort)

	const newPassword = "password baru yang panjang"
	if err := f.svc.ResetPassword(f.ctx(), f.tenant, token, newPassword, testMeta); err != nil {
		t.Fatal(err)
	}
	for _, tok := range []string{s1, s2} {
		if _, err := f.svc.Authenticate(f.ctx(), f.tenant, tok); !errors.Is(err, ErrNoSession) {
			t.Errorf("session survived the reset: %v", err)
		}
	}
	// Single use.
	wantFieldError(t, f.svc.ResetPassword(f.ctx(), f.tenant, token, "password lain lagi", testMeta), "token", FieldCodeInvalidToken)

	// Unlocked, old password gone.
	_, err := f.login("budi@uji.test", employeePassword, false)
	wantProblem(t, err, http.StatusUnauthorized, httpapi.ProblemTypeInvalidLogin)
	f.mustLogin("budi@uji.test", newPassword)

	got := f.auditActions(id)
	if got[ActionPasswordResetRequest] != 1 || got[ActionPasswordReset] != 1 {
		t.Errorf("audit = %v", got)
	}
}

func TestPasswordResetLinkRules(t *testing.T) {
	f := newFixture(t)
	f.createUser("budi@uji.test", employeePassword, RoleEmployee)
	link := func() string {
		t.Helper()
		before := len(f.mail.To("budi@uji.test"))
		if err := f.svc.ForgotPassword(f.ctx(), f.tenant, "budi@uji.test", testMeta); err != nil {
			t.Fatal(err)
		}
		f.svc.Wait()
		msgs := f.mail.To("budi@uji.test")
		if len(msgs) != before+1 {
			t.Fatalf("emails = %d, want %d", len(msgs), before+1)
		}
		_, token, _ := strings.Cut(msgs[len(msgs)-1].Link, "#token=")
		return token
	}

	t.Run("unknown and invited emails get no mail and the same answer", func(t *testing.T) {
		for _, email := range []string{"siapa@uji.test", f.adminEmail} {
			if err := f.svc.ForgotPassword(f.ctx(), f.tenant, email, testMeta); err != nil {
				t.Errorf("forgot %s: %v", email, err)
			}
		}
		f.svc.Wait()
		if n := len(f.mail.Messages()); n != 0 {
			t.Errorf("emails = %d, want 0", n)
		}
	})

	t.Run("expires after 30 minutes", func(t *testing.T) {
		token := link()
		f.clock.Advance(PasswordResetTTL)
		wantFieldError(t, f.svc.ResetPassword(f.ctx(), f.tenant, token, "password baru panjang", testMeta), "token", FieldCodeInvalidToken)
	})

	t.Run("a new link replaces the old one", func(t *testing.T) {
		old := link()
		fresh := link()
		wantFieldError(t, f.svc.ResetPassword(f.ctx(), f.tenant, old, "password baru panjang", testMeta), "token", FieldCodeInvalidToken)
		if err := f.svc.ResetPassword(f.ctx(), f.tenant, fresh, "password baru panjang", testMeta); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("unknown token", func(t *testing.T) {
		wantFieldError(t, f.svc.ResetPassword(f.ctx(), f.tenant, "tidak-ada-token-seperti-ini", "password baru panjang", testMeta), "token", FieldCodeInvalidToken)
	})
}

func TestAdminTOTPSetupVerifyAndRecoveryCodes(t *testing.T) {
	f := newFixture(t)
	f.activateAdmin(adminPassword)
	if got := f.auditActions(f.adminID); got[ActionInviteAccept] != 1 {
		t.Errorf("audit = %v, want %s", got, ActionInviteAccept)
	}
	// The invitation is used up.
	wantFieldError(t, f.svc.ResetPassword(f.ctx(), f.tenant, f.inviteToken, adminPassword+"x", testMeta), "token", FieldCodeInvalidToken)

	// First login: 2FA must be set up.
	res := f.mustLogin(f.adminEmail, adminPassword)
	if res.Next != httpapi.AuthNextMfaSetup {
		t.Fatalf("next = %s, want mfa_setup", res.Next)
	}
	pending := f.principal(res.Session.Token)
	if pending.Pending != PendingSetup {
		t.Fatalf("principal = %+v", pending)
	}
	if _, err := f.svc.VerifyMFA(f.ctx(), f.tenant, pending, "123456", "", testMeta); err == nil {
		t.Error("verify accepted for a session pending setup")
	}
	if _, err := f.svc.EnableMFA(f.ctx(), f.tenant, pending, "123456", testMeta); err == nil {
		t.Error("enable accepted before setup")
	}

	setup, err := f.svc.SetupMFA(f.ctx(), f.tenant, pending)
	if err != nil {
		t.Fatal(err)
	}
	if len(setup.Secret) != 32 || !strings.HasPrefix(setup.OTPAuthURI, "otpauth://totp/") || !strings.HasPrefix(setup.QRCode, "data:image/png;base64,") {
		t.Fatalf("setup = %+v", setup)
	}
	// The secret is stored encrypted, not as the base32 text.
	f.tx(func(tx pgx.Tx) error {
		var sealed []byte
		err := tx.QueryRow(f.ctx(), "SELECT totp_secret FROM users WHERE id = $1", f.adminID).Scan(&sealed)
		if strings.Contains(string(sealed), setup.Secret) || len(sealed) < 20 {
			t.Error("totp_secret is not ciphertext")
		}
		return err
	})

	wantFieldError(t, func() error {
		_, err := f.svc.EnableMFA(f.ctx(), f.tenant, pending, "000000", testMeta)
		return err
	}(), "code", httpapi.FieldCodeInvalid)

	enabled, err := f.svc.EnableMFA(f.ctx(), f.tenant, pending, f.currentTOTP(f.adminID), testMeta)
	if err != nil {
		t.Fatal(err)
	}
	if len(enabled.RecoveryCodes) != RecoveryCodeCount || enabled.Session == nil {
		t.Fatalf("enable = %+v", enabled)
	}
	if _, err := f.svc.Authenticate(f.ctx(), f.tenant, res.Session.Token); !errors.Is(err, ErrNoSession) {
		t.Error("token from the password step still works after 2FA")
	}
	if p := f.principal(enabled.Session.Token); !p.Complete() {
		t.Fatalf("session after enable = %+v", p)
	}
	if _, err := f.svc.SetupMFA(f.ctx(), f.tenant, f.principal(enabled.Session.Token)); err == nil {
		t.Error("setup accepted while 2FA is active")
	}

	// Next login asks for a code.
	f.clock.Advance(totpPeriod)
	res = f.mustLogin(f.adminEmail, adminPassword)
	if res.Next != httpapi.AuthNextMfaVerify {
		t.Fatalf("next = %s, want mfa_verify", res.Next)
	}
	pending = f.principal(res.Session.Token)
	code := f.currentTOTP(f.adminID)
	grant, err := f.svc.VerifyMFA(f.ctx(), f.tenant, pending, code, "", testMeta)
	if err != nil {
		t.Fatal(err)
	}
	if !f.principal(grant.Token).Complete() {
		t.Fatal("session not complete after verify")
	}

	// The same code cannot be replayed in another login.
	pending = f.principal(f.mustLogin(f.adminEmail, adminPassword).Session.Token)
	_, err = f.svc.VerifyMFA(f.ctx(), f.tenant, pending, code, "", testMeta)
	wantFieldError(t, err, "code", httpapi.FieldCodeInvalid)

	// A recovery code works once, typed loosely.
	recovery := strings.ToUpper(strings.ReplaceAll(enabled.RecoveryCodes[3], "-", " "))
	if _, err := f.svc.VerifyMFA(f.ctx(), f.tenant, pending, "", recovery, testMeta); err != nil {
		t.Fatalf("recovery code: %v", err)
	}
	pending = f.principal(f.mustLogin(f.adminEmail, adminPassword).Session.Token)
	_, err = f.svc.VerifyMFA(f.ctx(), f.tenant, pending, "", recovery, testMeta)
	wantFieldError(t, err, "recovery_code", httpapi.FieldCodeInvalid)

	// Exactly one of code and recovery_code.
	_, err = f.svc.VerifyMFA(f.ctx(), f.tenant, pending, "", "", testMeta)
	wantFieldError(t, err, "code", httpapi.FieldCodeRequired)

	// Regenerate needs a valid current code and replaces every old code.
	full := f.principal(grant.Token)
	_, err = f.svc.RegenerateRecoveryCodes(f.ctx(), f.tenant, full, "000000", testMeta)
	wantFieldError(t, err, "code", httpapi.FieldCodeInvalid)
	f.clock.Advance(totpPeriod)
	fresh, err := f.svc.RegenerateRecoveryCodes(f.ctx(), f.tenant, full, f.currentTOTP(f.adminID), testMeta)
	if err != nil || len(fresh) != RecoveryCodeCount {
		t.Fatalf("regenerate = %v, %v", fresh, err)
	}
	_, err = f.svc.VerifyMFA(f.ctx(), f.tenant, pending, "", enabled.RecoveryCodes[5], testMeta)
	wantFieldError(t, err, "recovery_code", httpapi.FieldCodeInvalid)
	if _, err := f.svc.VerifyMFA(f.ctx(), f.tenant, pending, "", fresh[0], testMeta); err != nil {
		t.Fatalf("new recovery code: %v", err)
	}

	got := f.auditActions(f.adminID)
	for _, a := range []string{ActionMFAEnable, ActionRecoveryCodeUse, ActionRecoveryCodesRegenerate, ActionLogin, ActionMFAFailed} {
		if got[a] == 0 {
			t.Errorf("audit lacks %s: %v", a, got)
		}
	}
}

func TestWrongSecondFactorLocks(t *testing.T) {
	f := newFixture(t)
	f.activateAdmin(adminPassword)
	pending := f.principal(f.mustLogin(f.adminEmail, adminPassword).Session.Token)
	if _, err := f.svc.SetupMFA(f.ctx(), f.tenant, pending); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.EnableMFA(f.ctx(), f.tenant, pending, f.currentTOTP(f.adminID), testMeta); err != nil {
		t.Fatal(err)
	}

	f.clock.Advance(totpPeriod)
	res := f.mustLogin(f.adminEmail, adminPassword)
	pending = f.principal(res.Session.Token)
	for range MaxFailedLogins - 1 {
		_, err := f.svc.VerifyMFA(f.ctx(), f.tenant, pending, "000000", "", testMeta)
		wantFieldError(t, err, "code", httpapi.FieldCodeInvalid)
	}
	_, err := f.svc.VerifyMFA(f.ctx(), f.tenant, pending, "000000", "", testMeta)
	wantProblem(t, err, http.StatusLocked, httpapi.ProblemTypeAccountLocked)
	if _, err := f.svc.Authenticate(f.ctx(), f.tenant, res.Session.Token); !errors.Is(err, ErrNoSession) {
		t.Error("pending session survived the lock")
	}
	_, err = f.login(f.adminEmail, adminPassword, false)
	wantProblem(t, err, http.StatusLocked, httpapi.ProblemTypeAccountLocked)
}

func TestSessionLifetimes(t *testing.T) {
	f := newFixture(t)
	f.createUser("budi@uji.test", employeePassword, RoleEmployee)
	// Before the clock moves past the invitation's 7 days.
	f.activateAdmin(adminPassword)

	t.Run("idle 8 hours", func(t *testing.T) {
		token := f.mustLogin("budi@uji.test", employeePassword).Session.Token
		f.clock.Advance(SessionIdleTTL - time.Second)
		f.principal(token) // activity extends the idle window
		f.clock.Advance(SessionIdleTTL - time.Second)
		f.principal(token)
		f.clock.Advance(SessionIdleTTL)
		if _, err := f.svc.Authenticate(f.ctx(), f.tenant, token); !errors.Is(err, ErrNoSession) {
			t.Errorf("idle session still valid: %v", err)
		}
		// Expired sessions are deleted.
		f.tx(func(tx pgx.Tx) error {
			var n int
			err := tx.QueryRow(f.ctx(), "SELECT count(*) FROM sessions WHERE token_hash = $1", hashToken(token)).Scan(&n)
			if n != 0 {
				t.Error("expired session row kept")
			}
			return err
		})
	})

	t.Run("absolute 7 days despite activity", func(t *testing.T) {
		token := f.mustLogin("budi@uji.test", employeePassword).Session.Token
		for elapsed := time.Duration(0); elapsed+7*time.Hour < SessionAbsoluteTTL; elapsed += 7 * time.Hour {
			f.clock.Advance(7 * time.Hour)
			f.principal(token)
		}
		f.clock.Advance(7 * time.Hour)
		if _, err := f.svc.Authenticate(f.ctx(), f.tenant, token); !errors.Is(err, ErrNoSession) {
			t.Errorf("session older than 7 days still valid: %v", err)
		}
	})

	t.Run("remember only marks the cookie persistent", func(t *testing.T) {
		a, _ := f.login("budi@uji.test", employeePassword, true)
		b, _ := f.login("budi@uji.test", employeePassword, false)
		if !a.Session.AbsoluteExpiresAt.Equal(b.Session.AbsoluteExpiresAt) || !a.Session.Remember || b.Session.Remember {
			t.Errorf("remember changed the lifetime: %+v vs %+v", a.Session, b.Session)
		}
		f.clock.Advance(SessionIdleTTL)
		for _, g := range []SessionGrant{a.Session, b.Session} {
			if _, err := f.svc.Authenticate(f.ctx(), f.tenant, g.Token); !errors.Is(err, ErrNoSession) {
				t.Errorf("remember=%v session outlived the idle limit", g.Remember)
			}
		}
	})

	t.Run("pending 2FA ends after 15 minutes", func(t *testing.T) {
		token := f.mustLogin(f.adminEmail, adminPassword).Session.Token
		f.clock.Advance(PendingMFATTL - time.Minute)
		f.principal(token) // no extension for pending sessions
		f.clock.Advance(time.Minute)
		if _, err := f.svc.Authenticate(f.ctx(), f.tenant, token); !errors.Is(err, ErrNoSession) {
			t.Errorf("pending session still valid: %v", err)
		}
	})

	t.Run("logout deletes the session", func(t *testing.T) {
		token := f.mustLogin("budi@uji.test", employeePassword).Session.Token
		p := f.principal(token)
		if err := f.svc.Logout(f.ctx(), f.tenant, token, testMeta); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.Authenticate(f.ctx(), f.tenant, token); !errors.Is(err, ErrNoSession) {
			t.Error("session survived logout")
		}
		if err := f.svc.Logout(f.ctx(), f.tenant, token, testMeta); err != nil {
			t.Errorf("second logout: %v", err)
		}
		if got := f.auditActions(p.SessionID); got[ActionLogout] != 1 {
			t.Errorf("audit = %v", got)
		}
	})

	t.Run("login ends the browser's previous session", func(t *testing.T) {
		old := f.mustLogin("budi@uji.test", employeePassword).Session.Token
		if _, err := f.svc.Login(f.ctx(), f.tenant, LoginInput{Email: "budi@uji.test", Password: employeePassword, PreviousToken: old}, testMeta); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.Authenticate(f.ctx(), f.tenant, old); !errors.Is(err, ErrNoSession) {
			t.Error("previous session kept")
		}
	})
}

// TestTenantIsolation checks that sessions, recovery codes, reset links and
// users of one tenant are invisible from another tenant's subdomain.
func TestTenantIsolation(t *testing.T) {
	a := newFixture(t)
	b := newFixtureOn(t, a.app, a.owner, a.keys)
	b.mail, b.svc = a.mail, NewService(a.app, a.keys, a.mail, a.base, a.svc.log, WithClock(a.clock.Now), WithArgon2Params(fastArgon2))

	userA := a.createUser("budi@uji.test", employeePassword, RoleEmployee)
	b.createUser("budi@uji.test", "password tenant b 123", RoleEmployee)
	tokenA := a.mustLogin("budi@uji.test", employeePassword).Session.Token

	// Same email, other tenant: tenant A's password does not work in B.
	_, err := b.login("budi@uji.test", employeePassword, false)
	wantProblem(t, err, http.StatusUnauthorized, httpapi.ProblemTypeInvalidLogin)

	// Tenant A's session token means nothing on B's subdomain.
	if _, err := b.svc.Authenticate(b.ctx(), b.tenant, tokenA); !errors.Is(err, ErrNoSession) {
		t.Errorf("tenant A session accepted by tenant B: %v", err)
	}

	// Tenant A's reset link does not work on B.
	if err := a.svc.ForgotPassword(a.ctx(), a.tenant, "budi@uji.test", testMeta); err != nil {
		t.Fatal(err)
	}
	a.svc.Wait()
	_, resetA, _ := strings.Cut(a.mail.To("budi@uji.test")[0].Link, "#token=")
	wantFieldError(t, b.svc.ResetPassword(b.ctx(), b.tenant, resetA, "password baru panjang", testMeta), "token", FieldCodeInvalidToken)

	// Tenant A's admin with recovery codes.
	a.activateAdmin(adminPassword)
	pending := a.principal(a.mustLogin(a.adminEmail, adminPassword).Session.Token)
	if _, err := a.svc.SetupMFA(a.ctx(), a.tenant, pending); err != nil {
		t.Fatal(err)
	}
	if _, err := a.svc.EnableMFA(a.ctx(), a.tenant, pending, a.currentTOTP(a.adminID), testMeta); err != nil {
		t.Fatal(err)
	}

	// Seen from B's tenant session as hris_app, A's auth rows do not exist.
	err = platform.InTenantTx(b.ctx(), b.app, b.tenant.Session(uuid.Nil), pgx.TxOptions{}, func(tx pgx.Tx) error {
		for _, q := range []string{
			"SELECT count(*) FROM sessions WHERE user_id = $1",
			"SELECT count(*) FROM user_tokens WHERE user_id = $1",
			"SELECT count(*) FROM user_recovery_codes WHERE user_id = $1",
			"SELECT count(*) FROM users WHERE id = $1",
		} {
			for _, id := range []uuid.UUID{userA, a.adminID} {
				var n int
				if err := tx.QueryRow(b.ctx(), q, id).Scan(&n); err != nil {
					return err
				}
				if n != 0 {
					t.Errorf("%s for tenant A user: %d rows visible from tenant B", q, n)
				}
			}
		}
		// Writing a session for A's user from B's session is refused. The
		// savepoint keeps the transaction usable after the error.
		sp, err := tx.Begin(b.ctx())
		if err != nil {
			return err
		}
		_, err = sp.Exec(b.ctx(), `INSERT INTO sessions (tenant_id, user_id, token_hash, idle_expires_at, absolute_expires_at)
			VALUES ($1, $2, $3, now(), now())`, a.tenant.ID, userA, hashToken("x"))
		if err == nil {
			t.Error("tenant B inserted a session into tenant A")
		}
		return sp.Rollback(b.ctx())
	})
	if err != nil {
		t.Fatal(err)
	}
}
