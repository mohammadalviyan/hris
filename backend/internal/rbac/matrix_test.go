package rbac

import (
	"maps"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

var (
	testUser     = uuid.MustParse("0193a8f2-0000-7000-8000-0000000000a1")
	testEmployee = uuid.MustParse("0193a8f2-0000-7000-8000-0000000000e1")
)

func ptr[T any](v T) *T { return &v }

// The five kinds of user of docs/06-modules.md#rbac. Admins other than the
// first Super Admin are also employees, as the product says.
func superAdmin() Subject {
	return NewSubject(testUser, nil, []string{"super_admin"}, nil, Reporting{})
}
func hrAdmin(scopes ...ScopeRow) Subject {
	return NewSubject(testUser, ptr(testEmployee), []string{"employee", "hr_admin"}, scopes, Reporting{})
}
func payrollAdmin(scopes ...ScopeRow) Subject {
	return NewSubject(testUser, ptr(testEmployee), []string{"employee", "payroll_admin"}, scopes, Reporting{})
}

// employee and manager report to otherManager (scope_test.go).
func employee() Subject {
	return NewSubject(testUser, ptr(testEmployee), []string{"employee"}, nil, Reporting{ReportsTo: &otherManager})
}
func manager() Subject {
	return NewSubject(testUser, ptr(testEmployee), []string{"employee"}, nil, Reporting{IsManager: true, ReportsTo: &otherManager})
}

var meAll = []Permission{MeHome, MeClockIn, MeAttendance, MeLeave, MePayslips, MeProfile}

// TestPermissionsPerRole spells out every permission each kind of user
// holds; anything not listed must be denied.
func TestPermissionsPerRole(t *testing.T) {
	tests := []struct {
		name string
		sub  Subject
		want []Permission
	}{
		{"super admin without employee", superAdmin(), []Permission{
			DashboardHR,
			EmployeesView, EmployeesManage, EmployeeDocumentsView, EmployeeIdentityReveal, EmployeeSalaryView, EmployeeSalaryManage,
			OrganizationChart, OrganizationView, OrganizationManage, OrganizationGradeSalaryView, OrganizationGradeSalaryManage,
			AttendanceView, AttendanceManage,
			LeaveView, LeaveApprovedView, LeaveManage, ApprovalsDecide,
			PayrollView, PayrollManage,
			ReportsHR, ReportsPayroll, ReportsTeam,
			SettingsCompany, SettingsUsers, SettingsAttendanceLeave, SettingsSalaryComponents,
			AuditLogView,
		}},
		{"hr admin", hrAdmin(), append(slices.Clone(meAll),
			DashboardHR,
			EmployeesView, EmployeesManage, EmployeeDocumentsView, EmployeeIdentityReveal,
			OrganizationChart, OrganizationView, OrganizationManage,
			AttendanceView, AttendanceManage,
			LeaveView, LeaveManage, ApprovalsDecide,
			ReportsHR,
			SettingsAttendanceLeave,
		)},
		{"payroll admin", payrollAdmin(), append(slices.Clone(meAll),
			DashboardHR,
			EmployeesView, EmployeeSalaryView, EmployeeSalaryManage,
			OrganizationChart, OrganizationView, OrganizationGradeSalaryView, OrganizationGradeSalaryManage,
			AttendanceView,
			LeaveApprovedView,
			PayrollView, PayrollManage,
			ReportsPayroll,
			SettingsSalaryComponents,
		)},
		{"employee", employee(), append(slices.Clone(meAll), OrganizationChart)},
		{"manager (derived)", manager(), append(slices.Clone(meAll),
			DashboardTeam,
			EmployeesView,
			OrganizationChart,
			AttendanceView,
			LeaveView, ApprovalsDecide,
			ReportsTeam,
		)},
		{"manager flag without an employee is ignored", NewSubject(testUser, nil, []string{"employee"}, nil, Reporting{IsManager: true}), []Permission{OrganizationChart}},
		{"unknown role holds nothing", NewSubject(testUser, nil, []string{"owner"}, nil, Reporting{}), nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for _, p := range slices.Sorted(maps.Keys(matrix)) {
				if got, want := tc.sub.Can(p), slices.Contains(tc.want, p); got != want {
					t.Errorf("Can(%s) = %v, want %v", p, got, want)
				}
			}
		})
	}
}

