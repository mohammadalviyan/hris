// Package employee is the employee module (HRIS-008, K01-K03): the
// employee record, effective-dated jobs, contracts, family, tax profile,
// BPJS, bank accounts, documents and effective-dated salaries.
//
// Reach follows docs/06-modules.md#rbac. Every read and write of one
// employee loads where the employee sits today (the job in force,
// employee_current_jobs) and checks it with Subject.Filter of the
// operation's permission; the list applies the same filter in SQL. Super
// Admin reaches all, HR Admin and Payroll Admin their user_scopes, Atasan
// the direct team. An employee outside reach is 404, not 403.
//
// Sensitive values (NIK, NPWP, bank account numbers, salaries) are sealed
// with fieldcrypt and masked in responses. Only Super Admin and HR Admin
// reveal identity values and see personal documents (decision #19); only
// Super Admin and Payroll Admin read and write salaries (decision #11).
// Every reveal and document download is written to the audit log.
//
// The package also answers the hooks other modules left for it: the
// reporting line for auth (Directory.Reporting), active employee counts
// and org chart nodes for org (Directory.Active*, Directory.ChartNodes).
package employee

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/employee/employeedb"
	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
	"github.com/mohammadalviyan/hris/backend/internal/storage"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

// Audit actions written by this package. Snapshots never carry NIK, NPWP,
// bank account numbers or salary amounts in clear.
const (
	ActionCreate             = "employee.create"
	ActionUpdate             = "employee.update"
	ActionReveal             = "employee.reveal"
	ActionJobCreate          = "employee.job.create"
	ActionContractCreate     = "employee.contract.create"
	ActionContractDownload   = "employee.contract.download"
	ActionFamilyReplace      = "employee.family.replace"
	ActionTaxProfileSet      = "employee.tax_profile.set"
	ActionBpjsSet            = "employee.bpjs.set"
	ActionBankAccountCreate  = "employee.bank_account.create"
	ActionBankAccountUpdate  = "employee.bank_account.update"
	ActionBankAccountDelete  = "employee.bank_account.delete"
	ActionDocumentCreate     = "employee.document.create"
	ActionDocumentDelete     = "employee.document.delete"
	ActionDocumentDownload   = "employee.document.download"
	ActionSalaryCreate       = "employee.salary.create"
	auditEntityEmployee      = "employee"
	auditEntityContract      = "employment_contract"
	auditEntityBankAccount   = "employee_bank_account"
	auditEntityDocument      = "employee_document"
	auditEntitySalary        = "salary_assignment"
	auditEntityJob           = "employee_job"
	auditEntityTaxProfile    = "employee_tax_profile"
	auditEntityBpjs          = "employee_bpjs"
	auditEntityFamilyMembers = "employee_family"
)

// Columns sealed with fieldcrypt (names, not credentials).
//
//nolint:gosec // G101: column names
const (
	fieldNIK           = "employees.nik"
	fieldNPWP          = "employee_tax_profiles.npwp"
	fieldAccountNumber = "employee_bank_accounts.account_number"
	fieldBaseSalary    = "salary_assignments.base_salary"
)

// Lifetimes of presigned URLs.
const (
	uploadTTL   = 15 * time.Minute
	downloadTTL = 5 * time.Minute
	photoTTL    = 15 * time.Minute
	// uploadClaimWindow is how long after the upload URL was issued its
	// object may still be attached.
	uploadClaimWindow = 24 * time.Hour
)

// Storage is the object storage the module signs URLs for
// (*storage.Client).
type Storage interface {
	PresignPut(key, contentType string, size int64, ttl time.Duration) (string, map[string]string, time.Time, error)
	PresignGet(key, fileName string, ttl time.Duration) (string, time.Time, error)
	Stat(ctx context.Context, key string) (storage.ObjectInfo, error)
}

// Caller is who calls a service method: the tenant of the request, the
// authorized subject and the client address for the audit log.
type Caller struct {
	Tenant  tenant.Tenant
	Subject rbac.Subject
	IP      netip.Addr
}

func (c Caller) session() platform.TenantSession { return c.Tenant.Session(c.Subject.UserID) }

func (c Caller) createdBy() *uuid.UUID {
	if c.Subject.UserID == uuid.Nil {
		return nil
	}
	id := c.Subject.UserID
	return &id
}

// Service holds the employee rules. It is safe for concurrent use.
type Service struct {
	db    platform.TxBeginner
	keys  *fieldcrypt.Keyring
	store Storage
	now   func() time.Time
	log   *slog.Logger

	// bg tracks background import commits (Wait).
	bg sync.WaitGroup
	// importLease is how long a commit run holds an import without
	// renewing; a commit call after that takes the commit over.
	importLease time.Duration
	// beforeImportRow, when set (tests), runs before each row of a commit;
	// an error stops the run as if the process had died.
	beforeImportRow func(line int32) error
	// face answers the face_not_enrolled warning; nil leaves it out.
	face FaceStatusSource
}

