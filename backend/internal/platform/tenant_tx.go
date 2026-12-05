package platform

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ErrNoTenant is returned when a tenant transaction is started without a
// tenant id. Without it every RLS policy would match no row, so failing
// early gives a clearer error than empty results.
var ErrNoTenant = errors.New("tenant session: tenant id is required")

// TenantSession says whose data a transaction may touch. TenantID comes
// from the resolved subdomain; UserID is the signed-in user, or uuid.Nil
// for requests and jobs without one.
type TenantSession struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
}

// InTenantTx runs fn inside one transaction whose first statement sets
// app.tenant_id and app.user_id with SET LOCAL semantics. Row Level Security
// policies read those settings, so every query in fn only sees and writes
// rows of s.TenantID. The settings end with the transaction and never leak
// to the next user of the pooled connection.
func InTenantTx(ctx context.Context, db TxBeginner, s TenantSession, opts pgx.TxOptions, fn func(pgx.Tx) error) error {
	if s.TenantID == uuid.Nil {
		return ErrNoTenant
	}
	return InTx(ctx, db, opts, func(tx pgx.Tx) error {
		if err := SetTenantSession(ctx, tx, s); err != nil {
			return err
		}
		return fn(tx)
	})
}

// SetTenantSession sets app.tenant_id and app.user_id for the rest of tx.
// Use InTenantTx instead unless the tenant only becomes known inside the
// transaction (hrisctl creates the tenant row first).
func SetTenantSession(ctx context.Context, tx pgx.Tx, s TenantSession) error {
	if s.TenantID == uuid.Nil {
		return ErrNoTenant
	}
	userID := ""
	if s.UserID != uuid.Nil {
		userID = s.UserID.String()
	}
	// set_config(..., true) is SET LOCAL and, unlike SET, takes parameters.
	if _, err := tx.Exec(ctx,
		"SELECT set_config('app.tenant_id', $1, true), set_config('app.user_id', $2, true)",
		s.TenantID.String(), userID,
	); err != nil {
		return fmt.Errorf("set tenant session: %w", err)
	}
	return nil
}