// TestDocumentedRules checks the rules written under the matrix in
// docs/06-modules.md#rbac.
func TestDocumentedRules(t *testing.T) {
	// "Nominal gaji hanya untuk Super Admin dan Payroll Admin, termasuk
	// mengisinya."
	for _, p := range []Permission{EmployeeSalaryView, EmployeeSalaryManage, PayrollView, PayrollManage, ReportsPayroll} {
		for _, sub := range []Subject{hrAdmin(), employee(), manager()} {
			if sub.Can(p) {
				t.Errorf("%v holds salary permission %s", sub.Roles, p)
			}
		}
		if !superAdmin().Can(p) || !payrollAdmin().Can(p) {
			t.Errorf("%s is not held by Super Admin and Payroll Admin", p)
		}
	}
	// Payroll Admin views employees without personal documents.
	if payrollAdmin().Can(EmployeeDocumentsView) || payrollAdmin().Can(EmployeesManage) {
		t.Error("payroll admin sees documents or manages employees")
	}
	// #19: personal documents and revealing NIK, NPWP and bank account
	// numbers are for Super Admin and HR Admin only, not for Atasan.
	for _, p := range []Permission{EmployeeDocumentsView, EmployeeIdentityReveal} {
		for _, sub := range []Subject{payrollAdmin(), employee(), manager()} {
			if sub.Can(p) {
				t.Errorf("%v holds %s", sub.Roles, p)
			}
		}
		if !superAdmin().Can(p) || !hrAdmin().Can(p) {
			t.Errorf("%s is not held by Super Admin and HR Admin", p)
		}
	}
	// #18: Atasan and Karyawan see the org chart of their own team, not
	// the structure.
	for _, sub := range []Subject{employee(), manager()} {
		if !sub.Can(OrganizationChart) || sub.Can(OrganizationView) || sub.Can(OrganizationManage) {
			t.Errorf("%v: chart %v, structure %v", sub.Roles, sub.Can(OrganizationChart), sub.Can(OrganizationView))
		}
	}
	// #20: Payroll Admin does not approve and reads only approved leave and
	// overtime, on Rekap kehadiran.
	pa := payrollAdmin()
	if pa.Can(ApprovalsDecide) || pa.Can(LeaveView) || pa.Can(LeaveManage) || !pa.Can(LeaveApprovedView) {
		t.Error("payroll admin leave access is not read-only approved leave")
	}
	if matrix[LeaveApprovedView].menu != httpapi.MenuCodeAttendanceRecap {
		t.Errorf("approved leave opens %q, want attendance_recap", matrix[LeaveApprovedView].menu)
	}
	// Super Admin holds every permission a stored role holds ("Penuh",
	// "Semua", "Lihat"); only what belongs to a derived grantee (own data,
	// the team summary of Atasan) is not its by role.
	for p, def := range matrix {
		byRole := slices.ContainsFunc(def.grantees, func(g Grantee) bool { return slices.Contains(storedRoles, g) })
		if byRole && !superAdmin().Can(p) {
			t.Errorf("super admin lacks %s", p)
		}
	}
	// Unknown permissions are denied (deny by default).
	if superAdmin().Can("payroll.delete_everything") {
		t.Error("an unknown permission was granted")
	}
}

func TestMatrixIsWellFormed(t *testing.T) {
	menus := slices.Concat(meMenu, workMenu)
	for p, def := range matrix {
		if len(def.grantees) == 0 {
			t.Errorf("%s has no grantee", p)
		}
		if def.menu != "" && !slices.Contains(menus, def.menu) {
			t.Errorf("%s opens unknown menu %q", p, def.menu)
		}
		isMe := slices.Contains(meMenu, def.menu)
		if isMe != slices.Equal(def.grantees, []Grantee{Self}) {
			t.Errorf("%s: a Saya menu must be granted to Self only, and Self only to Saya menus", p)
		}
	}
	// Every menu is opened by some permission.
	for _, m := range menus {
		if !slices.ContainsFunc(slices.Collect(maps.Values(matrix)), func(d permissionDef) bool { return d.menu == m }) {
			t.Errorf("menu %s is opened by no permission", m)
		}
	}
}

