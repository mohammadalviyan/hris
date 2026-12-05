// Package dbtest connects integration tests to PostgreSQL.
//
// Tests run as the application role hris_app (TEST_DATABASE_URL), exactly
// like api and worker, so Row Level Security applies to them. Fixtures that
// the application role may not write (tenants) go through the owner role
// (TEST_DATABASE_OWNER_URL), which also applies the migrations once per test
// binary. Tests are skipped when TEST_DATABASE_URL is empty.
package dbtest

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver for goose
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/migrations"
)

var (
	migrateOnce sync.Once
	errMigrate  error
)

// Open returns pools for the application role and the owner role after the
// migrations are applied. Both pools are closed when t ends.
func Open(t testing.TB) (app, owner *pgxpool.Pool) {
	t.Helper()
	appURL := os.Getenv("TEST_DATABASE_URL")
	if appURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ownerURL := os.Getenv("TEST_DATABASE_OWNER_URL")
	if ownerURL == "" {
		t.Fatal("TEST_DATABASE_OWNER_URL is required when TEST_DATABASE_URL is set (see .env.example)")
	}

	migrateOnce.Do(func() { errMigrate = migrate(context.WithoutCancel(t.Context()), ownerURL) })
	if errMigrate != nil {
		t.Fatalf("apply migrations: %v", errMigrate)
	}

	return pool(t, appURL), pool(t, ownerURL)
}

func pool(t testing.TB, url string) *pgxpool.Pool {
	t.Helper()
	p, err := platform.NewPool(t.Context(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(p.Close)
	return p
}

// migrate applies every pending migration. A Postgres advisory lock
// serializes test binaries that start at the same time.
func migrate(ctx context.Context, ownerURL string) error {
	db, err := sql.Open("pgx", ownerURL)
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}
	defer db.Close()

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return fmt.Errorf("session locker: %w", err)
	}
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithSessionLocker(locker))
	if err != nil {
		return fmt.Errorf("goose provider: %w", err)
	}
	if _, err := p.Up(ctx); err != nil {
		return fmt.Errorf("goose up: %w", err)
	}
	return nil
}

// NewTenant inserts an active tenant with a random "test-" slug through the
// owner pool and returns its id and slug. Rows are left in place: audit
// logs cannot be deleted, so tenants with audit entries cannot either.
func NewTenant(t testing.TB, owner *pgxpool.Pool) (uuid.UUID, string) {
	t.Helper()
	slug := RandomSlug(t)
	var id uuid.UUID
	if err := owner.QueryRow(t.Context(),
		"INSERT INTO tenants (slug, name) VALUES ($1, $2) RETURNING id", slug, "Test "+slug,
	).Scan(&id); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	return id, slug
}

// RandomSlug returns a unique tenant slug for a test.
func RandomSlug(t testing.TB) string {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return "test-" + hex.EncodeToString(b)
}
