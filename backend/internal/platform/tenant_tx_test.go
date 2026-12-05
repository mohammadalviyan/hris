package platform_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/platform/dbtest"
)

func TestInTenantTxRequiresTenant(t *testing.T) {
	called := false
	err := platform.InTenantTx(t.Context(), &fakeBeginner{tx: &fakeTx{}}, platform.TenantSession{}, pgx.TxOptions{},
		func(pgx.Tx) error { called = true; return nil })
	if !errors.Is(err, platform.ErrNoTenant) || called {
		t.Errorf("InTenantTx(no tenant) = %v, fn called = %v; want ErrNoTenant, not called", err, called)
	}
}

// TestInTenantTxPostgres checks the session settings hold inside the
// transaction and are gone after it, on the same pooled connection.
func TestInTenantTxPostgres(t *testing.T) {
	app, _ := dbtest.Open(t)
	ctx := t.Context()
	conn, err := app.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	t.Cleanup(conn.Release)

	s := platform.TenantSession{TenantID: uuid.New(), UserID: uuid.New()}
	var tenantID, userID *uuid.UUID
	if err := platform.InTenantTx(ctx, conn, s, pgx.TxOptions{}, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT app_tenant_id(), app_user_id()").Scan(&tenantID, &userID)
	}); err != nil {
		t.Fatalf("InTenantTx() error = %v", err)
	}
	if tenantID == nil || *tenantID != s.TenantID || userID == nil || *userID != s.UserID {
		t.Errorf("inside tx: tenant = %v, user = %v; want %s, %s", tenantID, userID, s.TenantID, s.UserID)
	}

	// Anonymous session: no user.
	if err := platform.InTenantTx(ctx, conn, platform.TenantSession{TenantID: s.TenantID}, pgx.TxOptions{}, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT app_user_id()").Scan(&userID)
	}); err != nil || userID != nil {
		t.Errorf("anonymous session: user = %v, %v; want NULL", userID, err)
	}

	if err := conn.QueryRow(ctx, "SELECT app_tenant_id(), app_user_id()").Scan(&tenantID, &userID); err != nil {
		t.Fatalf("after tx: %v", err)
	}
	if tenantID != nil || userID != nil {
		t.Errorf("after tx: tenant = %v, user = %v; want both NULL (settings leaked)", tenantID, userID)
	}
}
