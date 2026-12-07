// Package audit writes the append-only audit log (audit_logs).
//
// Rows can only be inserted and read: the database rejects UPDATE, DELETE
// and TRUNCATE for every role. Write the entry in the same tenant
// transaction as the change it records, so both commit or neither does.
//
// Before and After are stored as JSON and must already be masked: never
// pass plaintext NIK, NPWP, bank account numbers, salaries or secrets.
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/mohammadalviyan/hris/backend/internal/audit/auditdb"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
)

// actionPattern matches dotted lower-case names such as "tenant.create" or
// "employee.salary.reveal"; the database has the same check.
var actionPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

// ErrInvalidEntry is returned for an entry that fails validation.
var ErrInvalidEntry = errors.New("audit: invalid entry")

// Entry is one audit record. The tenant and the actor come from the
// transaction's session, not from the entry.
type Entry struct {
	// Action is a dotted name, e.g. "employee.update".
	Action     string
	EntityType string
	// EntityID is the changed row, or uuid.Nil when there is none.
	EntityID uuid.UUID
	// EmployeeID is the employee the entry is about (its own row or the
	// owner of the changed row), or uuid.Nil. The employee history reads
	// entries by it.
	EmployeeID uuid.UUID
	// Before and After are masked snapshots marshaled to JSON; nil is
	// stored as NULL.
	Before, After any
	// IP is the client address; the zero value is stored as NULL.
	IP netip.Addr
}

// Record is a stored entry.
type Record struct {
	ID uuid.UUID
	At time.Time
}

// Write inserts e for session s: the tenant is s.TenantID and the actor is
// s.UserID (none when uuid.Nil, as for hrisctl and jobs). db must run
// inside the transaction opened for s (platform.InTenantTx); RLS rejects a
// tenant or actor that differs from the transaction's session.
func Write(ctx context.Context, db auditdb.DBTX, s platform.TenantSession, e Entry) (Record, error) {
	if !actionPattern.MatchString(e.Action) {
		return Record{}, fmt.Errorf("%w: action %q is not a dotted lower-case name", ErrInvalidEntry, e.Action)
	}
	if strings.TrimSpace(e.EntityType) == "" {
		return Record{}, fmt.Errorf("%w: entity type is required", ErrInvalidEntry)
	}
	before, err := marshal(e.Before)
	if err != nil {
		return Record{}, fmt.Errorf("audit: marshal before: %w", err)
	}
	after, err := marshal(e.After)
	if err != nil {
		return Record{}, fmt.Errorf("audit: marshal after: %w", err)
	}

	row, err := auditdb.New(db).InsertAuditLog(ctx, auditdb.InsertAuditLogParams{
		TenantID:    s.TenantID,
		ActorUserID: optionalID(s.UserID),
		Action:      e.Action,
		EntityType:  e.EntityType,
		EntityID:    optionalID(e.EntityID),
		EmployeeID:  optionalID(e.EmployeeID),
		Before:      before,
		After:       after,
		Ip:          optionalAddr(e.IP),
	})
	if err != nil {
		return Record{}, fmt.Errorf("audit: insert %s: %w", e.Action, err)
	}
	return Record{ID: row.ID, At: row.At}, nil
}

func marshal(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	return json.Marshal(v)
}

func optionalID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

func optionalAddr(a netip.Addr) *netip.Addr {
	if !a.IsValid() {
		return nil
	}
	return &a
}
