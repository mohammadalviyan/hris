package rbac

import (
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mohammadalviyan/hris/backend/internal/platform/dbtest"
)

// A small company: two entities, two branches, two departments.
var (
	entity1, entity2 = uuid.New(), uuid.New()
	branch1, branch2 = uuid.New(), uuid.New()
	dept1, dept2     = uuid.New(), uuid.New()
	otherManager     = uuid.New()
)

type namedRow struct {
	name string
	Row
}

// people: "self" is the test user's own employee, "report" reports to it,
// the others sit in different places; "nojob" has no active job.
var people = []namedRow{
	{"self", Row{EmployeeID: testEmployee, EntityID: entity1, BranchID: branch1, DepartmentID: dept1, ManagerEmployeeID: &otherManager}},
	{"report", Row{EmployeeID: uuid.New(), EntityID: entity2, BranchID: branch2, DepartmentID: dept2, ManagerEmployeeID: ptr(testEmployee)}},
	{"e1b2d2", Row{EmployeeID: uuid.New(), EntityID: entity1, BranchID: branch2, DepartmentID: dept2, ManagerEmployeeID: &otherManager}},
	{"e2b1d2", Row{EmployeeID: uuid.New(), EntityID: entity2, BranchID: branch1, DepartmentID: dept2}},
	{"e2b2d1", Row{EmployeeID: uuid.New(), EntityID: entity2, BranchID: branch2, DepartmentID: dept1}},
	{"e2b2d2", Row{EmployeeID: uuid.New(), EntityID: entity2, BranchID: branch2, DepartmentID: dept2}},
	{"nojob", Row{EmployeeID: uuid.New()}},
}

var everyone = []string{"e1b2d2", "e2b1d2", "e2b2d1", "e2b2d2", "nojob", "report", "self"}

type filterCase struct {
	name string
	sub  Subject
	perm Permission
	want []string // sorted names
}

// filterCases cover every kind of user: Super Admin always all, admins
// only their scope (none without one), Atasan the direct team and
// Karyawan their own data without any scope.
func filterCases() []filterCase {
	return []filterCase{
		{"super admin sees everyone", superAdmin(), EmployeesView, everyone},
		{"super admin without employee has no own data", superAdmin(), MeProfile, nil},

		{"hr admin scoped to an entity", hrAdmin(ScopeRow{ScopeEntity, entity1}), EmployeesView, []string{"e1b2d2", "self"}},
		{"hr admin scoped to a branch", hrAdmin(ScopeRow{ScopeBranch, branch1}), EmployeesView, []string{"e2b1d2", "self"}},
		{"hr admin scoped to a department", hrAdmin(ScopeRow{ScopeDepartment, dept1}), EmployeesView, []string{"e2b2d1", "self"}},
		{"hr admin with several scopes sees the union", hrAdmin(ScopeRow{ScopeEntity, entity1}, ScopeRow{ScopeDepartment, dept1}), EmployeesView, []string{"e1b2d2", "e2b2d1", "self"}},
		{"hr admin without scope sees no work-area data", hrAdmin(), EmployeesView, nil},
		{"hr admin without scope still has own data", hrAdmin(), MeProfile, []string{"self"}},
		{"hr admin may not see salaries in scope", hrAdmin(ScopeRow{ScopeEntity, entity1}), EmployeeSalaryView, nil},

		{"payroll admin scoped to a branch", payrollAdmin(ScopeRow{ScopeBranch, branch2}), EmployeeSalaryView, []string{"e1b2d2", "e2b2d1", "e2b2d2", "report"}},
		{"payroll admin without scope sees no salaries", payrollAdmin(), EmployeeSalaryView, nil},

		{"employee does not see other employees", employee(), EmployeesView, nil},
		{"employee sees own profile without scope", employee(), MeProfile, []string{"self"}},
		{"employee scope rows give nothing", NewSubject(testUser, ptr(testEmployee), []string{"employee"}, []ScopeRow{{ScopeEntity, entity1}}, false), EmployeesView, nil},

		{"manager sees the direct team without scope", manager(), EmployeesView, []string{"report"}},
		{"manager sees team attendance", manager(), AttendanceView, []string{"report"}},
		{"manager may not see team salaries", manager(), EmployeeSalaryView, nil},
		{"manager has own data", manager(), MeLeave, []string{"self"}},
		{"hr admin who manages a team sees scope and team",
			NewSubject(testUser, ptr(testEmployee), []string{"employee", "hr_admin"}, []ScopeRow{{ScopeEntity, entity1}}, true),
			EmployeesView, []string{"e1b2d2", "report", "self"}},
	}
}