// TestMenu keeps GET /auth/me's menu as HRIS-004 shipped it, now derived
// from the matrix.
func TestMenu(t *testing.T) {
	codes := func(items []httpapi.MenuItem, group httpapi.MenuItemGroup) []string {
		var out []string
		for _, it := range items {
			if it.Group == group {
				out = append(out, string(it.Code))
			}
		}
		return out
	}
	me := []string{"home", "clock_in", "my_attendance", "my_leave", "my_payslips", "my_profile"}
	tests := []struct {
		name     string
		sub      Subject
		wantMe   []string
		wantWork []string
	}{
		{"first super admin without employee", superAdmin(), nil,
			[]string{"hr_dashboard", "employees", "organization", "attendance_recap", "approvals", "payroll", "reports", "settings", "audit_log"}},
		{"hr admin", hrAdmin(), me,
			[]string{"hr_dashboard", "employees", "organization", "attendance_recap", "approvals", "reports", "settings"}},
		{"payroll admin has no approvals or audit log", payrollAdmin(), me,
			[]string{"hr_dashboard", "employees", "organization", "attendance_recap", "payroll", "reports", "settings"}},
		{"employee", employee(), me, []string{"organization"}},
		{"employee who manages a team", manager(), me,
			[]string{"employees", "organization", "attendance_recap", "approvals", "reports"}},
		{"no roles and no employee", NewSubject(testUser, nil, nil, nil, Reporting{}), nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			items := tc.sub.Menu()
			if items == nil {
				t.Fatal("menu is nil, want an empty list")
			}
			if got := codes(items, httpapi.MenuItemGroupMe); !slices.Equal(got, tc.wantMe) {
				t.Errorf("me = %v, want %v", got, tc.wantMe)
			}
			if got := codes(items, httpapi.MenuItemGroupWork); !slices.Equal(got, tc.wantWork) {
				t.Errorf("work = %v, want %v", got, tc.wantWork)
			}
		})
	}
}

// TestMenuFollowsEnforcement: a work menu is listed exactly when the
// subject may call something behind it.
func TestMenuFollowsEnforcement(t *testing.T) {
	for _, sub := range []Subject{superAdmin(), hrAdmin(), payrollAdmin(), employee(), manager()} {
		listed := map[httpapi.MenuCode]bool{}
		for _, it := range sub.Menu() {
			listed[it.Code] = true
		}
		for p, def := range matrix {
			if def.menu != "" && sub.Can(p) && !listed[def.menu] {
				t.Errorf("%v holds %s but menu %s is hidden", sub.Roles, p, def.menu)
			}
		}
		for m := range listed {
			if !slices.ContainsFunc(slices.Collect(maps.Keys(matrix)), func(p Permission) bool { return matrix[p].menu == m && sub.Can(p) }) {
				t.Errorf("%v sees menu %s without a permission behind it", sub.Roles, m)
			}
		}
	}
}

func TestNewSubject(t *testing.T) {
	entity, branch, dept := uuid.New(), uuid.New(), uuid.New()
	rows := []ScopeRow{{ScopeEntity, entity}, {ScopeBranch, branch}, {ScopeDepartment, dept}, {"region", uuid.New()}}

	hr := NewSubject(testUser, ptr(testEmployee), []string{"hr_admin", "hr_admin", "owner"}, rows, Reporting{})
	if !slices.Equal(hr.Roles, []Grantee{HRAdmin}) {
		t.Errorf("roles = %v", hr.Roles)
	}
	if hr.Scope.All || !slices.Equal(hr.Scope.EntityIDs, []uuid.UUID{entity}) ||
		!slices.Equal(hr.Scope.BranchIDs, []uuid.UUID{branch}) || !slices.Equal(hr.Scope.DepartmentIDs, []uuid.UUID{dept}) {
		t.Errorf("scope = %+v", hr.Scope)
	}

	// Super Admin always has all data; its user_scopes rows are not used.
	sa := NewSubject(testUser, nil, []string{"super_admin"}, rows, Reporting{})
	if !sa.Scope.All || len(sa.Scope.EntityIDs) != 0 || sa.Scope.Empty() {
		t.Errorf("super admin scope = %+v", sa.Scope)
	}
	if !NewSubject(testUser, nil, []string{"hr_admin"}, nil, Reporting{}).Scope.Empty() {
		t.Error("hr admin without user_scopes has a scope")
	}

	// The reporting line needs a linked employee.
	boss := uuid.New()
	if s := NewSubject(testUser, nil, []string{"employee"}, nil, Reporting{IsManager: true, ReportsTo: &boss}); s.IsManager || s.ReportsTo != nil {
		t.Errorf("unlinked subject kept its reporting line: %+v", s)
	}
	if s := NewSubject(testUser, ptr(testEmployee), []string{"employee"}, nil, Reporting{IsManager: true, ReportsTo: &boss}); !s.IsManager || s.ReportsTo == nil || *s.ReportsTo != boss {
		t.Errorf("linked subject lost its reporting line: %+v", s)
	}
}
