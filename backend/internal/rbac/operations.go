package rbac

// Authentication is the session an operation needs.
type Authentication int

const (
	// AuthComplete needs a session that passed every factor. It is the
	// default, also for requests that match no operation.
	AuthComplete Authentication = iota
	// AuthPending accepts a session still waiting for 2FA.
	AuthPending
	// AuthPublic needs no session; one is still resolved when present.
	AuthPublic
)

// Rule is what an operation needs: a session and, for most operations, a
// permission. Build it with Public, PendingSession, SignedIn or Require.
type Rule struct {
	auth Authentication
	// checked means the caller needs one of anyOf; an empty anyOf then
	// grants nothing. Unchecked rules (public or own-account operations)
	// need no permission.
	checked bool
	anyOf   []Permission
	// subject loads the caller's Subject for an unchecked rule
	// (SignedInSubject).
	subject bool
}

var (
	// Public needs no session (login, password reset, healthz).
	Public = Rule{auth: AuthPublic}
	// PendingSession accepts a session waiting for 2FA (the 2FA steps).
	PendingSession = Rule{auth: AuthPending}
	// SignedIn needs a complete session and no permission: operations on
	// the caller's own account (GET /auth/me, recovery codes).
	SignedIn = Rule{auth: AuthComplete}
	// SignedInSubject needs a complete session and no permission, like
	// SignedIn, but loads the caller's Subject so the service can narrow
	// rows by scope and employee (GET /holidays: company holidays of the
	// entities the caller sees).
	SignedInSubject = Rule{auth: AuthComplete, subject: true}
)

// Require needs a complete session and at least one of perms. Pass the
// permission of the action; list several only when any of them is enough
// (the service then narrows the rows with Subject.Filter).
func Require(perms ...Permission) Rule {
	if len(perms) == 0 {
		panic("rbac: Require needs a permission")
	}
	return Rule{auth: AuthComplete, checked: true, anyOf: perms}
}

// Authentication returns the session the rule needs.
func (r Rule) Authentication() Authentication { return r.auth }

// Checked reports whether the rule needs a permission, so the caller's
// Subject must be loaded.
func (r Rule) Checked() bool { return r.checked }

// NeedsSubject reports whether the caller's Subject must be loaded: for
// checked rules and SignedInSubject.
func (r Rule) NeedsSubject() bool { return r.checked || r.subject }

// Permissions returns the permissions of which the caller needs one.
func (r Rule) Permissions() []Permission { return r.anyOf }

// Allows reports whether s may call an operation with rule r.
func (r Rule) Allows(s Subject) bool {
	if !r.checked {
		return true
	}
	for _, p := range r.anyOf {
		if s.Can(p) {
			return true
		}
	}
	return false
}

