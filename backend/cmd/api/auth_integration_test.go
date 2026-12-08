package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/attendance"
	"github.com/mohammadalviyan/hris/backend/internal/auth"
	"github.com/mohammadalviyan/hris/backend/internal/employee"
	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/mailer"
	"github.com/mohammadalviyan/hris/backend/internal/org"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/platform/dbtest"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

// browser drives the router like the SPA: it keeps cookies per name and
// copies hris_csrf into X-CSRF-Token on writes.
type browser struct {
	t       *testing.T
	h       http.Handler
	host    string
	cookies map[string]*http.Cookie
}

func (b *browser) do(method, path string, body any) *httptest.ResponseRecorder {
	b.t.Helper()
	if body == nil {
		return b.doRaw(method, path, "", nil)
	}
	buf, err := json.Marshal(body)
	if err != nil {
		b.t.Fatal(err)
	}
	return b.doRaw(method, path, "application/json", buf)
}

// doRaw sends body with contentType as is (e.g. multipart/form-data).
func (b *browser) doRaw(method, path, contentType string, body []byte) *httptest.ResponseRecorder {
	b.t.Helper()
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req := httptest.NewRequestWithContext(b.t.Context(), method, path, r)
	req.Host = b.host
	req.RemoteAddr = "203.0.113.7:51000"
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if method != http.MethodGet {
		if _, ok := b.cookies[httpapi.CSRFCookieName]; !ok {
			// What the SPA does before its first write.
			raw := make([]byte, 32)
			_, _ = rand.Read(raw)
			b.cookies[httpapi.CSRFCookieName] = &http.Cookie{Name: httpapi.CSRFCookieName, Value: base64.RawURLEncoding.EncodeToString(raw)}
		}
		req.Header.Set(httpapi.CSRFHeaderName, b.cookies[httpapi.CSRFCookieName].Value)
	}
	for _, c := range b.cookies {
		req.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
	}
	rec := httptest.NewRecorder()
	b.h.ServeHTTP(rec, req)
	for _, c := range rec.Result().Cookies() {
		if c.MaxAge < 0 {
			delete(b.cookies, c.Name)
		} else {
			b.cookies[c.Name] = c
		}
	}
	return rec
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, status int, problemType string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, status, rec.Body)
	}
	if problemType == "" {
		return
	}
	var p httpapi.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || p.Type != problemType {
		t.Fatalf("problem type = %q (%v), want %q", p.Type, err, problemType)
	}
}

