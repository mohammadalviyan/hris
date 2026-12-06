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

	EmployeesView         Permission = "employees.view"
	EmployeesManage       Permission = "employees.manage"
	EmployeeDocumentsView Permission = "employees.documents.view" // personal documents; Payroll Admin sees employees without them
	EmployeeSalaryView    Permission = "employees.salary.view"
	EmployeeSalaryManage  Permission = "employees.salary.manage"

	OrganizationChart  Permission = "organization.chart" // org chart ("Lihat bagan")
	OrganizationView   Permission = "organization.view"  // entities, branches, departments, positions, grades
	OrganizationManage Permission = "organization.manage"

	AttendanceView   Permission = "attendance.view" // T03 rekap kehadiran
	AttendanceManage Permission = "attendance.manage"

	LeaveView       Permission = "leave.view" // leave and overtime of others
	LeaveManage     Permission = "leave.manage"
	ApprovalsDecide Permission = "approvals.decide" // C04: approve or reject leave, overtime, attendance corrections

	PayrollView   Permission = "payroll.view"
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
}

func grant(menu httpapi.MenuCode, grantees ...Grantee) permissionDef {
	return permissionDef{menu: menu, grantees: grantees}
}

// matrix is the RBAC matrix of docs/06-modules.md#rbac, the only place
// that says who holds what. Change the document and this table together.
//
//	| Menu          | Super Admin | HR Admin           | Payroll Admin      | Atasan          | Karyawan        |
//	| Beranda       | Dashboard HR| Dashboard HR       | Dashboard HR       | + ringkasan tim | Beranda         |
//	| Karyawan      | Penuh       | Penuh              | Lihat tanpa dokumen| Lihat tim       | -               |
//	| Organisasi    | Penuh       | Penuh              | Lihat              | Lihat           | Lihat bagan     |
//	| Absensi       | Penuh       | Penuh              | Lihat rekap        | Rekap tim       | Clock-in, sendiri|
//	| Cuti & lembur | Penuh       | Penuh              | Lihat              | Setujui tim     | Ajukan, sendiri |
//	| Payroll       | Penuh       | -                  | Penuh              | -               | Slip sendiri    |
//	| Laporan       | Semua       | HR (tanpa gaji)    | Payroll & pajak    | Tim             | -               |
//	| Pengaturan    | Penuh+users | Kehadiran & cuti   | Komponen gaji      | -               | -               |
//	| Log audit     | Lihat       | -                  | -                  | -               | -               |
//
// Salary amounts are for Super Admin and Payroll Admin only, reading and
// writing, although Payroll Admin only views the Karyawan menu.
var matrix = map[Permission]permissionDef{
	MeHome:       grant(httpapi.MenuCodeHome, Self),
	MeClockIn:    grant(httpapi.MenuCodeClockIn, Self),
	MeAttendance: grant(httpapi.MenuCodeMyAttendance, Self),
	MeLeave:      grant(httpapi.MenuCodeMyLeave, Self),
	MePayslips:   grant(httpapi.MenuCodeMyPayslips, Self),
	MeProfile:    grant(httpapi.MenuCodeMyProfile, Self),

	DashboardHR:   grant(httpapi.MenuCodeHrDashboard, SuperAdmin, HRAdmin, PayrollAdmin),
	DashboardTeam: grant("", Manager),

	EmployeesView:         grant(httpapi.MenuCodeEmployees, SuperAdmin, HRAdmin, PayrollAdmin, Manager),
	EmployeesManage:       grant(httpapi.MenuCodeEmployees, SuperAdmin, HRAdmin),
	EmployeeDocumentsView: grant(httpapi.MenuCodeEmployees, SuperAdmin, HRAdmin),
	EmployeeSalaryView:    grant(httpapi.MenuCodeEmployees, SuperAdmin, PayrollAdmin),
	EmployeeSalaryManage:  grant(httpapi.MenuCodeEmployees, SuperAdmin, PayrollAdmin),

	OrganizationChart:  grant(httpapi.MenuCodeOrganization, SuperAdmin, HRAdmin, PayrollAdmin, Manager, Employee),
	OrganizationView:   grant(httpapi.MenuCodeOrganization, SuperAdmin, HRAdmin, PayrollAdmin, Manager),
	OrganizationManage: grant(httpapi.MenuCodeOrganization, SuperAdmin, HRAdmin),

	AttendanceView:   grant(httpapi.MenuCodeAttendanceRecap, SuperAdmin, HRAdmin, PayrollAdmin, Manager),
	AttendanceManage: grant(httpapi.MenuCodeAttendanceRecap, SuperAdmin, HRAdmin),

	// Payroll Admin's "Lihat" on Cuti & lembur has no screen of its own:
	// C04 Persetujuan is for Atasan and HR (docs/07-ui-screens.md).
	LeaveView:       grant("", SuperAdmin, HRAdmin, PayrollAdmin, Manager),
	LeaveManage:     grant("", SuperAdmin, HRAdmin),
	ApprovalsDecide: grant(httpapi.MenuCodeApprovals, SuperAdmin, HRAdmin, Manager),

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
