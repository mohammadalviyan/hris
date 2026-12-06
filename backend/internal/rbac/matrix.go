package rbac

import "github.com/mohammadalviyan/hris/backend/internal/httpapi"

// Permission is one action on one module, e.g. "employees.view". Modules
// use the constants below; operations.go maps each API operation to one.
type Permission string

// Permissions of the "Saya" group: granted to Self (a user linked to an
// employee record), they reach the user's own data only.
const (
	MeHome       Permission = "me.home"       // D02 Beranda karyawan
	MeClockIn    Permission = "me.clock_in"   // T01, T04: clock-in, face enrollment
	MeAttendance Permission = "me.attendance" // T02: own attendance, corrections
	MeLeave      Permission = "me.leave"      // C01-C03: own leave and overtime requests
	MePayslips   Permission = "me.payslips"   // P04: own payslips and tax slips
	MeProfile    Permission = "me.profile"    // E01: own profile, change requests
)

// Permissions of the "Area kerja" group. "view" reads, "manage" creates,
// changes and deletes.
const (
	DashboardHR   Permission = "dashboard.hr"   // D01 Dashboard HR
	DashboardTeam Permission = "dashboard.team" // team summary on D02 for Atasan

	// EmployeesView shows employees with NIK, NPWP and bank account
	// numbers masked, without documents and without salary.
	EmployeesView          Permission = "employees.view"
	EmployeesManage        Permission = "employees.manage"
	EmployeeDocumentsView  Permission = "employees.documents.view"  // personal documents (decision #19)
	EmployeeIdentityReveal Permission = "employees.identity.reveal" // POST /employees/{id}/reveal of NIK, NPWP, bank account (decision #19)
	EmployeeSalaryView     Permission = "employees.salary.view"
	EmployeeSalaryManage   Permission = "employees.salary.manage"

	OrganizationChart  Permission = "organization.chart" // org chart ("Lihat bagan"), people in reach (decision #18)
	OrganizationView   Permission = "organization.view"  // entities, branches, departments, positions, grades
	OrganizationManage Permission = "organization.manage"
	// OrganizationGradeSalaryView shows the salary range of grades; others
	// see grades without it. OrganizationGradeSalaryManage sets the range,
	// while names stay with OrganizationManage (HR Admin never sees or sends
	// the range).
	OrganizationGradeSalaryView   Permission = "organization.grade_salary.view"
	OrganizationGradeSalaryManage Permission = "organization.grade_salary.manage"

	AttendanceView   Permission = "attendance.view" // T03 rekap kehadiran
	AttendanceManage Permission = "attendance.manage"

	LeaveView Permission = "leave.view" // leave and overtime of others, every status
	// LeaveApprovedView reads approved leave (unpaid leave included) and
	// approved overtime of others as payroll input, on T03 Rekap kehadiran
	// (decision #20). Holders of LeaveView need it not.
	LeaveApprovedView Permission = "leave.approved.view"
	LeaveManage       Permission = "leave.manage"
	ApprovalsDecide   Permission = "approvals.decide" // C04: approve or reject leave, overtime, attendance corrections

	// PayrollView reads runs, results and payslips. A whole run (its
	// totals) needs Filter.CoversEntity; otherwise only the items of
	// employees the filter allows (decision #21).
	PayrollView Permission = "payroll.view"
	// PayrollManage creates, calculates, approves, locks and publishes
	// runs: only on an entity the filter covers (Filter.CoversEntity).
	PayrollManage Permission = "payroll.manage"

	ReportsHR      Permission = "reports.hr"      // headcount, attendance, leave, overtime (no salary)
	ReportsPayroll Permission = "reports.payroll" // payroll summary, BPJS, PPh 21
	ReportsTeam    Permission = "reports.team"

	SettingsCompany          Permission = "settings.company" // S01 profil perusahaan
	SettingsUsers            Permission = "settings.users"   // S04 pengguna & peran, scope
	SettingsAttendanceLeave  Permission = "settings.attendance_leave"
	SettingsSalaryComponents Permission = "settings.salary_components"

	AuditLogView Permission = "audit_log.view"
)

// permissionDef is one row of the matrix.
type permissionDef struct {
	// menu is the sidebar entry this permission opens; "" opens none.
	menu     httpapi.MenuCode
	grantees []Grantee
	// widened overrides the reach of a grantee for this permission only.
	widened map[Grantee]reach
}

