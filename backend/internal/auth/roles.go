package auth

import (
	"slices"

	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// Role codes (roles.code). The permissions of each role are in
// internal/rbac (matrix.go).
const (
	RoleSuperAdmin   = string(rbac.SuperAdmin)
	RoleHRAdmin      = string(rbac.HRAdmin)
	RolePayrollAdmin = string(rbac.PayrollAdmin)
	RoleEmployee     = string(rbac.Employee)
)

// requiresMFA reports whether any of roles must use TOTP 2FA: Super Admin,
// HR Admin and Payroll Admin (docs/06-modules.md#auth).
func requiresMFA(roles []string) bool {
	return slices.ContainsFunc(roles, func(r string) bool {
		return r == RoleSuperAdmin || r == RoleHRAdmin || r == RolePayrollAdmin
	})
}