func allowedNames(f Filter) []string {
	var out []string
	for _, p := range people {
		if f.Allows(p.Row) {
			out = append(out, p.name)
		}
	}
	slices.Sort(out)
	return out
}

func TestFilterAllows(t *testing.T) {
	for _, tc := range filterCases() {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.sub.Filter(tc.perm)
			if got := allowedNames(f); !slices.Equal(got, tc.want) {
				t.Errorf("allows %v, want %v (filter %+v)", got, tc.want, f)
			}
			if f.None() != (len(tc.want) == 0) {
				t.Errorf("None() = %v with %d visible rows", f.None(), len(tc.want))
			}
		})
	}
	if !(Filter{}).None() || (Filter{}).Allows(people[0].Row) {
		t.Error("the zero Filter must allow nothing")
	}
	if NewSubject(testUser, nil, nil, nil, false).Filter("unknown.permission").Allows(people[0].Row) {
		t.Error("an unknown permission must allow nothing")
	}
}

// TestFilterSQL runs the SQL predicate in PostgreSQL over the same rows and
// expects exactly what Allows says, for every kind of user.
func TestFilterSQL(t *testing.T) {
	app, _ := dbtest.Open(t)

	toUUID := func(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: id != uuid.Nil} }
	var (
		names                                   []string
		employees, entities, branches, depts, m []pgtype.UUID
	)
	for _, p := range people {
		names = append(names, p.name)
		employees = append(employees, toUUID(p.EmployeeID))
		entities = append(entities, toUUID(p.EntityID))
		branches = append(branches, toUUID(p.BranchID))
		depts = append(depts, toUUID(p.DepartmentID))
		mgr := pgtype.UUID{}
		if p.ManagerEmployeeID != nil {
			mgr = toUUID(*p.ManagerEmployeeID)
		}
		m = append(m, mgr)
	}
	cols := Columns{Employee: "r.employee_id", Entity: "r.entity_id", Branch: "r.branch_id", Department: "r.department_id", Manager: "r.manager_employee_id"}

	for _, tc := range filterCases() {
		t.Run(tc.name, func(t *testing.T) {
			cond, args := tc.sub.Filter(tc.perm).SQL(cols, 7)
			query := `SELECT r.name FROM unnest($1::text[], $2::uuid[], $3::uuid[], $4::uuid[], $5::uuid[], $6::uuid[])
				AS r(name, employee_id, entity_id, branch_id, department_id, manager_employee_id)
				WHERE ` + cond + ` ORDER BY r.name`
			rows, err := app.Query(t.Context(), query, append([]any{names, employees, entities, branches, depts, m}, args...)...)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for rows.Next() {
				var n string
				if err := rows.Scan(&n); err != nil {
					t.Fatal(err)
				}
				got = append(got, n)
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("SQL selects %v, want %v", got, tc.want)
			}

			// The predicate is never NULL, so NOT (...) selects the rest.
			var hidden int
			if err := app.QueryRow(t.Context(), `SELECT count(*) FROM unnest($1::text[], $2::uuid[], $3::uuid[], $4::uuid[], $5::uuid[], $6::uuid[])
				AS r(name, employee_id, entity_id, branch_id, department_id, manager_employee_id)
				WHERE NOT `+cond, append([]any{names, employees, entities, branches, depts, m}, args...)...).Scan(&hidden); err != nil {
				t.Fatal(err)
			}
			if hidden+len(got) != len(people) {
				t.Errorf("visible %d + hidden %d != %d rows", len(got), hidden, len(people))
			}
		})
	}
}
