package auth

import (
	"slices"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

// Role codes (roles.code).
const (
	RoleSuperAdmin   = "super_admin"
	RoleHRAdmin      = "hr_admin"
	RolePayrollAdmin = "payroll_admin"
	RoleEmployee     = "employee"
)

// requiresMFA reports whether any of roles must use TOTP 2FA: Super Admin,
// HR Admin and Payroll Admin (docs/06-modules.md#auth).
func requiresMFA(roles []string) bool {
	return slices.ContainsFunc(roles, func(r string) bool {
		return r == RoleSuperAdmin || r == RoleHRAdmin || r == RolePayrollAdmin
	})
}

// myMenu is the "Saya" group: always shown to users linked to an employee.
var myMenu = []httpapi.MenuCode{
	httpapi.MenuCodeHome, httpapi.MenuCodeClockIn, httpapi.MenuCodeMyAttendance,
	httpapi.MenuCodeMyLeave, httpapi.MenuCodeMyPayslips, httpapi.MenuCodeMyProfile,
}

// workMenuOrder is the sidebar order of the "Area kerja" group.
var workMenuOrder = []httpapi.MenuCode{
	httpapi.MenuCodeHrDashboard, httpapi.MenuCodeEmployees, httpapi.MenuCodeOrganization,
	httpapi.MenuCodeAttendanceRecap, httpapi.MenuCodeApprovals, httpapi.MenuCodePayroll,
	httpapi.MenuCodeReports, httpapi.MenuCodeSettings, httpapi.MenuCodeAuditLog,
}

// workMenuByRole follows the RBAC matrix in docs/06-modules.md: a menu is
// listed when the role has any access to it ("Lihat" included). "Atasan"
// is not a stored role; it comes from is_manager.
var workMenuByRole = map[string][]httpapi.MenuCode{
	RoleSuperAdmin: workMenuOrder,
	RoleHRAdmin: {
		httpapi.MenuCodeHrDashboard, httpapi.MenuCodeEmployees, httpapi.MenuCodeOrganization,
		httpapi.MenuCodeAttendanceRecap, httpapi.MenuCodeApprovals, httpapi.MenuCodeReports,
		httpapi.MenuCodeSettings,
	},
	RolePayrollAdmin: {
		httpapi.MenuCodeHrDashboard, httpapi.MenuCodeEmployees, httpapi.MenuCodeOrganization,
		httpapi.MenuCodeAttendanceRecap, httpapi.MenuCodePayroll, httpapi.MenuCodeReports,
		httpapi.MenuCodeSettings,
	},
	RoleEmployee: {httpapi.MenuCodeOrganization},
}

var managerMenu = []httpapi.MenuCode{
	httpapi.MenuCodeEmployees, httpapi.MenuCodeOrganization, httpapi.MenuCodeAttendanceRecap,
	httpapi.MenuCodeApprovals, httpapi.MenuCodeReports,
}

// buildMenu returns the sidebar entries for a user, in sidebar order. HRIS-005
// enforces the same matrix on the endpoints.
func buildMenu(roles []string, isManager, hasEmployee bool) []httpapi.MenuItem {
	var items []httpapi.MenuItem
	if hasEmployee {
		for _, c := range myMenu {
			items = append(items, httpapi.MenuItem{Code: c, Group: httpapi.MenuItemGroupMe})
		}
	}
	allowed := map[httpapi.MenuCode]bool{}
	for _, r := range roles {
		for _, c := range workMenuByRole[r] {
			allowed[c] = true
		}
	}
	if isManager {
		for _, c := range managerMenu {
			allowed[c] = true
		}
	}
	for _, c := range workMenuOrder {
		if allowed[c] {
			items = append(items, httpapi.MenuItem{Code: c, Group: httpapi.MenuItemGroupWork})
		}
	}
	return items
}