// FaceStatusSource is what the employee module asks the attendance module
// about face enrollment (attendance.FaceDirectory), inside the caller's
// tenant transaction. It only ever answers a yes or no, never the
// template.
type FaceStatusSource interface {
	// FaceMissing reports whether an employee working at branchID should
	// enroll a face (the branch policy requires one, or has none yet) and
	// has no template under an active consent.
	FaceMissing(ctx context.Context, tx pgx.Tx, employeeID uuid.UUID, branchID *uuid.UUID) (bool, error)
}

// WithFaceStatus sets the source of the face_not_enrolled warning.
func WithFaceStatus(f FaceStatusSource) Option { return func(svc *Service) { svc.face = f } }

// Option configures a Service.
type Option func(*Service)

// WithStorage sets the object storage for uploads, documents and photos.
// Without it those operations fail and photo_url is null.
func WithStorage(s Storage) Option { return func(svc *Service) { svc.store = s } }

// WithLogger sets the logger of background work (import commits).
func WithLogger(l *slog.Logger) Option { return func(svc *Service) { svc.log = l } }

// NewService returns the employee service over the hris_app pool db.
func NewService(db platform.TxBeginner, keys *fieldcrypt.Keyring, opts ...Option) *Service {
	s := &Service{db: db, keys: keys, now: time.Now, log: slog.Default(), importLease: defaultImportLease}
	for _, o := range opts {
		o(s)
	}
	return s
}

// txn is one tenant transaction with what most operations need.
type txn struct {
	tx     pgx.Tx
	q      *employeedb.Queries
	cipher *fieldcrypt.TenantCipher
	// today is the date in WIB at the start of the transaction, the same
	// day the *_current views use.
	today time.Time
}

func (s *Service) inTx(ctx context.Context, c Caller, fn func(t *txn) error) error {
	return platform.InTenantTx(ctx, s.db, c.session(), pgx.TxOptions{}, func(tx pgx.Tx) error {
		q := employeedb.New(tx)
		cipher, err := s.keys.ForTenant(ctx, tx, c.Tenant.ID)
		if err != nil {
			return fmt.Errorf("employee: tenant key: %w", err)
		}
		today, err := q.Today(ctx)
		if err != nil {
			return fmt.Errorf("employee: today: %w", err)
		}
		return fn(&txn{tx: tx, q: q, cipher: cipher, today: today})
	})
}

// writeAudit records e about employee employeeID, so the entry shows in
// the employee's history (audit_logs.employee_id).
func writeAudit(ctx context.Context, t *txn, c Caller, employeeID uuid.UUID, e audit.Entry) error {
	e.IP = c.IP
	e.EmployeeID = employeeID
	_, err := audit.Write(ctx, t.tx, c.session(), e)
	return err
}

// reach loads where the employee sits today and checks it against the
// caller's filter for p. Outside reach or missing is 404.
func (s *Service) reach(ctx context.Context, t *txn, c Caller, p rbac.Permission, id uuid.UUID) (employeedb.EmployeePlacementRow, error) {
	pl, err := t.q.EmployeePlacement(ctx, id)
	if isNoRows(err) {
		return pl, errNotFound
	}
	if err != nil {
		return pl, fmt.Errorf("employee: placement: %w", err)
	}
	if !c.Subject.Filter(p).Allows(placementRow(pl)) {
		return pl, errNotFound
	}
	return pl, nil
}

func placementRow(pl employeedb.EmployeePlacementRow) rbac.Row {
	return rbac.Row{
		EmployeeID:        pl.ID,
		EntityID:          deref(pl.EntityID),
		BranchID:          deref(pl.BranchID),
		DepartmentID:      deref(pl.DepartmentID),
		ManagerEmployeeID: pl.ManagerEmployeeID,
	}
}

// allows reports whether the caller holds p and reaches the employee.
func allows(c Caller, p rbac.Permission, pl employeedb.EmployeePlacementRow) bool {
	return c.Subject.Can(p) && c.Subject.Filter(p).Allows(placementRow(pl))
}

func deref(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}

// Errors shared by the operations.

var (
	errNotFound = httpapi.NewNotFoundError("Karyawan tidak ditemukan.")
	// errNoStorage answers file operations when no object storage is
	// configured.
	errNoStorage = &httpapi.Error{
		Status: http.StatusServiceUnavailable,
		Type:   httpapi.ProblemTypeInternal,
		Title:  "Penyimpanan file belum tersedia",
		Detail: "Penyimpanan file belum dikonfigurasi. Hubungi admin sistem.",
		Err:    storage.ErrDisabled,
	}
)

func fieldError(field, code, message string) httpapi.FieldError {
	return httpapi.FieldError{Field: field, Code: code, Message: message}
}

func invalid(fields ...httpapi.FieldError) error { return httpapi.NewValidationError(fields...) }

func required(field string) httpapi.FieldError {
	return fieldError(field, httpapi.FieldCodeRequired, "Wajib diisi.")
}

func duplicate(field, message string) httpapi.FieldError {
	return fieldError(field, httpapi.FieldCodeDuplicate, message)
}

// FieldCodeBelowMinWage marks a base salary below the branch minimum wage
// saved without a reason (docs/04-api.md).
const FieldCodeBelowMinWage = "below_min_wage"

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// uniqueViolation returns the constraint of a unique violation, or "".
func uniqueViolation(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return pgErr.ConstraintName
	}
	return ""
}
