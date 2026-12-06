package rbac

import (
	"fmt"
	"slices"

	"github.com/google/uuid"
)

// Filter is the set of rows a subject may see for one permission. Get it
// from Subject.Filter and apply it in the service layer: SQL for lists
// (SQL, or the same predicate written with sqlc.arg in a query), Allows for
// a single row already loaded. The zero Filter allows nothing.
//
// A row is visible when any of these holds:
//   - All (Super Admin);
//   - its active job is in one of EntityIDs, BranchIDs or DepartmentIDs
//     (user_scopes of HR Admin and Payroll Admin);
//   - its active job reports to TeamOf (Atasan's direct team, no scope
//     needed);
//   - it is ReportsTo or its active job reports to ReportsTo (the user's
//     own manager and peers, for Karyawan's own team on the org chart);
//   - it belongs to Own (the user's own data, no scope needed).
//
// Objects that belong to a whole entity (payroll runs, salary components,
// entity-level tax and BPJS reports) are acted on only when CoversEntity
// holds: a branch or department scope reaches the employees in it, never a
// whole entity (docs/06-modules.md#rbac, decision #21).
type Filter struct {
	All           bool
	EntityIDs     []uuid.UUID
	BranchIDs     []uuid.UUID
	DepartmentIDs []uuid.UUID
	// TeamOf is the manager's employee id; rows whose active job has this
	// manager_employee_id are visible.
	TeamOf *uuid.UUID
	// ReportsTo is the manager of the user's own active job; that manager
	// and the rows whose active job has this manager_employee_id (peers)
	// are visible.
	ReportsTo *uuid.UUID
	// Own is the user's employee id; that employee's rows are visible.
	Own *uuid.UUID
}

// Filter returns the rows s may see with permission p: the union of the
// reach of every grantee through which s holds p. A subject without p gets
// the zero Filter.
func (s Subject) Filter(p Permission) Filter {
	var f Filter
	def, ok := matrix[p]
	if !ok {
		return f
	}
	for _, g := range def.grantees {
		if !s.holds(g) {
			continue
		}
		switch def.reachOf(g) {
		case reachAll:
			f.All = true
		case reachScope:
			f.All = f.All || s.Scope.All
			f.EntityIDs = appendNew(f.EntityIDs, s.Scope.EntityIDs)
			f.BranchIDs = appendNew(f.BranchIDs, s.Scope.BranchIDs)
			f.DepartmentIDs = appendNew(f.DepartmentIDs, s.Scope.DepartmentIDs)
		case reachTeam:
			f.TeamOf = s.EmployeeID
		case reachCircle:
			f.TeamOf = s.EmployeeID
			f.ReportsTo = s.ReportsTo
			f.Own = s.EmployeeID
		case reachOwn:
			f.Own = s.EmployeeID
		}
	}
	return f
}

func appendNew(dst, src []uuid.UUID) []uuid.UUID {
	for _, id := range src {
		if !slices.Contains(dst, id) {
			dst = append(dst, id)
		}
	}
	return dst
}

// None reports whether the filter allows no row at all, so a service can
// answer an empty list without querying.
func (f Filter) None() bool {
	return !f.All && len(f.EntityIDs) == 0 && len(f.BranchIDs) == 0 && len(f.DepartmentIDs) == 0 &&
		f.TeamOf == nil && f.ReportsTo == nil && f.Own == nil
}

// CoversEntity reports whether the filter reaches the whole entity: Super
// Admin, or the entity is in the user's entity scope. A branch or
// department scope never covers an entity, even when every employee of the
// entity sits in it. Check it before acting on an object that belongs to
// an entity as a whole, such as a payroll run (decision #21).
func (f Filter) CoversEntity(entityID uuid.UUID) bool {
	return f.All || (entityID != uuid.Nil && slices.Contains(f.EntityIDs, entityID))
}

