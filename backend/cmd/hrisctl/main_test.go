package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/platform/dbtest"
)

func envFrom(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func masterKey(t *testing.T) string {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b)
}

func TestRun(t *testing.T) {
	createArgs := []string{"tenant", "create", "--slug", "nusantara", "--name", "PT Nusantara Teknologi", "--admin-email", "admin@nusantara.test"}
	tests := []struct {
		name       string
		args       []string
		env        map[string]string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "help", args: []string{"--help"}, wantCode: 0, wantStdout: "tenant create"},
		{name: "no args prints usage", args: nil, wantCode: 2, wantStderr: "Usage:"},
		{name: "unknown command", args: []string{"bogus"}, wantCode: 2, wantStderr: `unknown command "bogus"`},
		{name: "tenant help", args: []string{"tenant", "--help"}, wantCode: 0, wantStdout: "--admin-email"},
		{name: "tenant create help", args: []string{"tenant", "create", "--help"}, wantCode: 0, wantStdout: "-slug"},
		{name: "tenant create missing flags", args: []string{"tenant", "create", "--slug", "nusantara"}, wantCode: 2, wantStderr: "missing required flags --name, --admin-email"},
		{name: "holidays help", args: []string{"holidays", "--help"}, wantCode: 0, wantStdout: "holidays import --file"},
		{name: "holidays import help", args: []string{"holidays", "import", "--help"}, wantCode: 0, wantStdout: "-replace"},
		{name: "holidays import without file", args: []string{"holidays", "import"}, wantCode: 2, wantStderr: "missing required flag --file"},
		{name: "holidays import unknown format", args: []string{"holidays", "import", "--file", "libur.txt"}, wantCode: 2, wantStderr: "--format csv"},
		{
			name: "holidays import without config", args: []string{"holidays", "import", "--file", "../../seed/holidays/2026.csv"},
			env: map[string]string{}, wantCode: 2, wantStderr: "DATABASE_OWNER_URL is required",
		},
		{
			name: "tenant create without config", args: createArgs, env: map[string]string{},
			wantCode: 2, wantStderr: "DATABASE_OWNER_URL is required",
		},
		{
			name: "tenant create bad config", args: createArgs,
			env: map[string]string{
				"DATABASE_OWNER_URL": "postgres://x@localhost/hris", "FIELD_ENCRYPTION_MASTER_KEY": "c2hvcnQ=",
				"TENANT_BASE_URL": "localhost:5173", "EMAIL_ENABLED": "maybe",
			},
			wantCode: 2, wantStderr: "FIELD_ENCRYPTION_MASTER_KEY: fieldcrypt: master key has 5 bytes",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(t.Context(), tc.args, envFrom(tc.env), &stdout, &stderr)
			if code != tc.wantCode {
				t.Errorf("exit code = %d, want %d (stderr: %s)", code, tc.wantCode, stderr.String())
			}
			if !strings.Contains(stdout.String(), tc.wantStdout) {
				t.Errorf("stdout = %q, want it to contain %q", stdout.String(), tc.wantStdout)
			}
			if !strings.Contains(stderr.String(), tc.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tc.wantStderr)
			}
		})
	}
}

func TestLoadConfigReportsEverything(t *testing.T) {
	_, err := loadConfig(envFrom(map[string]string{"TENANT_BASE_URL": "ftp://x", "EMAIL_ENABLED": "maybe"}))
	for _, want := range []string{"DATABASE_OWNER_URL", "FIELD_ENCRYPTION_MASTER_KEY is required", "TENANT_BASE_URL", "EMAIL_ENABLED"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("loadConfig() error = %v, want it to mention %s", err, want)
		}
	}
}

