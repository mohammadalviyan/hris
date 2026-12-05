package audit_test

import (
	"encoding/json"
	"errors"
	"net/netip"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/platform/dbtest"
)

func TestWriteValidates(t *testing.T) {
	tests := []struct {
		name string
		e    audit.Entry
	}{
		{name: "no dot", e: audit.Entry{Action: "create", EntityType: "x"}},
		{name: "upper case", e: audit.Entry{Action: "Tenant.Create", EntityType: "x"}},
		{name: "no entity type", e: audit.Entry{Action: "tenant.create"}},
		{name: "blank entity type", e: audit.Entry{Action: "tenant.create", EntityType: "  "}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Validation fails before the database is touched.
			if _, err := audit.Write(t.Context(), nil, platform.TenantSession{TenantID: uuid.New()}, tc.e); !errors.Is(err, audit.ErrInvalidEntry) {
				t.Errorf("Write() error = %v, want ErrInvalidEntry", err)
			}
		})
	}
}

func TestWritePostgres(t *testing.T) {
	app, owner := dbtest.Open(t)
	tenantID, _ := dbtest.NewTenant(t, owner)
	otherTenant, _ := dbtest.NewTenant(t, owner)
	actor, entity := uuid.New(), uuid.New()
	ctx := t.Context()
	s := platform.TenantSession{TenantID: tenantID, UserID: actor}

	var rec audit.Record
	err := platform.InTenantTx(ctx, app, s, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var err error
		rec, err = audit.Write(ctx, tx, s, audit.Entry{
			Action: "employee.update", EntityType: "employee", EntityID: entity,
			Before: map[string]string{"nik_masked": "3174********0012"}, After: map[string]string{"nik_masked": "3174********0099"},
			IP: netip.MustParseAddr("203.0.113.7"),
		})
		return err
	})
	if err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	var gotActor, gotEntity *uuid.UUID
	var after []byte
	var ip *netip.Addr
	if err := platform.InTenantTx(ctx, app, s, pgx.TxOptions{}, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "SELECT actor_user_id, entity_id, after, ip FROM audit_logs WHERE id = $1", rec.ID).
			Scan(&gotActor, &gotEntity, &after, &ip)
	}); err != nil {
		t.Fatalf("read back: %v", err)
	}
	var afterMap map[string]string
	_ = json.Unmarshal(after, &afterMap)
	if *gotActor != actor || *gotEntity != entity || afterMap["nik_masked"] != "3174********0099" || ip.String() != "203.0.113.7" {
		t.Errorf("stored actor %v entity %v after %s ip %v", gotActor, gotEntity, after, ip)
	}

	// RLS refuses an entry whose tenant or actor differs from the session.
	for name, other := range map[string]platform.TenantSession{
		"other tenant": {TenantID: otherTenant, UserID: actor},
		"other actor":  {TenantID: tenantID, UserID: uuid.New()},
		"no actor":     {TenantID: tenantID},
	} {
		err = platform.InTenantTx(ctx, app, s, pgx.TxOptions{}, func(tx pgx.Tx) error {
			_, err := audit.Write(ctx, tx, other, audit.Entry{Action: "x.y", EntityType: "x"})
			return err
		})
		if err == nil {
			t.Errorf("Write() with %s succeeded, want RLS error", name)
		}
	}
}