// EntitySQL is CoversEntity in SQL for a list of entity-level objects: a
// boolean expression over the entity column col, never NULL, with
// placeholders $firstArg and $firstArg+1 and their arguments in that
// order. sqlc queries write it as
//
//	COALESCE(sqlc.arg(scope_all)::bool OR r.entity_id = ANY(sqlc.arg(scope_entity_ids)::uuid[]), false)
func (f Filter) EntitySQL(col string, firstArg int) (string, []any) {
	cond := fmt.Sprintf("COALESCE($%d::bool OR %s = ANY($%d::uuid[]), false)", firstArg, col, firstArg+1)
	return cond, []any{f.All, nonNil(f.EntityIDs)}
}

// Row is where a row sits, taken from the employee's active job
// (employee_jobs). Leave a field zero or nil when the row has none.
type Row struct {
	EmployeeID        uuid.UUID
	EntityID          uuid.UUID
	BranchID          uuid.UUID
	DepartmentID      uuid.UUID
	ManagerEmployeeID *uuid.UUID
}

// Allows reports whether the filter lets the subject see r. It agrees with
// SQL.
func (f Filter) Allows(r Row) bool {
	switch {
	case f.All:
		return true
	case r.EntityID != uuid.Nil && slices.Contains(f.EntityIDs, r.EntityID),
		r.BranchID != uuid.Nil && slices.Contains(f.BranchIDs, r.BranchID),
		r.DepartmentID != uuid.Nil && slices.Contains(f.DepartmentIDs, r.DepartmentID):
		return true
	case f.TeamOf != nil && r.ManagerEmployeeID != nil && *r.ManagerEmployeeID == *f.TeamOf:
		return true
	case f.ReportsTo != nil && (r.EmployeeID == *f.ReportsTo || (r.ManagerEmployeeID != nil && *r.ManagerEmployeeID == *f.ReportsTo)):
		return true
	case f.Own != nil && r.EmployeeID != uuid.Nil && r.EmployeeID == *f.Own:
		return true
	}
	return false
}

// Columns names the SQL expressions of a row's placement, e.g.
// Columns{Employee: "e.id", Entity: "j.entity_id", ...}. They come from
// code, never from input.
type Columns struct {
	Employee   string
	Entity     string
	Branch     string
	Department string
	Manager    string
}

// SQL returns a boolean SQL expression that is true for the rows f allows
// and false (never NULL) otherwise, with placeholders numbered from
// firstArg ($firstArg ... $firstArg+6), and the arguments in that order.
// Append both to a query's WHERE clause:
//
//	cond, args := f.SQL(cols, 2)
//	rows, err := tx.Query(ctx, "SELECT ... WHERE e.status = $1 AND "+cond, append([]any{"active"}, args...)...)
//
// sqlc queries write the same predicate with named parameters and fill
// them from the Filter fields:
//
//	AND COALESCE(sqlc.arg(scope_all)::bool
//	     OR j.entity_id = ANY(sqlc.arg(scope_entity_ids)::uuid[])
//	     OR j.branch_id = ANY(sqlc.arg(scope_branch_ids)::uuid[])
//	     OR j.department_id = ANY(sqlc.arg(scope_department_ids)::uuid[])
//	     OR j.manager_employee_id = sqlc.narg(scope_team_of)::uuid
//	     OR e.id = sqlc.narg(scope_own)::uuid
//	     OR e.id = sqlc.narg(scope_reports_to)::uuid
//	     OR j.manager_employee_id = sqlc.narg(scope_reports_to)::uuid, false)
func (f Filter) SQL(c Columns, firstArg int) (string, []any) {
	n := firstArg
	cond := fmt.Sprintf("COALESCE($%d::bool OR %s = ANY($%d::uuid[]) OR %s = ANY($%d::uuid[]) OR %s = ANY($%d::uuid[]) OR %s = $%d::uuid OR %s = $%d::uuid OR %s = $%d::uuid OR %s = $%d::uuid, false)",
		n, c.Entity, n+1, c.Branch, n+2, c.Department, n+3, c.Manager, n+4, c.Employee, n+5, c.Employee, n+6, c.Manager, n+6)
	return cond, []any{f.All, nonNil(f.EntityIDs), nonNil(f.BranchIDs), nonNil(f.DepartmentIDs), f.TeamOf, f.Own, f.ReportsTo}
}

func nonNil(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}
