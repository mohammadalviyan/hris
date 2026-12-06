// Package rbac decides who may do what: the permission matrix of
// docs/06-modules.md#rbac, the rule of every API operation, the sidebar
// menu of GET /auth/me, and the data scope a service filters rows with.
//
// One matrix drives everything. matrix (matrix.go) lists each Permission,
// the menu it opens and the grantees that hold it; operations
// (operations.go) maps every operationId of backend/api/openapi.yaml to a
// Rule. Authorize enforces the rules on requests, Subject.Menu builds the
// menu from the same permissions, and Subject.Filter turns a permission
// into the rows a caller may see. Tests fail when an operation of the
// contract has no rule.
//
// Grantees are the stored roles (roles.code) plus two derived ones: Manager
// (anyone who is the manager of an active job, employee_jobs from HRIS-008)
// and Self (a user linked to an employee record, the "Saya" menu). How far
// a grant reaches follows from its grantee: Super Admin sees all data, HR
// Admin and Payroll Admin see their user_scopes (entity, branch,
// department), Manager sees the direct team and Self the user's own rows.
// A matrix row may widen one grantee's reach: the employee role sees its
// own team on the org chart (manager, peers, direct reports). No scope
// means no work-area data.
package rbac

import (
	"context"
	"slices"

	"github.com/google/uuid"
)

// Grantee is who a permission is granted to: a stored role or a derived
// one.
type Grantee string

// Stored roles (roles.code).
const (
	SuperAdmin   Grantee = "super_admin"
	HRAdmin      Grantee = "hr_admin"
	PayrollAdmin Grantee = "payroll_admin"
	Employee     Grantee = "employee"
)

// Derived grantees: never stored, computed per request.
const (
	// Manager is a user whose employee is the manager_employee_id of an
	// active job (Atasan). It reaches the direct team only.
	Manager Grantee = "manager"
	// Self is a user linked to an employee record. It reaches the user's
	// own data only (menu "Saya").
	Self Grantee = "self"
)

// reach is how far a grant lets its holder see rows.
type reach int

const (
	reachOwn    reach = iota // the user's own employee
	reachTeam                // direct reports of the user's employee
	reachCircle              // own team: own manager, peers under that manager, direct reports, self
	reachScope               // the user's user_scopes
	reachAll                 // every row of the tenant
)

// reach of a grant follows from its grantee (docs/06-modules.md#rbac):
// Super Admin always all data, admins their scope, Atasan the direct team
// without scope, Karyawan and "Saya" their own data.
func (g Grantee) reach() reach {
	switch g {
	case SuperAdmin:
		return reachAll
	case HRAdmin, PayrollAdmin:
		return reachScope
	case Manager:
		return reachTeam
	default:
		return reachOwn
	}
}

// ScopeType is user_scopes.scope_type.
type ScopeType string

// Scope types.
const (
	ScopeEntity     ScopeType = "entity"
	ScopeBranch     ScopeType = "branch"
	ScopeDepartment ScopeType = "department"
)

// ScopeRow is one row of user_scopes.
type ScopeRow struct {
	Type ScopeType
	ID   uuid.UUID
}

// Scope is the work area of a user: all data for Super Admin, else the
// union of the entities, branches and departments in user_scopes. The zero
// Scope is empty: no work-area data.
type Scope struct {
	All           bool
	EntityIDs     []uuid.UUID
	BranchIDs     []uuid.UUID
	DepartmentIDs []uuid.UUID
}

// Empty reports whether the scope reaches no work-area data ("Lingkup data
// belum diatur").
func (s Scope) Empty() bool {
	return !s.All && len(s.EntityIDs) == 0 && len(s.BranchIDs) == 0 && len(s.DepartmentIDs) == 0
}

// Reporting is where the user's employee sits in the reporting line, from
// the active jobs (employee_jobs, HRIS-008). auth.ManagerResolver answers it
// per request.
type Reporting struct {
	// IsManager is true when the employee is the manager_employee_id of
	// another employee's active job (Atasan).
	IsManager bool
	// ReportsTo is the manager_employee_id of the employee's own active
	// job; nil without a job or a manager.
	ReportsTo *uuid.UUID
}

// Subject is the signed-in user as authorization sees it. Load it once per
// request (auth.Service.Subject); Authorize puts it in the context.
type Subject struct {
	UserID uuid.UUID
	// EmployeeID is the linked employee record, nil for the first Super
	// Admin until it is linked.
	EmployeeID *uuid.UUID
	Roles      []Grantee
	// IsManager comes from the manager resolver (auth.ManagerResolver),
	// not from a stored role.
	IsManager bool
	// ReportsTo is the manager of the user's own active job (Reporting),
	// used for the own-team reach of the org chart.
	ReportsTo *uuid.UUID
	Scope     Scope
}

// NewSubject builds a Subject from stored data. Unknown role codes are
// ignored, and so is rep without a linked employee. A Super Admin gets the
// whole tenant as scope and the user_scopes rows are not used; for
// everyone else the rows are the scope.
func NewSubject(userID uuid.UUID, employeeID *uuid.UUID, roles []string, scopes []ScopeRow, rep Reporting) Subject {
	s := Subject{UserID: userID, EmployeeID: employeeID}
	if employeeID != nil {
		s.IsManager = rep.IsManager
		s.ReportsTo = rep.ReportsTo
	}
	for _, r := range roles {
		g := Grantee(r)
		if slices.Contains(storedRoles, g) && !slices.Contains(s.Roles, g) {
			s.Roles = append(s.Roles, g)
		}
	}
	if slices.Contains(s.Roles, SuperAdmin) {
		s.Scope.All = true
		return s
	}
	for _, sc := range scopes {
		switch sc.Type {
		case ScopeEntity:
			s.Scope.EntityIDs = append(s.Scope.EntityIDs, sc.ID)
		case ScopeBranch:
			s.Scope.BranchIDs = append(s.Scope.BranchIDs, sc.ID)
		case ScopeDepartment:
			s.Scope.DepartmentIDs = append(s.Scope.DepartmentIDs, sc.ID)
		}
	}
	return s
}

var storedRoles = []Grantee{SuperAdmin, HRAdmin, PayrollAdmin, Employee}

// holds reports whether the subject is g.
func (s Subject) holds(g Grantee) bool {
	switch g {
	case Manager:
		return s.IsManager && s.EmployeeID != nil
	case Self:
		return s.EmployeeID != nil
	default:
		return slices.Contains(s.Roles, g)
	}
}

// Can reports whether the subject holds permission p through any grantee.
// A permission missing from the matrix is never granted.
func (s Subject) Can(p Permission) bool {
	def, ok := matrix[p]
	if !ok {
		return false
	}
	return slices.ContainsFunc(def.grantees, s.holds)
}

type subjectKey struct{}

// WithSubject returns a copy of ctx carrying s.
func WithSubject(ctx context.Context, s Subject) context.Context {
	return context.WithValue(ctx, subjectKey{}, s)
}

// SubjectFrom returns the subject Authorize loaded for the request. It is
// present for every operation whose rule needs a permission.
func SubjectFrom(ctx context.Context) (Subject, bool) {
	s, ok := ctx.Value(subjectKey{}).(Subject)
	return s, ok
}
