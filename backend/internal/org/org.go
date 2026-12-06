// Package org is the organization module (HRIS-007, O01 and part of S01):
// the company profile, entities, branches, nested departments, positions,
// grades, minimum-wage regions and the org chart.
//
// Reach follows docs/06-modules.md#rbac (decision #18). Entities and
// branches are structure for admins and are narrowed to the caller's scope
// (rbac.Filter of organization.view or organization.manage): an entity is
// in reach through the entity scope, a branch through the branch scope or
// the entity scope of its entity. Departments, positions and grades are
// tenant-wide reference lists. Grade salary ranges are salary amounts:
// shown and set only through organization.grade_salary.*. The org chart is
// limited by Filter(organization.chart).
//
// Employees arrive in HRIS-008. Until then two interfaces stand in for
// them: ActiveEmployeeCounter (deletes are refused while active employees
// remain) and ChartSource (the people on the org chart). Both default to
// "no employees".
package org

import (
	"context"
	"errors"
	"fmt"
	"net/netip"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/org/orgdb"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

// Audit actions written by this package.
const (
	ActionCompanyProfileUpdate = "company_profile.update"
	ActionEntityCreate         = "entity.create"
	ActionEntityUpdate         = "entity.update"
	ActionEntityReveal         = "entity.reveal"
	ActionBranchCreate         = "branch.create"
	ActionBranchUpdate         = "branch.update"
	ActionBranchDelete         = "branch.delete"
	ActionDepartmentCreate     = "department.create"
	ActionDepartmentUpdate     = "department.update"
	ActionDepartmentDelete     = "department.delete"
	ActionPositionCreate       = "position.create"
	ActionPositionUpdate       = "position.update"
	ActionPositionDelete       = "position.delete"
	ActionGradeCreate          = "grade.create"
	ActionGradeUpdate          = "grade.update"
	ActionGradeDelete          = "grade.delete"
)

// Columns sealed with fieldcrypt (names, not credentials).
//
//nolint:gosec // G101: column names
const (
	fieldEntityNPWP     = "entities.npwp"
	fieldGradeSalaryMin = "grades.salary_min"
	fieldGradeSalaryMax = "grades.salary_max"
)

// MaxDepartmentDepth is the deepest a department may sit (1 = top level).
const MaxDepartmentDepth = 10

// ActiveEmployeeCounter counts the active employees whose active job
// (employee_jobs, HRIS-008) points at a branch, department, position or
// grade. A delete is refused while the count is above zero. It runs inside
// the request's tenant transaction, so RLS applies.
type ActiveEmployeeCounter interface {
	ActiveInBranch(ctx context.Context, tx pgx.Tx, branchID uuid.UUID) (int, error)
	ActiveInDepartment(ctx context.Context, tx pgx.Tx, departmentID uuid.UUID) (int, error)
	ActiveWithPosition(ctx context.Context, tx pgx.Tx, positionID uuid.UUID) (int, error)
	ActiveWithGrade(ctx context.Context, tx pgx.Tx, gradeID uuid.UUID) (int, error)
}

// noEmployees is the counter until HRIS-008: there are no employees yet.
type noEmployees struct{}

func (noEmployees) ActiveInBranch(context.Context, pgx.Tx, uuid.UUID) (int, error)     { return 0, nil }
func (noEmployees) ActiveInDepartment(context.Context, pgx.Tx, uuid.UUID) (int, error) { return 0, nil }
func (noEmployees) ActiveWithPosition(context.Context, pgx.Tx, uuid.UUID) (int, error) { return 0, nil }
func (noEmployees) ActiveWithGrade(context.Context, pgx.Tx, uuid.UUID) (int, error)    { return 0, nil }

// ChartNode is one active employee on the org chart.
type ChartNode struct {
	EmployeeID     uuid.UUID
	FullName       string
	PositionName   *string
	DepartmentName *string
	BranchName     *string
	// ManagerID is the manager_employee_id of the active job.
	ManagerID *uuid.UUID
}

// ChartQuery is what the org chart asks of a ChartSource.
type ChartQuery struct {
	// Filter is the caller's reach, Subject.Filter(rbac.OrganizationChart),
	// never None. Apply it with Filter.SQL over the employee's active job;
	// it already holds the manager relation the auth.ManagerResolver
	// derived (TeamOf, ReportsTo).
	Filter rbac.Filter
	// EntityID and BranchID narrow the chart to the active jobs in that
	// entity or branch (the header picker); nil does not narrow.
	EntityID, BranchID *uuid.UUID
}

// ChartSource lists the active employees on the org chart (HRIS-008
// implements it over employees and employee_jobs). It runs inside the
// request's tenant transaction.
type ChartSource interface {
	ChartNodes(ctx context.Context, tx pgx.Tx, q ChartQuery) ([]ChartNode, error)
}

// noChart is the source until HRIS-008: nobody to show.
type noChart struct{}

func (noChart) ChartNodes(context.Context, pgx.Tx, ChartQuery) ([]ChartNode, error) { return nil, nil }

// Caller is who calls a service method: the tenant of the request, the
// authorized subject (rbac.Authorize loaded it) and the client address for
// the audit log.
type Caller struct {
	Tenant  tenant.Tenant
	Subject rbac.Subject
	IP      netip.Addr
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

// Service holds the organization rules. It is safe for concurrent use.
type Service struct {
	db        platform.TxBeginner
	keys      *fieldcrypt.Keyring
	employees ActiveEmployeeCounter
	chart     ChartSource
}

// Option configures a Service.
type Option func(*Service)

// WithActiveEmployeeCounter sets how active employees are counted before a
// delete (HRIS-008; tests use a fake).
func WithActiveEmployeeCounter(c ActiveEmployeeCounter) Option {
	return func(s *Service) { s.employees = c }
}

// WithChartSource sets where org chart nodes come from (HRIS-008; tests use
// a fake).
func WithChartSource(c ChartSource) Option { return func(s *Service) { s.chart = c } }

// NewService returns the organization service over the hris_app pool db.
// keys seals NPWP and grade salary ranges.
func NewService(db platform.TxBeginner, keys *fieldcrypt.Keyring, opts ...Option) *Service {
	s := &Service{db: db, keys: keys, employees: noEmployees{}, chart: noChart{}}
	for _, o := range opts {
		o(s)
	}
	return s
}

func (s *Service) inTx(ctx context.Context, c Caller, fn func(tx pgx.Tx, q *orgdb.Queries) error) error {
	return platform.InTenantTx(ctx, s.db, c.session(), pgx.TxOptions{}, func(tx pgx.Tx) error {
		return fn(tx, orgdb.New(tx))
	})
}

func (s *Service) cipher(ctx context.Context, tx pgx.Tx, c Caller) (*fieldcrypt.TenantCipher, error) {
	return s.keys.ForTenant(ctx, tx, c.Tenant.ID)
}

func writeAudit(ctx context.Context, tx pgx.Tx, c Caller, e audit.Entry) error {
	e.IP = c.IP
	_, err := audit.Write(ctx, tx, c.session(), e)
	return err
}

// Errors shared by the operations.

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

// isStillReferenced reports a delete refused by a foreign key: rows the
// service did not check for still point at the row.
func isStillReferenced(err error) bool {
	code, _ := pgError(err)
	return code == sqlStateForeignKeyViolation || code == sqlStateRestrictViolation
}

func inUse(what string) error {
	return httpapi.NewConflictError(fmt.Sprintf("%s masih dipakai data lain sehingga tidak bisa dihapus.", what))
}