// operations maps every operation of backend/api/openapi.yaml to its rule.
// Keys are operation names as the generated code spells them: the
// operationId in PascalCase with Go initialisms, which is also the method
// of httpapi.StrictServerInterface (operationId getMe → GetMe). Deny by
// default: an operation missing here is refused with 403 after
// authentication, and TestEveryOperationHasARule fails. A new operation
// adds its line here in the same change as the contract.
var operations = map[string]Rule{
	// system
	"GetHealthz": Public,

	// auth (HRIS-004)
	"GetAuthTenant":           Public,
	"Login":                   Public,
	"Logout":                  Public,
	"ForgotPassword":          Public,
	"ResetPassword":           Public,
	"VerifyTwoFactor":         PendingSession,
	"SetupTwoFactor":          PendingSession,
	"EnableTwoFactor":         PendingSession,
	"RegenerateRecoveryCodes": SignedIn,
	"GetMe":                   SignedIn,

	// organization (HRIS-007). Entities and branches are narrowed to the
	// caller's scope in internal/org; departments, positions and grades are
	// tenant-wide reference lists (decision #18).
	"GetTenant":    Require(SettingsCompany, OrganizationView),
	"UpdateTenant": Require(SettingsCompany),
	"ListEntities": Require(OrganizationView),
	"GetEntity":    Require(OrganizationView),
	// Creating an entity stays with Super Admin until the user decides
	// whether a scoped HR Admin may (docs/08-open-questions.md).
	"CreateEntity":     Require(SettingsCompany),
	"UpdateEntity":     Require(OrganizationManage),
	"RevealEntity":     Require(OrganizationManage),
	"ListBranches":     Require(OrganizationView),
	"GetBranch":        Require(OrganizationView),
	"CreateBranch":     Require(OrganizationManage),
	"UpdateBranch":     Require(OrganizationManage),
	"DeleteBranch":     Require(OrganizationManage),
	"ListDepartments":  Require(OrganizationView),
	"CreateDepartment": Require(OrganizationManage),
	"UpdateDepartment": Require(OrganizationManage),
	"DeleteDepartment": Require(OrganizationManage),
	"ListPositions":    Require(OrganizationView),
	"CreatePosition":   Require(OrganizationManage),
	"UpdatePosition":   Require(OrganizationManage),
	"DeletePosition":   Require(OrganizationManage),
	"ListGrades":       Require(OrganizationView),
	"CreateGrade":      Require(OrganizationManage),
	// The service checks each field: name needs OrganizationManage, the
	// salary range OrganizationGradeSalaryManage.
	"UpdateGrade":        Require(OrganizationManage, OrganizationGradeSalaryManage),
	"DeleteGrade":        Require(OrganizationManage),
	"ListMinWageRegions": Require(OrganizationView),
	"GetOrgChart":        Require(OrganizationChart),

	// employees (HRIS-008). internal/employee narrows every read and write
	// to Subject.Filter of the same permission: Super Admin all, admins
	// their scope, Atasan the direct team. Masked identity fields and
	// documents are for Super Admin and HR Admin (#19), salaries for Super
	// Admin and Payroll Admin (#11).
	"ListEmployees":                    Require(EmployeesView),
	"CreateEmployee":                   Require(EmployeesManage),
	"GetEmployee":                      Require(EmployeesView),
	"UpdateEmployee":                   Require(EmployeesManage),
	"RevealEmployee":                   Require(EmployeeIdentityReveal),
	"ListEmployeeJobs":                 Require(EmployeesView),
	"CreateEmployeeJob":                Require(EmployeesManage),
	"ListEmployeeContracts":            Require(EmployeesView),
	"CreateEmployeeContract":           Require(EmployeesManage),
	"DownloadEmployeeContractDocument": Require(EmployeeDocumentsView),
	"GetEmployeeFamily":                Require(EmployeesView),
	"ReplaceEmployeeFamily":            Require(EmployeesManage),
	"GetEmployeeTaxProfile":            Require(EmployeesView),
	"SetEmployeeTaxProfile":            Require(EmployeesManage),
	"GetEmployeeBpjs":                  Require(EmployeesView),
	"SetEmployeeBpjs":                  Require(EmployeesManage),
	"ListEmployeeBankAccounts":         Require(EmployeesView),
	"CreateEmployeeBankAccount":        Require(EmployeesManage),
	"UpdateEmployeeBankAccount":        Require(EmployeesManage),
	"DeleteEmployeeBankAccount":        Require(EmployeesManage),
	// Uploads for documents also need EmployeeDocumentsView (checked in the
	// service); Super Admin and HR Admin hold both.
	"CreateEmployeeUpload":     Require(EmployeesManage),
	"ListEmployeeDocuments":    Require(EmployeeDocumentsView),
	"CreateEmployeeDocument":   Require(EmployeesManage),
	"DeleteEmployeeDocument":   Require(EmployeesManage),
	"DownloadEmployeeDocument": Require(EmployeeDocumentsView),
	"GetEmployeeSalary":        Require(EmployeeSalaryView),
	"CreateEmployeeSalary":     Require(EmployeeSalaryManage),
	// History follows the employee detail; the service drops salary and
	// document entries for callers without those permissions.
	"ListEmployeeHistory": Require(EmployeesView),
	// K03 drafts (HRIS-011): for those who fill the add/edit form. Each
	// draft is private to its owner (others get 404, Super Admin too); the
	// salary step inside a draft needs EmployeeSalaryManage (service).
	"ListEmployeeDrafts":  Require(EmployeesManage),
	"CreateEmployeeDraft": Require(EmployeesManage),
	"GetEmployeeDraft":    Require(EmployeesManage),
	"UpdateEmployeeDraft": Require(EmployeesManage),
	"DeleteEmployeeDraft": Require(EmployeesManage),
	// K04 CSV import (HRIS-012): same audience as POST /employees. Each
	// import is private to its uploader (others get 404, Super Admin too).
	// Rows outside the caller's scope are invalid rows, not 403; salary
	// columns need EmployeeSalaryManage (service).
	"GetEmployeeImportTemplate": Require(EmployeesManage),
	"CreateEmployeeImport":      Require(EmployeesManage),
	"GetEmployeeImport":         Require(EmployeesManage),
	"DeleteEmployeeImport":      Require(EmployeesManage),
	"SetEmployeeImportMapping":  Require(EmployeesManage),
	"CommitEmployeeImport":      Require(EmployeesManage),

	// attendance settings (HRIS-014): S02/S03 for Super Admin and HR Admin.
	// Work schedules are a tenant-wide reference list; policies follow the
	// caller's branch scope and company holidays the entity scope
	// (internal/attendance). The holiday calendar is for every signed-in
	// user (leave form, team calendar, clock-in).
	"ListWorkSchedules":         Require(SettingsAttendanceLeave),
	"CreateWorkSchedule":        Require(SettingsAttendanceLeave),
	"UpdateWorkSchedule":        Require(SettingsAttendanceLeave),
	"DeleteWorkSchedule":        Require(SettingsAttendanceLeave),
	"ListAttendancePolicies":    Require(SettingsAttendanceLeave),
	"GetBranchAttendancePolicy": Require(SettingsAttendanceLeave),
	"SetBranchAttendancePolicy": Require(SettingsAttendanceLeave),
	"ListHolidays":              SignedInSubject,
	"ListCompanyHolidays":       Require(SettingsAttendanceLeave),
	"CreateCompanyHoliday":      Require(SettingsAttendanceLeave),
	"DeleteCompanyHoliday":      Require(SettingsAttendanceLeave),

	// biometric consent and face enrollment (HRIS-015, T04): the caller's
	// own linked employee only (Self), so a user without one gets 403.
	"GetBiometricConsentText": Require(MeClockIn),
	"GrantConsent":            Require(MeClockIn),
	"RevokeBiometricConsent":  Require(MeClockIn),
	"CreateFaceEnrollment":    Require(MeClockIn),
	"GetFaceEnrollmentStatus": Require(MeClockIn),
}

// denyAll is the rule of an operation missing from operations: a complete
// session, then 403.
var denyAll = Rule{auth: AuthComplete, checked: true}

// RuleFor returns the rule of an operation (its name in the generated
// code, see operations). An unknown operation gets a rule that needs a
// complete session and grants nothing, so it ends in 403.
func RuleFor(operationID string) Rule {
	if r, ok := operations[operationID]; ok {
		return r
	}
	return denyAll
}