// TestTenantCreateTwice runs the real command against PostgreSQL: the first
// run creates the tenant and prints the invitation link, the second run with
// the same slug is refused with exit code 3 and a clear message.
func TestTenantCreateTwice(t *testing.T) {
	dbtest.Open(t) // skips without a test database; applies migrations
	slug := dbtest.RandomSlug(t)
	env := envFrom(map[string]string{
		"DATABASE_OWNER_URL":          os.Getenv("TEST_DATABASE_OWNER_URL"),
		"FIELD_ENCRYPTION_MASTER_KEY": masterKey(t),
		"TENANT_BASE_URL":             "http://localhost:5173",
	})
	args := []string{"tenant", "create", "--slug", slug, "--name", "PT Uji Dua Kali", "--admin-email", "admin@" + slug + ".test"}

	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), args, env, &stdout, &stderr); code != exitOK {
		t.Fatalf("first run: exit %d, stderr %s", code, stderr.String())
	}
	link := regexp.MustCompile(`http://` + slug + `\.localhost:5173/undangan#token=[A-Za-z0-9_-]{43}`)
	if !link.MatchString(stdout.String()) || !strings.Contains(stdout.String(), "EMAIL_ENABLED is off") {
		t.Errorf("first run stdout = %s, want the invitation link and the email notice", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := run(t.Context(), args, env, &stdout, &stderr); code != exitSlugTaken {
		t.Errorf("second run: exit %d, want %d", code, exitSlugTaken)
	}
	if want := `slug "` + slug + `" is already taken`; !strings.Contains(stderr.String(), want) || stdout.Len() != 0 {
		t.Errorf("second run stderr = %q stdout = %q, want %q and no stdout", stderr.String(), stdout.String(), want)
	}
}

// TestHolidaysImport runs the real command against PostgreSQL with a file
// for a year no seed file uses: a broken file imports nothing (exit 2), a
// good one imports once and changes nothing the second time.
func TestHolidaysImport(t *testing.T) {
	_, owner := dbtest.Open(t) // skips without a test database; applies migrations
	clean := func(ctx context.Context) {
		if _, err := owner.Exec(ctx, "DELETE FROM holidays WHERE date BETWEEN '2093-01-01' AND '2093-12-31'"); err != nil {
			t.Error(err)
		}
	}
	clean(t.Context())
	t.Cleanup(func() { clean(context.Background()) })
	env := envFrom(map[string]string{"DATABASE_OWNER_URL": os.Getenv("TEST_DATABASE_OWNER_URL")})
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	bad := write("bad.csv", "date,name,type,source\n2093-01-01,Tahun baru,libur,SKB uji\n")
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{"holidays", "import", "--file", bad}, env, &stdout, &stderr); code != exitUsage {
		t.Fatalf("bad file: exit %d, stderr %s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "line 2: type") || !strings.Contains(stderr.String(), "Nothing was imported") {
		t.Errorf("bad file stderr = %s", stderr.String())
	}

	good := write("2093.json", `[{"date": "2093-01-01", "name": "Tahun baru", "type": "national", "source": "SKB uji"}]`)
	for i, want := range []string{"1 added, 0 updated, 0 unchanged", "0 added, 0 updated, 1 unchanged"} {
		stdout.Reset()
		stderr.Reset()
		if code := run(t.Context(), []string{"holidays", "import", "--file", good}, env, &stdout, &stderr); code != exitOK {
			t.Fatalf("run %d: exit %d, stderr %s", i+1, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), want) || !strings.Contains(stdout.String(), "for 2093") {
			t.Errorf("run %d stdout = %q, want %q", i+1, stdout.String(), want)
		}
	}
}

// TestUserLinkEmployee links the first Super Admin to an employee with the
// same email, once; a missing employee changes nothing (exit 2).
func TestUserLinkEmployee(t *testing.T) {
	_, owner := dbtest.Open(t) // skips without a test database; applies migrations
	slug := dbtest.RandomSlug(t)
	env := envFrom(map[string]string{
		"DATABASE_OWNER_URL":          os.Getenv("TEST_DATABASE_OWNER_URL"),
		"FIELD_ENCRYPTION_MASTER_KEY": masterKey(t),
	})
	admin := "admin@" + slug + ".test"
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{"tenant", "create", "--slug", slug, "--name", "PT Tautan", "--admin-email", admin}, env, &stdout, &stderr); code != exitOK {
		t.Fatalf("tenant create: exit %d, %s", code, stderr.String())
	}
	link := []string{"user", "link-employee", "--slug", slug, "--email", admin}

	// Another tenant with the same admin email and an employee with that
	// email: hrisctl runs as the owner role, which RLS does not bind, so
	// the command must not find either of them.
	other := dbtest.RandomSlug(t)
	stdout.Reset()
	if code := run(t.Context(), []string{"tenant", "create", "--slug", other, "--name", "PT Lain", "--admin-email", admin}, env, &stdout, &stderr); code != exitOK {
		t.Fatalf("other tenant create: exit %d, %s", code, stderr.String())
	}
	var otherID uuid.UUID
	if err := owner.QueryRow(t.Context(), "SELECT id FROM tenants WHERE slug = $1", other).Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	if err := platform.InTenantTx(t.Context(), owner, platform.TenantSession{TenantID: otherID}, pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), `INSERT INTO employees (tenant_id, employee_number, full_name, nik, nik_bidx, email, join_date)
			VALUES ($1, 'A001', 'Admin Lain', $2, $2, $3, '2020-01-01')`, otherID, []byte(other), admin)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	stderr.Reset()
	if code := run(t.Context(), link, env, &stdout, &stderr); code != exitUsage || !strings.Contains(stderr.String(), "employee not found") {
		t.Fatalf("without employee: exit %d, stderr %s", code, stderr.String())
	}

	var tenantID, empID uuid.UUID
	if err := owner.QueryRow(t.Context(), "SELECT id FROM tenants WHERE slug = $1", slug).Scan(&tenantID); err != nil {
		t.Fatal(err)
	}
	err := platform.InTenantTx(t.Context(), owner, platform.TenantSession{TenantID: tenantID}, pgx.TxOptions{}, func(tx pgx.Tx) error {
		return tx.QueryRow(t.Context(), `INSERT INTO employees (tenant_id, employee_number, full_name, nik, nik_bidx, email, join_date)
			VALUES ($1, 'A001', 'Admin Uji', $2, $2, $3, '2020-01-01') RETURNING id`, tenantID, []byte(slug), admin).Scan(&empID)
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"Linked user", "already linked"} {
		stdout.Reset()
		stderr.Reset()
		if code := run(t.Context(), link, env, &stdout, &stderr); code != exitOK || !strings.Contains(stdout.String(), want) {
			t.Fatalf("run %d: exit %d, stdout %q, stderr %q", i+1, code, stdout.String(), stderr.String())
		}
	}
	var linked uuid.UUID
	var audits int
	err = platform.InTenantTx(t.Context(), owner, platform.TenantSession{TenantID: tenantID}, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(t.Context(), "SELECT employee_id FROM users WHERE tenant_id = $1 AND email = $2", tenantID, admin).Scan(&linked); err != nil {
			return err
		}
		// The owner role is not bound by RLS on every table: filter by tenant.
		return tx.QueryRow(t.Context(), "SELECT count(*) FROM audit_logs WHERE tenant_id = $1 AND action = 'user.link_employee'", tenantID).Scan(&audits)
	})
	if err != nil || linked != empID || audits != 1 {
		t.Errorf("linked = %s (want %s), audit entries = %d, %v", linked, empID, audits, err)
	}
	var otherLinked *uuid.UUID
	if err := owner.QueryRow(t.Context(), "SELECT employee_id FROM users WHERE tenant_id = $1", otherID).Scan(&otherLinked); err != nil || otherLinked != nil {
		t.Errorf("other tenant's user employee_id = %v, %v; want it untouched (NULL)", otherLinked, err)
	}
}