func grant(menu httpapi.MenuCode, grantees ...Grantee) permissionDef {
	return permissionDef{menu: menu, grantees: grantees}
}

// reaching gives grantee g reach r for this permission instead of the
// grantee's own reach.
func (d permissionDef) reaching(g Grantee, r reach) permissionDef {
	d.widened = map[Grantee]reach{g: r}
	return d
}

// reachOf is how far grantee g sees rows through this permission.
func (d permissionDef) reachOf(g Grantee) reach {
	if r, ok := d.widened[g]; ok {
		return r
	}
	return g.reach()
}

// matrix is the RBAC matrix of docs/06-modules.md#rbac, the only place
// that says who holds what. Change the document and this table together.
//
//	| Menu          | Super Admin | HR Admin           | Payroll Admin          | Atasan          | Karyawan        |
//	| Beranda       | Dashboard HR| Dashboard HR       | Dashboard HR           | + ringkasan tim | Beranda         |
//	| Karyawan      | Penuh       | Penuh              | Lihat, gaji            | Lihat tim       | -               |
//	| Organisasi    | Penuh       | Penuh              | Lihat                  | Bagan tim       | Bagan tim       |
//	| Absensi       | Penuh       | Penuh              | Lihat rekap            | Rekap tim       | Clock-in, sendiri|
//	| Cuti & lembur | Penuh       | Penuh              | Lihat disetujui (T03)  | Setujui tim     | Ajukan, sendiri |
//	| Payroll       | Penuh       | -                  | Penuh (run: entitas)   | -               | Slip sendiri    |
//	| Laporan       | Semua       | HR (tanpa gaji)    | Payroll & pajak        | Tim             | -               |
//	| Pengaturan    | Penuh+users | Kehadiran & cuti   | Komponen gaji          | -               | -               |
//	| Log audit     | Lihat       | -                  | -                      | -               | -               |
//
// Salary amounts are for Super Admin and Payroll Admin only, reading and
// writing, although Payroll Admin only views the Karyawan menu. Personal
// documents and revealing NIK, NPWP and bank account numbers are for Super
// Admin and HR Admin only (#19). Every grant reaches the grantee's rows
// (Subject.Filter): the org chart shows Karyawan their own team (#18).
var matrix = map[Permission]permissionDef{
	MeHome:       grant(httpapi.MenuCodeHome, Self),
	MeClockIn:    grant(httpapi.MenuCodeClockIn, Self),
	MeAttendance: grant(httpapi.MenuCodeMyAttendance, Self),
	MeLeave:      grant(httpapi.MenuCodeMyLeave, Self),
	MePayslips:   grant(httpapi.MenuCodeMyPayslips, Self),
	MeProfile:    grant(httpapi.MenuCodeMyProfile, Self),

	DashboardHR:   grant(httpapi.MenuCodeHrDashboard, SuperAdmin, HRAdmin, PayrollAdmin),
	DashboardTeam: grant("", Manager),

	EmployeesView:          grant(httpapi.MenuCodeEmployees, SuperAdmin, HRAdmin, PayrollAdmin, Manager),
	EmployeesManage:        grant(httpapi.MenuCodeEmployees, SuperAdmin, HRAdmin),
	EmployeeDocumentsView:  grant(httpapi.MenuCodeEmployees, SuperAdmin, HRAdmin),
	EmployeeIdentityReveal: grant(httpapi.MenuCodeEmployees, SuperAdmin, HRAdmin),
	EmployeeSalaryView:     grant(httpapi.MenuCodeEmployees, SuperAdmin, PayrollAdmin),
	EmployeeSalaryManage:   grant(httpapi.MenuCodeEmployees, SuperAdmin, PayrollAdmin),

	// Atasan sees the direct team, Karyawan their own team (#18); a manager
	// who is also an employee gets both.
	OrganizationChart: grant(httpapi.MenuCodeOrganization, SuperAdmin, HRAdmin, PayrollAdmin, Manager, Employee).
		reaching(Employee, reachCircle),
	// Structure (entities, branches) within scope; Atasan and Karyawan
	// have the chart only (#18).
	OrganizationView:   grant(httpapi.MenuCodeOrganization, SuperAdmin, HRAdmin, PayrollAdmin),
	OrganizationManage: grant(httpapi.MenuCodeOrganization, SuperAdmin, HRAdmin),
	// Grade salary ranges are salary amounts: Super Admin and Payroll Admin
	// only, like salaries themselves (#19).
	OrganizationGradeSalaryView:   grant(httpapi.MenuCodeOrganization, SuperAdmin, PayrollAdmin),
	OrganizationGradeSalaryManage: grant(httpapi.MenuCodeOrganization, SuperAdmin, PayrollAdmin),

	AttendanceView:   grant(httpapi.MenuCodeAttendanceRecap, SuperAdmin, HRAdmin, PayrollAdmin, Manager),
	AttendanceManage: grant(httpapi.MenuCodeAttendanceRecap, SuperAdmin, HRAdmin),

	// Payroll Admin does not approve and has no Persetujuan menu; approved
	// leave and overtime reach it on T03 Rekap kehadiran (#20).
	LeaveView:         grant("", SuperAdmin, HRAdmin, Manager),
	LeaveApprovedView: grant(httpapi.MenuCodeAttendanceRecap, SuperAdmin, PayrollAdmin),
	LeaveManage:       grant("", SuperAdmin, HRAdmin),
	ApprovalsDecide:   grant(httpapi.MenuCodeApprovals, SuperAdmin, HRAdmin, Manager),

	PayrollView:   grant(httpapi.MenuCodePayroll, SuperAdmin, PayrollAdmin),
	PayrollManage: grant(httpapi.MenuCodePayroll, SuperAdmin, PayrollAdmin),

	ReportsHR:      grant(httpapi.MenuCodeReports, SuperAdmin, HRAdmin),
	ReportsPayroll: grant(httpapi.MenuCodeReports, SuperAdmin, PayrollAdmin),
	ReportsTeam:    grant(httpapi.MenuCodeReports, SuperAdmin, Manager),

	SettingsCompany:          grant(httpapi.MenuCodeSettings, SuperAdmin),
	SettingsUsers:            grant(httpapi.MenuCodeSettings, SuperAdmin),
	SettingsAttendanceLeave:  grant(httpapi.MenuCodeSettings, SuperAdmin, HRAdmin),
	SettingsSalaryComponents: grant(httpapi.MenuCodeSettings, SuperAdmin, PayrollAdmin),

	AuditLogView: grant(httpapi.MenuCodeAuditLog, SuperAdmin),
}