func TestAuthOverHTTP(t *testing.T) {
	app, owner := dbtest.Open(t)
	master := make([]byte, fieldcrypt.KeySize)
	_, _ = rand.Read(master)
	wrapper, err := fieldcrypt.NewLocalWrapper("test:v1", master)
	if err != nil {
		t.Fatal(err)
	}
	keys := fieldcrypt.NewKeyring(wrapper)
	created, err := tenant.Create(t.Context(), owner, keys, tenant.CreateParams{
		Slug: dbtest.RandomSlug(t), Name: "PT Uji HTTP", AdminEmail: "admin@http.test",
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	ten := created.Tenant

	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	mail := &mailer.Fake{}
	svc := auth.NewService(app, keys, mail, &url.URL{Scheme: "http", Host: "localhost:5173"}, log)
	h, err := newRouter(log, tenant.NewResolver(app), "localhost", auth.NewHandler(svc), org.NewHandler(org.NewService(app, keys)), employee.NewHandler(employee.NewService(app, keys)), attendance.NewHandler(attendance.NewService(app)))
	if err != nil {
		t.Fatal(err)
	}
	newBrowser := func() *browser {
		return &browser{t: t, h: h, host: ten.Slug + ".localhost:5173", cookies: map[string]*http.Cookie{}}
	}

	// An employee account.
	const password = "rahasia karyawan 26"
	hash, err := auth.HashPassword(password, auth.DefaultArgon2Params)
	if err != nil {
		t.Fatal(err)
	}
	var userID uuid.UUID
	err = platform.InTenantTx(t.Context(), app, ten.Session(uuid.Nil), pgx.TxOptions{}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(t.Context(), "INSERT INTO users (tenant_id, email, password_hash, status) VALUES ($1, 'budi@http.test', $2, 'active') RETURNING id",
			ten.ID, hash).Scan(&userID); err != nil {
			return err
		}
		_, err := tx.Exec(t.Context(), "INSERT INTO user_roles (tenant_id, user_id, role_id) SELECT $1, $2, id FROM roles WHERE code = 'employee'", ten.ID, userID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("company name before login", func(t *testing.T) {
		b := newBrowser()
		rec := b.do(http.MethodGet, "/api/v1/auth/tenant", nil)
		wantStatus(t, rec, http.StatusOK, "")
		if !strings.Contains(rec.Body.String(), `"name":"PT Uji HTTP"`) {
			t.Errorf("body = %s", rec.Body)
		}
	})

	t.Run("holiday calendar for every signed-in user", func(t *testing.T) {
		b := newBrowser()
		wantStatus(t, b.do(http.MethodGet, "/api/v1/holidays?year=2026", nil), http.StatusUnauthorized, httpapi.ProblemTypeUnauthorized)
		wantStatus(t, b.do(http.MethodPost, "/api/v1/auth/login", map[string]any{"email": "budi@http.test", "password": password}), http.StatusOK, "")

		rec := b.do(http.MethodGet, "/api/v1/holidays?year=2026", nil)
		wantStatus(t, rec, http.StatusOK, "")
		var cal httpapi.HolidayList
		if err := json.Unmarshal(rec.Body.Bytes(), &cal); err != nil || cal.Year != 2026 || cal.Items == nil {
			t.Fatalf("calendar = %s (%v)", rec.Body, err)
		}
		wantStatus(t, b.do(http.MethodGet, "/api/v1/holidays", nil), http.StatusUnprocessableEntity, httpapi.ProblemTypeValidation)
		// Managing the settings stays with settings.attendance_leave.
		wantStatus(t, b.do(http.MethodGet, "/api/v1/work-schedules", nil), http.StatusForbidden, httpapi.ProblemTypeForbidden)
		wantStatus(t, b.do(http.MethodGet, "/api/v1/company-holidays?year=2026", nil), http.StatusForbidden, httpapi.ProblemTypeForbidden)
	})

	t.Run("login, me, logout", func(t *testing.T) {
		b := newBrowser()
		wantStatus(t, b.do(http.MethodGet, "/api/v1/auth/me", nil), http.StatusUnauthorized, httpapi.ProblemTypeUnauthorized)

		rec := b.do(http.MethodPost, "/api/v1/auth/login", map[string]any{"email": "budi@http.test", "password": password})
		wantStatus(t, rec, http.StatusOK, "")
		if !strings.Contains(rec.Body.String(), `"next":"done"`) {
			t.Fatalf("body = %s", rec.Body)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Error("auth response is cacheable")
		}
		session := b.cookies[httpapi.SessionCookieName]
		if session == nil || !session.HttpOnly || !session.Secure || session.SameSite != http.SameSiteLaxMode || session.Domain != "" || session.Path != "/" {
			t.Fatalf("session cookie = %+v", session)
		}
		if session.MaxAge != 0 || !session.Expires.IsZero() {
			t.Errorf("cookie without remember is persistent: %+v", session)
		}
		if got := b.cookies[httpapi.CSRFCookieName].Value; got != httpapi.SessionCSRFToken(session.Value) {
			t.Errorf("hris_csrf is not bound to the session")
		}

		rec = b.do(http.MethodGet, "/api/v1/auth/me", nil)
		wantStatus(t, rec, http.StatusOK, "")
		var me httpapi.Me
		if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
			t.Fatal(err)
		}
		if me.User.ID != userID || len(me.Roles) != 1 || me.Roles[0] != httpapi.RoleCodeEmployee {
			t.Errorf("me = %+v", me)
		}

		// A write with a stale double-submit token fails CSRF.
		stale := *b.cookies[httpapi.CSRFCookieName]
		b.cookies[httpapi.CSRFCookieName] = &http.Cookie{Name: httpapi.CSRFCookieName, Value: strings.Repeat("A", 43)}
		wantStatus(t, b.do(http.MethodPost, "/api/v1/auth/logout", nil), http.StatusForbidden, httpapi.ProblemTypeCSRF)
		b.cookies[httpapi.CSRFCookieName] = &stale

		wantStatus(t, b.do(http.MethodPost, "/api/v1/auth/logout", nil), http.StatusNoContent, "")
		if _, ok := b.cookies[httpapi.SessionCookieName]; ok {
			t.Error("logout kept the session cookie")
		}
		// The old cookie no longer works even if replayed.
		b.cookies[httpapi.SessionCookieName] = session
		wantStatus(t, b.do(http.MethodGet, "/api/v1/auth/me", nil), http.StatusUnauthorized, httpapi.ProblemTypeUnauthorized)
		// Logout again is fine.
		wantStatus(t, b.do(http.MethodPost, "/api/v1/auth/logout", nil), http.StatusNoContent, "")
	})

	t.Run("remember me makes the cookie persistent", func(t *testing.T) {
		b := newBrowser()
		wantStatus(t, b.do(http.MethodPost, "/api/v1/auth/login", map[string]any{"email": "budi@http.test", "password": password, "remember": true}), http.StatusOK, "")
		c := b.cookies[httpapi.SessionCookieName]
		if c.MaxAge < int((auth.SessionAbsoluteTTL-time.Minute).Seconds()) || c.MaxAge > int(auth.SessionAbsoluteTTL.Seconds()) {
			t.Errorf("Max-Age = %d, want about 7 days", c.MaxAge)
		}
	})

	t.Run("validation and wrong credentials", func(t *testing.T) {
		b := newBrowser()
		wantStatus(t, b.do(http.MethodPost, "/api/v1/auth/login", map[string]any{"email": "bukan-email", "password": "x"}), http.StatusUnprocessableEntity, httpapi.ProblemTypeValidation)
		wantStatus(t, b.do(http.MethodPost, "/api/v1/auth/login", map[string]any{"email": "budi@http.test", "password": "salah salah salah"}), http.StatusUnauthorized, httpapi.ProblemTypeInvalidLogin)
		// Reset the counter for the other subtests.
		wantStatus(t, b.do(http.MethodPost, "/api/v1/auth/login", map[string]any{"email": "budi@http.test", "password": password}), http.StatusOK, "")
	})

	t.Run("pending admin session reaches only 2FA endpoints", func(t *testing.T) {
		b := newBrowser()
		wantStatus(t, b.do(http.MethodPost, "/api/v1/auth/password/reset", map[string]any{"token": created.InviteToken, "password": "rahasia admin 2026"}), http.StatusNoContent, "")
		rec := b.do(http.MethodPost, "/api/v1/auth/login", map[string]any{"email": "admin@http.test", "password": "rahasia admin 2026"})
		wantStatus(t, rec, http.StatusOK, "")
		if !strings.Contains(rec.Body.String(), `"next":"mfa_setup"`) {
			t.Fatalf("body = %s", rec.Body)
		}
		wantStatus(t, b.do(http.MethodGet, "/api/v1/auth/me", nil), http.StatusUnauthorized, httpapi.ProblemTypeMFARequired)
		rec = b.do(http.MethodPost, "/api/v1/auth/2fa/setup", nil)
		wantStatus(t, rec, http.StatusOK, "")
		var setup httpapi.TwoFactorSetup
		if err := json.Unmarshal(rec.Body.Bytes(), &setup); err != nil || setup.Secret == "" {
			t.Fatalf("setup = %s", rec.Body)
		}
		rec = b.do(http.MethodPost, "/api/v1/auth/2fa/enable", map[string]any{"code": "000000"})
		wantStatus(t, rec, http.StatusUnprocessableEntity, httpapi.ProblemTypeValidation)
		wantStatus(t, b.do(http.MethodPost, "/api/v1/auth/2fa/recovery-codes", map[string]any{"code": "000000"}), http.StatusUnauthorized, httpapi.ProblemTypeMFARequired)
	})

	t.Run("organization for an employee", func(t *testing.T) {
		b := newBrowser()
		wantStatus(t, b.do(http.MethodPost, "/api/v1/auth/login", map[string]any{"email": "budi@http.test", "password": password}), http.StatusOK, "")
		// Structure is for admins; Karyawan has the org chart only.
		for _, path := range []string{"/api/v1/entities", "/api/v1/branches", "/api/v1/grades", "/api/v1/tenant"} {
			wantStatus(t, b.do(http.MethodGet, path, nil), http.StatusForbidden, httpapi.ProblemTypeForbidden)
		}
		wantStatus(t, b.do(http.MethodPost, "/api/v1/departments", map[string]any{"name": "X"}), http.StatusForbidden, httpapi.ProblemTypeForbidden)
		// Without a linked employee (HRIS-008) the chart is empty.
		rec := b.do(http.MethodGet, "/api/v1/org-chart", nil)
		wantStatus(t, rec, http.StatusOK, "")
		if strings.TrimSpace(rec.Body.String()) != `{"items":[]}` {
			t.Errorf("org chart = %s", rec.Body)
		}
	})

	t.Run("company display name from the profile", func(t *testing.T) {
		err := platform.InTenantTx(t.Context(), app, ten.Session(uuid.Nil), pgx.TxOptions{}, func(tx pgx.Tx) error {
			_, err := tx.Exec(t.Context(), "INSERT INTO company_profiles (tenant_id, display_name, timezone_default) VALUES ($1, 'Grup Uji', 'Asia/Jakarta')", ten.ID)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		rec := newBrowser().do(http.MethodGet, "/api/v1/auth/tenant", nil)
		wantStatus(t, rec, http.StatusOK, "")
		if !strings.Contains(rec.Body.String(), `"name":"Grup Uji"`) {
			t.Errorf("body = %s", rec.Body)
		}
	})

	t.Run("forgot password answers the same for any email", func(t *testing.T) {
		b := newBrowser()
		known := b.do(http.MethodPost, "/api/v1/auth/password/forgot", map[string]any{"email": "budi@http.test"})
		unknown := b.do(http.MethodPost, "/api/v1/auth/password/forgot", map[string]any{"email": "siapa@http.test"})
		wantStatus(t, known, http.StatusAccepted, "")
		wantStatus(t, unknown, http.StatusAccepted, "")
		if known.Body.String() != unknown.Body.String() {
			t.Errorf("bodies differ: %q vs %q", known.Body, unknown.Body)
		}
		svc.Wait()
		if n := len(mail.To("budi@http.test")); n != 1 {
			t.Errorf("emails to budi = %d, want 1", n)
		}
		if n := len(mail.To("siapa@http.test")); n != 0 {
			t.Errorf("emails to unknown = %d, want 0", n)
		}
	})

	t.Run("lockout answers 423 with locked_until", func(t *testing.T) {
		b := newBrowser()
		var rec *httptest.ResponseRecorder
		for range auth.MaxFailedLogins {
			rec = b.do(http.MethodPost, "/api/v1/auth/login", map[string]any{"email": "budi@http.test", "password": "salah salah salah"})
		}
		wantStatus(t, rec, http.StatusLocked, httpapi.ProblemTypeAccountLocked)
		var p httpapi.AccountLockedProblem
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		if d := time.Until(p.LockedUntil); d < auth.LockDuration-time.Minute || d > auth.LockDuration {
			t.Errorf("locked_until = %v, want about 15 minutes from now", p.LockedUntil)
		}
	})
}
