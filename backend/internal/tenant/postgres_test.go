package tenant_test

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/platform/dbtest"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

func newKeyring(t *testing.T) *fieldcrypt.Keyring {
	t.Helper()
	master := make([]byte, fieldcrypt.KeySize)
	_, _ = rand.Read(master)
	w, err := fieldcrypt.NewLocalWrapper("local:test", master)
	if err != nil {
		t.Fatal(err)
	}
	return fieldcrypt.NewKeyring(w)
}

func TestResolverPostgres(t *testing.T) {
	app, owner := dbtest.Open(t)
	ctx := t.Context()
	id, slug := dbtest.NewTenant(t, owner)
	suspendedID, suspended := dbtest.NewTenant(t, owner)
	if _, err := owner.Exec(ctx, "UPDATE tenants SET status = 'suspended' WHERE id = $1", suspendedID); err != nil {
		t.Fatal(err)
	}

	r := tenant.NewResolver(app)
	got, err := r.Resolve(ctx, slug)
	if err != nil || got.ID != id || got.Slug != slug || got.Status != tenant.StatusActive || got.TimezoneDefault != "Asia/Jakarta" {
		t.Errorf("Resolve(%q) = %+v, %v", slug, got, err)
	}
	for _, s := range []string{suspended, dbtest.RandomSlug(t)} {
		if _, err := r.Resolve(ctx, s); !errors.Is(err, tenant.ErrNotFound) {
			t.Errorf("Resolve(%q) error = %v, want ErrNotFound", s, err)
		}
	}

	// End to end through the middleware with the real resolver: an unknown
	// subdomain answers 404.
	h := tenant.Middleware(r, "localhost")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	for host, want := range map[string]int{
		slug + ".localhost:5173":                 http.StatusNoContent,
		dbtest.RandomSlug(t) + ".localhost:5173": http.StatusNotFound,
		suspended + ".localhost:5173":            http.StatusNotFound,
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/auth/me", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("GET with Host %s: status %d, want %d", host, rec.Code, want)
		}
	}
}

func TestCreatePostgres(t *testing.T) {
	app, owner := dbtest.Open(t)
	ctx := t.Context()
	keys := newKeyring(t)
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	p := tenant.CreateParams{Slug: dbtest.RandomSlug(t), Name: "  PT Uji Coba  ", AdminEmail: " Admin@Uji.TEST "}

	created, err := tenant.Create(ctx, owner, keys, p, now)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.Tenant.Name != "PT Uji Coba" || created.InviteToken == "" || !created.InviteExpiresAt.Equal(now.Add(tenant.InviteTTL)) {
		t.Errorf("Create() = %+v", created)
	}

	// Second call with the same slug: refused, nothing changed.
	if _, err := tenant.Create(ctx, owner, keys, p, now); !errors.Is(err, tenant.ErrSlugTaken) {
		t.Errorf("second Create() error = %v, want ErrSlugTaken", err)
	}

	// What the app role sees in the new tenant.
	s := created.Tenant.Session(created.AdminUserID)
	err = platform.InTenantTx(ctx, app, s, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var roles, users, keyRows, audits int
		if err := tx.QueryRow(ctx, `SELECT
			(SELECT count(*) FROM roles), (SELECT count(*) FROM users),
			(SELECT count(*) FROM tenant_keys), (SELECT count(*) FROM audit_logs)`).Scan(&roles, &users, &keyRows, &audits); err != nil {
			return err
		}
		if roles != len(tenant.DefaultRoles) || users != 1 || keyRows != 1 || audits != 2 {
			t.Errorf("roles %d users %d keys %d audit %d; want %d 1 1 2", roles, users, keyRows, audits, len(tenant.DefaultRoles))
		}

		var email, status, role string
		var employeeID *string
		if err := tx.QueryRow(ctx, `SELECT u.email, u.status, u.employee_id::text, r.code
			FROM users u JOIN user_roles ur ON ur.user_id = u.id JOIN roles r ON r.id = ur.role_id
			WHERE u.id = $1`, created.AdminUserID).Scan(&email, &status, &employeeID, &role); err != nil {
			return err
		}
		if email != "admin@uji.test" || status != "invited" || employeeID != nil || role != tenant.RoleSuperAdmin {
			t.Errorf("admin = %s %s employee %v role %s", email, status, employeeID, role)
		}

		// Only the hash of the invitation token is stored.
		sum := sha256.Sum256([]byte(created.InviteToken))
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM user_tokens
			WHERE user_id = $1 AND kind = 'invite' AND token_hash = $2 AND used_at IS NULL`,
			created.AdminUserID, sum[:]).Scan(&n); err != nil {
			return err
		}
		if n != 1 {
			t.Errorf("invitation rows with the token hash = %d, want 1", n)
		}
		_, err := keys.ForTenant(ctx, tx, created.Tenant.ID)
		return err
	})
	if err != nil {
		t.Fatalf("check created tenant: %v", err)
	}
}

// TestCreateConcurrentSameSlug races several creates for one slug: exactly
// one wins, the rest get ErrSlugTaken.
func TestCreateConcurrentSameSlug(t *testing.T) {
	_, owner := dbtest.Open(t)
	keys := newKeyring(t)
	p := tenant.CreateParams{Slug: dbtest.RandomSlug(t), Name: "PT Balapan", AdminEmail: "admin@balapan.test"}

	const n = 5
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			_, errs[i] = tenant.Create(t.Context(), owner, keys, p, time.Now())
		})
	}
	wg.Wait()

	won := 0
	for _, err := range errs {
		switch {
		case err == nil:
			won++
		case !errors.Is(err, tenant.ErrSlugTaken):
			t.Errorf("Create() error = %v, want nil or ErrSlugTaken", err)
		}
	}
	if won != 1 {
		t.Errorf("%d creates succeeded, want exactly 1", won)
	}
}

func TestCreateValidates(t *testing.T) {
	tests := []struct {
		name string
		p    tenant.CreateParams
		want error
	}{
		{name: "bad slug", p: tenant.CreateParams{Slug: "PT Maju", Name: "x", AdminEmail: "a@b.test"}, want: tenant.ErrInvalidSlug},
		{name: "reserved slug", p: tenant.CreateParams{Slug: "www", Name: "x", AdminEmail: "a@b.test"}, want: tenant.ErrInvalidSlug},
		{name: "blank name", p: tenant.CreateParams{Slug: "maju", Name: " ", AdminEmail: "a@b.test"}, want: tenant.ErrInvalidInput},
		{name: "bad email", p: tenant.CreateParams{Slug: "maju", Name: "x", AdminEmail: "Admin <a@b.test>"}, want: tenant.ErrInvalidInput},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Validation fails before the database is touched.
			if _, err := tenant.Create(t.Context(), nil, nil, tc.p, time.Now()); !errors.Is(err, tc.want) {
				t.Errorf("Create() error = %v, want %v", err, tc.want)
			}
		})
	}
}