// meMenu is the sidebar order of the "Saya" group.
var meMenu = []httpapi.MenuCode{
	httpapi.MenuCodeHome, httpapi.MenuCodeClockIn, httpapi.MenuCodeMyAttendance,
	httpapi.MenuCodeMyLeave, httpapi.MenuCodeMyPayslips, httpapi.MenuCodeMyProfile,
}

// workMenu is the sidebar order of the "Area kerja" group.
var workMenu = []httpapi.MenuCode{
	httpapi.MenuCodeHrDashboard, httpapi.MenuCodeEmployees, httpapi.MenuCodeOrganization,
	httpapi.MenuCodeAttendanceRecap, httpapi.MenuCodeApprovals, httpapi.MenuCodePayroll,
	httpapi.MenuCodeReports, httpapi.MenuCodeSettings, httpapi.MenuCodeAuditLog,
}

// Menu returns the sidebar entries of the subject in sidebar order: a menu
// is listed when the subject holds any permission that opens it ("Lihat"
// included), so the menu and the enforcement come from the same matrix.
// The "Saya" group needs a linked employee because its permissions are
// granted to Self.
func (s Subject) Menu() []httpapi.MenuItem {
	open := map[httpapi.MenuCode]bool{}
	for p, def := range matrix {
		if def.menu != "" && s.Can(p) {
			open[def.menu] = true
		}
	}
	items := []httpapi.MenuItem{}
	for _, c := range meMenu {
		if open[c] {
			items = append(items, httpapi.MenuItem{Code: c, Group: httpapi.MenuItemGroupMe})
		}
	}
	for _, c := range workMenu {
		if open[c] {
			items = append(items, httpapi.MenuItem{Code: c, Group: httpapi.MenuItemGroupWork})
		}
	}
	return items
}
