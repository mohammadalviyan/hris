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

// people: "self" is the test user's own employee and reports to "boss",
// as does "e1b2d2" (a peer); "report" reports to "self"; the others sit in
// different places; "nojob" and "boss" have no placement in this snapshot.
var people = []namedRow{
	{"boss", Row{EmployeeID: otherManager}},
	{"self", Row{EmployeeID: testEmployee, EntityID: entity1, BranchID: branch1, DepartmentID: dept1, ManagerEmployeeID: &otherManager}},
	{"report", Row{EmployeeID: uuid.New(), EntityID: entity2, BranchID: branch2, DepartmentID: dept2, ManagerEmployeeID: ptr(testEmployee)}},
	{"e1b2d2", Row{EmployeeID: uuid.New(), EntityID: entity1, BranchID: branch2, DepartmentID: dept2, ManagerEmployeeID: &otherManager}},
	{"e2b1d2", Row{EmployeeID: uuid.New(), EntityID: entity2, BranchID: branch1, DepartmentID: dept2}},
	{"e2b2d1", Row{EmployeeID: uuid.New(), EntityID: entity2, BranchID: branch2, DepartmentID: dept1}},
	{"e2b2d2", Row{EmployeeID: uuid.New(), EntityID: entity2, BranchID: branch2, DepartmentID: dept2}},
	{"nojob", Row{EmployeeID: uuid.New()}},
}

var everyone = []string{"boss", "e1b2d2", "e2b1d2", "e2b2d1", "e2b2d2", "nojob", "report", "self"}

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
		{"employee scope rows give nothing", NewSubject(testUser, ptr(testEmployee), []string{"employee"}, []ScopeRow{{ScopeEntity, entity1}}, Reporting{}), EmployeesView, nil},

		{"manager sees the direct team without scope", manager(), EmployeesView, []string{"report"}},
		{"manager sees team attendance", manager(), AttendanceView, []string{"report"}},
		{"manager may not see team salaries", manager(), EmployeeSalaryView, nil},
		{"manager has own data", manager(), MeLeave, []string{"self"}},
		{"manager may not see team documents", manager(), EmployeeDocumentsView, nil},
		{"manager may not reveal team identity numbers", manager(), EmployeeIdentityReveal, nil},
		{"hr admin reveals identity numbers in scope", hrAdmin(ScopeRow{ScopeEntity, entity1}), EmployeeIdentityReveal, []string{"e1b2d2", "self"}},
		{"payroll admin may not reveal identity numbers", payrollAdmin(ScopeRow{ScopeEntity, entity1}), EmployeeIdentityReveal, nil},

		// #18: the org chart reaches each user's own scope or team.
		{"super admin chart is the whole tenant", superAdmin(), OrganizationChart, everyone},
		{"employee chart is own team: manager, peers, reports, self", employee(), OrganizationChart, []string{"boss", "e1b2d2", "report", "self"}},
		{"employee without a manager sees reports and self", NewSubject(testUser, ptr(testEmployee), []string{"employee"}, nil, Reporting{}), OrganizationChart, []string{"report", "self"}},
		{"employee own team stops at the chart", employee(), MeProfile, []string{"self"}},
		{"manager chart is own team", manager(), OrganizationChart, []string{"boss", "e1b2d2", "report", "self"}},
		{"manager without the employee role sees the direct team", NewSubject(testUser, ptr(testEmployee), nil, nil, Reporting{IsManager: true, ReportsTo: &otherManager}), OrganizationChart, []string{"report"}},
		{"manager does not see the structure", manager(), OrganizationView, nil},
		{"hr admin chart is scope and own team", hrAdmin(ScopeRow{ScopeBranch, branch1}), OrganizationChart, []string{"e2b1d2", "report", "self"}},
		{"hr admin structure is scope only", hrAdmin(ScopeRow{ScopeBranch, branch1}), OrganizationView, []string{"e2b1d2", "self"}},
		{"payroll admin without scope charts only own team", payrollAdmin(), OrganizationChart, []string{"report", "self"}},

		// #20: Payroll Admin reads approved leave in scope, not leave.view.
		{"payroll admin reads approved leave in scope", payrollAdmin(ScopeRow{ScopeDepartment, dept1}), LeaveApprovedView, []string{"e2b2d1", "self"}},
		{"payroll admin has no leave.view", payrollAdmin(ScopeRow{ScopeDepartment, dept1}), LeaveView, nil},

		{"hr admin who manages a team sees scope and team",
			NewSubject(testUser, ptr(testEmployee), []string{"employee", "hr_admin"}, []ScopeRow{{ScopeEntity, entity1}}, Reporting{IsManager: true}),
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
	if NewSubject(testUser, nil, nil, nil, Reporting{}).Filter("unknown.permission").Allows(people[0].Row) {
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

// TestCoversEntity: actions on a whole entity (payroll runs) need the entity
// in scope or Super Admin; a branch or department scope never covers an
// entity (decision #21).
func TestCoversEntity(t *testing.T) {
	tests := []struct {
		name string
		sub  Subject
		perm Permission
		want []uuid.UUID
	}{
		{"super admin covers every entity", superAdmin(), PayrollManage, []uuid.UUID{entity1, entity2}},
		{"payroll admin with entity scope covers it", payrollAdmin(ScopeRow{ScopeEntity, entity1}), PayrollManage, []uuid.UUID{entity1}},
		{"payroll admin with branch scope covers no entity", payrollAdmin(ScopeRow{ScopeBranch, branch1}, ScopeRow{ScopeBranch, branch2}), PayrollManage, nil},
		{"payroll admin with department scope covers no entity", payrollAdmin(ScopeRow{ScopeDepartment, dept1}), PayrollView, nil},
		{"payroll admin without scope covers no entity", payrollAdmin(), PayrollManage, nil},
		{"hr admin with entity scope has no payroll", hrAdmin(ScopeRow{ScopeEntity, entity1}), PayrollManage, nil},
		{"manager covers no entity", manager(), OrganizationChart, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.sub.Filter(tc.perm)
			for _, e := range []uuid.UUID{entity1, entity2} {
				if got, want := f.CoversEntity(e), slices.Contains(tc.want, e); got != want {
					t.Errorf("CoversEntity(%v) = %v, want %v", e, got, want)
				}
			}
			if !f.All && f.CoversEntity(uuid.Nil) {
				t.Error("a run without an entity is covered")
			}
		})
	}
}

// TestEntitySQL runs EntitySQL in PostgreSQL and expects what CoversEntity
// says.
func TestEntitySQL(t *testing.T) {
	app, _ := dbtest.Open(t)
	entities := []uuid.UUID{entity1, entity2, uuid.New()}
	for _, sub := range []Subject{superAdmin(), payrollAdmin(ScopeRow{ScopeEntity, entity2}), payrollAdmin(ScopeRow{ScopeBranch, branch1}), payrollAdmin(), employee()} {
		f := sub.Filter(PayrollManage)
		cond, args := f.EntitySQL("r.entity_id", 2)
		rows, err := app.Query(t.Context(), `SELECT r.entity_id FROM unnest($1::uuid[]) AS r(entity_id) WHERE `+cond+` ORDER BY r.entity_id`,
			append([]any{entities}, args...)...)
		if err != nil {
			t.Fatal(err)
		}
		var got []uuid.UUID
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			got = append(got, id)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		var want []uuid.UUID
		for _, e := range entities {
			if f.CoversEntity(e) {
				want = append(want, e)
			}
		}
		slices.SortFunc(want, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
		if !slices.Equal(got, want) {
			t.Errorf("%v: SQL selects %v, want %v", sub.Roles, got, want)
		}
	}
}
