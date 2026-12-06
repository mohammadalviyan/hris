package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/mailer"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/platform/dbtest"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

// fakeClock is a settable clock shared by a fixture's service.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// fixture is one freshly provisioned tenant (through tenant.Create, the
// hrisctl path) with an auth service over the hris_app pool.
type fixture struct {
	t      *testing.T
	app    *pgxpool.Pool
	owner  *pgxpool.Pool
	keys   *fieldcrypt.Keyring
	tenant tenant.Tenant
	clock  *fakeClock
	mail   *mailer.Fake
	svc    *Service
	base   *url.URL

	adminID     uuid.UUID
	adminEmail  string
	inviteToken string
}

var testMeta = RequestMeta{UserAgent: "go-test"}

func newKeyring(t *testing.T) *fieldcrypt.Keyring {
	t.Helper()
	master := make([]byte, fieldcrypt.KeySize)
	if _, err := rand.Read(master); err != nil {
		t.Fatal(err)
	}
	w, err := fieldcrypt.NewLocalWrapper("test:v1", master)
	if err != nil {
		t.Fatal(err)
	}
	return fieldcrypt.NewKeyring(w)
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	app, owner := dbtest.Open(t)
	return newFixtureOn(t, app, owner, newKeyring(t))
}

func newFixtureOn(t *testing.T, app, owner *pgxpool.Pool, keys *fieldcrypt.Keyring) *fixture {
	t.Helper()
	slug := dbtest.RandomSlug(t)
	created, err := tenant.Create(t.Context(), owner, keys, tenant.CreateParams{
		Slug: slug, Name: "PT Uji " + slug, AdminEmail: "admin@" + slug + ".test",
	}, time.Now())
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	f := &fixture{
		t: t, app: app, owner: owner, keys: keys, tenant: created.Tenant,
		clock: &fakeClock{now: time.Now().Truncate(time.Second)},
		mail:  &mailer.Fake{},
		base:  &url.URL{Scheme: "http", Host: "localhost:5173"},

		adminID: created.AdminUserID, adminEmail: created.AdminEmail, inviteToken: created.InviteToken,
	}
	f.svc = NewService(app, keys, f.mail, f.base, slog.New(slog.NewTextHandler(io.Discard, nil)),
		WithClock(f.clock.Now), WithArgon2Params(fastArgon2))
	return f
}

func (f *fixture) ctx() context.Context { return f.t.Context() }

// tx runs fn as hris_app in the fixture tenant.
func (f *fixture) tx(fn func(pgx.Tx) error) {
	f.t.Helper()
	if err := platform.InTenantTx(f.ctx(), f.app, f.tenant.Session(uuid.Nil), pgx.TxOptions{}, fn); err != nil {
		f.t.Fatal(err)
	}
}

// createUser inserts an active user with password and roles.
func (f *fixture) createUser(email, password string, roles ...string) uuid.UUID {
	f.t.Helper()
	hash, err := HashPassword(password, fastArgon2)
	if err != nil {
		f.t.Fatal(err)
	}
	var id uuid.UUID
	f.tx(func(tx pgx.Tx) error {
		if err := tx.QueryRow(f.ctx(),
			"INSERT INTO users (tenant_id, email, password_hash, status) VALUES ($1, $2, $3, 'active') RETURNING id",
			f.tenant.ID, email, hash).Scan(&id); err != nil {
			return err
		}
		for _, r := range roles {
			if _, err := tx.Exec(f.ctx(), `INSERT INTO user_roles (tenant_id, user_id, role_id)
				SELECT $1, $2, id FROM roles WHERE code = $3`, f.tenant.ID, id, r); err != nil {
				return err
			}
		}
		return nil
	})
	return id
}

// activateAdmin accepts the Super Admin invitation with password.
func (f *fixture) activateAdmin(password string) {
	f.t.Helper()
	if err := f.svc.ResetPassword(f.ctx(), f.tenant, f.inviteToken, password, testMeta); err != nil {
		f.t.Fatalf("accept invitation: %v", err)
	}
}

func (f *fixture) login(email, password string, remember bool) (LoginResult, error) {
	return f.svc.Login(f.ctx(), f.tenant, LoginInput{Email: email, Password: password, Remember: remember}, testMeta)
}

func (f *fixture) mustLogin(email, password string) LoginResult {
	f.t.Helper()
	res, err := f.login(email, password, false)
	if err != nil {
		f.t.Fatalf("login %s: %v", email, err)
	}
	return res
}

func (f *fixture) principal(token string) Principal {
	f.t.Helper()
	p, err := f.svc.Authenticate(f.ctx(), f.tenant, token)
	if err != nil {
		f.t.Fatalf("authenticate: %v", err)
	}
	return p
}

// auditActions returns the audit actions recorded for entityID.
func (f *fixture) auditActions(entityID uuid.UUID) map[string]int {
	f.t.Helper()
	out := map[string]int{}
	f.tx(func(tx pgx.Tx) error {
		rows, err := tx.Query(f.ctx(), "SELECT action FROM audit_logs WHERE entity_id = $1", entityID)
		if err != nil {
			return err
		}
		actions, err := pgx.CollectRows(rows, pgx.RowTo[string])
		for _, a := range actions {
			out[a]++
		}
		return err
	})
	return out
}

// currentTOTP computes the code the user's authenticator would show,
// opening the stored secret like the service does.
func (f *fixture) currentTOTP(userID uuid.UUID) string {
	f.t.Helper()
	var code string
	f.tx(func(tx pgx.Tx) error {
		var sealed []byte
		if err := tx.QueryRow(f.ctx(), "SELECT totp_secret FROM users WHERE id = $1", userID).Scan(&sealed); err != nil {
			return err
		}
		secret, err := f.svc.openTOTPSecret(f.ctx(), tx, f.tenant, sealed)
		if err != nil {
			return err
		}
		code = totpCode(secret, totpStep(f.clock.Now()))
		return nil
	})
	return code
}

// wantProblem fails unless err is an *httpapi.Error with status and type,
// and returns a copy of it.
func wantProblem(t *testing.T, err error, status int, typ string) httpapi.Error {
	t.Helper()
	var e *httpapi.Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want problem %d %s", err, status, typ)
	}
	if e.Status != status || e.Type != typ {
		t.Fatalf("problem = %d %s (%s), want %d %s", e.Status, e.Type, e.Detail, status, typ)
	}
	return *e
}

// wantFieldError fails unless err is a 422 with code on field.
func wantFieldError(t *testing.T, err error, field, code string) {
	t.Helper()
	e := wantProblem(t, err, 422, httpapi.ProblemTypeValidation)
	for _, fe := range e.Fields {
		if fe.Field == field && fe.Code == code {
			return
		}
	}
	t.Fatalf("field errors = %+v, want %s on %s", e.Fields, code, field)
}
