// Package attendance is the attendance module. HRIS-014 brings its
// settings (S02, part of S03): work schedules, the attendance policy of
// each branch, and the holiday calendar.
//
// Reach follows docs/06-modules.md#rbac. Managing needs
// settings.attendance_leave (Super Admin, HR Admin). Work schedules are a
// tenant-wide reference list, like departments and positions. A policy
// belongs to a branch and follows the branch reach of internal/org: the
// branch scope, or the entity scope of its entity. Company holidays belong
// to one entity (entity scope) or to every entity (Super Admin only).
//
// National holidays and cuti bersama live in the platform table holidays
// (no tenant_id, read-only for hris_app), filled per year by
// `hrisctl holidays import` (ImportHolidays). GET /holidays merges them
// with the company holidays the caller can see and is open to every
// signed-in user.
package attendance

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mohammadalviyan/hris/backend/internal/attendance/attendancedb"
	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/facematch"
	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

// Audit actions written by this package.
const (
	ActionWorkScheduleCreate     = "work_schedule.create"
	ActionWorkScheduleUpdate     = "work_schedule.update"
	ActionWorkScheduleDelete     = "work_schedule.delete"
	ActionAttendancePolicyCreate = "attendance_policy.create"
	ActionAttendancePolicyUpdate = "attendance_policy.update"
	ActionCompanyHolidayCreate   = "company_holiday.create"
	ActionCompanyHolidayDelete   = "company_holiday.delete"
	ActionConsentGrant           = "consent.grant"
	ActionConsentRevoke          = "consent.revoke"
	ActionFaceEnrollmentCreate   = "face_enrollment.create"
	ActionFaceEnrollmentReplace  = "face_enrollment.replace"
	ActionFaceEnrollmentDelete   = "face_enrollment.delete"
)

// Caller is who calls a service method: the tenant of the request, the
// subject (rbac.Authorize loaded it) and the client address for the audit
// log.
type Caller struct {
	Tenant  tenant.Tenant
	Subject rbac.Subject
	IP      netip.Addr
	// UserAgent is recorded with a consent as evidence.
	UserAgent string
}

func (c Caller) session() platform.TenantSession { return c.Tenant.Session(c.Subject.UserID) }

// createdBy is the actor stored in created_by.
func (c Caller) createdBy() *uuid.UUID {
	if c.Subject.UserID == uuid.Nil {
		return nil
	}
	id := c.Subject.UserID
	return &id
}

// Service holds the attendance rules. It is safe for concurrent use.
type Service struct {
	db platform.TxBeginner
	// keys seal face templates; face is the face matching provider. Both
	// are set by WithFaceMatch; without them face enrollment answers 503.
	keys *fieldcrypt.Keyring
	face facematch.Provider
	log  *slog.Logger
}

// Option configures a Service.
type Option func(*Service)

// WithFaceMatch turns face enrollment on with provider p; keys seal the
// templates. A nil p leaves it off.
func WithFaceMatch(keys *fieldcrypt.Keyring, p facematch.Provider) Option {
	return func(s *Service) { s.keys, s.face = keys, p }
}

// WithLogger sets the logger for failures that do not fail the request
// (deleting a vendor's copy of a template).
func WithLogger(l *slog.Logger) Option { return func(s *Service) { s.log = l } }

// NewService returns the attendance service over the hris_app pool db.
func NewService(db platform.TxBeginner, opts ...Option) *Service {
	s := &Service{db: db, log: slog.New(slog.DiscardHandler)}
	for _, o := range opts {
		o(s)
	}
	return s
}

func (s *Service) inTx(ctx context.Context, c Caller, fn func(tx pgx.Tx, q *attendancedb.Queries) error) error {
	return platform.InTenantTx(ctx, s.db, c.session(), pgx.TxOptions{}, func(tx pgx.Tx) error {
		return fn(tx, attendancedb.New(tx))
	})
}

func writeAudit(ctx context.Context, tx pgx.Tx, c Caller, e audit.Entry) error {
	e.IP = c.IP
	_, err := audit.Write(ctx, tx, c.session(), e)
	return err
}

func fieldError(field, code, message string) httpapi.FieldError {
	return httpapi.FieldError{Field: field, Code: code, Message: message}
}

func invalid(fields ...httpapi.FieldError) error { return httpapi.NewValidationError(fields...) }

func required(field string) httpapi.FieldError {
	return fieldError(field, httpapi.FieldCodeRequired, "Wajib diisi.")
}

// isNoRows reports a missing row.
func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// pgError returns the SQLSTATE and constraint of a PostgreSQL error.
func pgError(err error) (code, constraint string) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code, pgErr.ConstraintName
	}
	return "", ""
}

const (
	sqlStateUniqueViolation     = "23505"
	sqlStateForeignKeyViolation = "23503"
	sqlStateRestrictViolation   = "23001"
)

// isStillReferenced reports a delete refused by a foreign key.
func isStillReferenced(err error) bool {
	code, _ := pgError(err)
	return code == sqlStateForeignKeyViolation || code == sqlStateRestrictViolation
}

// nonNil turns a nil slice into an empty one for array parameters.
func nonNil(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}

func wrap(what string, err error) error { return fmt.Errorf("attendance: %s: %w", what, err) }
