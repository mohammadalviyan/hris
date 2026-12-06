package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

// fakeManagers answers Reporting from fixed maps, like the employee module
// will from employee_jobs in HRIS-008. It checks that it runs inside the
// request's tenant transaction.
type fakeManagers struct {
	managers  map[uuid.UUID]bool
	reportsTo map[uuid.UUID]uuid.UUID
	err       error
}

func (m fakeManagers) Reporting(ctx context.Context, tx pgx.Tx, employeeID uuid.UUID) (rbac.Reporting, error) {
	if tx == nil {
		return rbac.Reporting{}, errors.New("no transaction")
	}
	var tenantID string
	if err := tx.QueryRow(ctx, "SELECT current_setting('app.tenant_id')").Scan(&tenantID); err != nil || tenantID == "" {
		return rbac.Reporting{}, errors.New("not in a tenant transaction")
	}
	rep := rbac.Reporting{IsManager: m.managers[employeeID]}
	if mgr, ok := m.reportsTo[employeeID]; ok {
		rep.ReportsTo = &mgr
	}
	return rep, m.err
}

func (f *fixture) linkEmployee(userID uuid.UUID) uuid.UUID {
	f.t.Helper()
	emp := uuid.New()
	f.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(f.ctx(), "UPDATE users SET employee_id = $2 WHERE id = $1", userID, emp)
		return err
	})
	return emp
}

func TestSubjectDerivesManager(t *testing.T) {
	f := newFixture(t)
	bossID := f.createUser("atasan@uji.test", employeePassword, RoleEmployee)
	staffID := f.createUser("staf@uji.test", employeePassword, RoleEmployee)
	boss := f.linkEmployee(bossID)
	staff := f.linkEmployee(staffID)

	// Default resolver (until HRIS-008): nobody is a manager.
	sub, err := f.svc.Subject(f.ctx(), f.tenant, Principal{UserID: bossID})
	if err != nil {
		t.Fatal(err)
	}
	if sub.IsManager || sub.Can(rbac.EmployeesView) || sub.EmployeeID == nil || *sub.EmployeeID != boss {
		t.Errorf("default subject = %+v", sub)
	}

	f.svc.managers = fakeManagers{managers: map[uuid.UUID]bool{boss: true}, reportsTo: map[uuid.UUID]uuid.UUID{staff: boss}}
	sub, err = f.svc.Subject(f.ctx(), f.tenant, Principal{UserID: bossID})
	if err != nil {
		t.Fatal(err)
	}
	if !sub.IsManager || !sub.Can(rbac.ApprovalsDecide) || !slices.Equal(sub.Roles, []rbac.Grantee{rbac.Employee}) {
		t.Errorf("manager subject = %+v", sub)
	}
	if f := sub.Filter(rbac.EmployeesView); f.TeamOf == nil || *f.TeamOf != boss || f.All || f.Own != nil {
		t.Errorf("manager filter = %+v", f)
	}

	me, err := f.svc.Me(f.ctx(), f.tenant, Principal{UserID: bossID})
	if err != nil {
		t.Fatal(err)
	}
	var work []httpapi.MenuCode
	for _, it := range me.Menu {
		if it.Group == httpapi.MenuItemGroupWork {
			work = append(work, it.Code)
		}
	}
	if !me.IsManager || !slices.Equal(work, []httpapi.MenuCode{
		httpapi.MenuCodeEmployees, httpapi.MenuCodeOrganization, httpapi.MenuCodeAttendanceRecap,
		httpapi.MenuCodeApprovals, httpapi.MenuCodeReports,
	}) {
		t.Errorf("me is_manager %v, work menu %v", me.IsManager, work)
	}

	staffMe, err := f.svc.Me(f.ctx(), f.tenant, Principal{UserID: staffID})
	if err != nil {
		t.Fatal(err)
	}
	if staffMe.IsManager {
		t.Error("staff is a manager")
	}
	// The staff member's org chart reaches their own team: the boss, peers
	// under the boss, their own reports and themself (decision #18).
	staffSub, err := f.svc.Subject(f.ctx(), f.tenant, Principal{UserID: staffID})
	if err != nil {
		t.Fatal(err)
	}
	if staffSub.ReportsTo == nil || *staffSub.ReportsTo != boss {
		t.Errorf("staff reports to %v, want %v", staffSub.ReportsTo, boss)
	}
	if f := staffSub.Filter(rbac.OrganizationChart); f.ReportsTo == nil || *f.ReportsTo != boss ||
		f.TeamOf == nil || *f.TeamOf != staff || f.Own == nil || *f.Own != staff || f.All {
		t.Errorf("staff chart filter = %+v", f)
	}

	// A user without an employee record is never asked about.
	f.svc.managers = fakeManagers{err: errors.New("must not be called")}
	if _, err := f.svc.Subject(f.ctx(), f.tenant, Principal{UserID: f.adminID}); err != nil {
		t.Errorf("subject of the unlinked super admin: %v", err)
	}
	// Resolver failures are not swallowed.
	if _, err := f.svc.Subject(f.ctx(), f.tenant, Principal{UserID: bossID}); err == nil {
		t.Error("resolver error was ignored")
	}
}

func TestSubjectScopes(t *testing.T) {
	f := newFixture(t)
	hrID := f.createUser("hr@uji.test", employeePassword, RoleHRAdmin, RoleEmployee)
	f.linkEmployee(hrID)
	noScopeID := f.createUser("hr2@uji.test", employeePassword, RoleHRAdmin)
	entity, dept := uuid.New(), uuid.New()
	f.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(f.ctx(), `INSERT INTO user_scopes (tenant_id, user_id, scope_type, scope_id)
			VALUES ($1, $2, 'entity', $3), ($1, $2, 'department', $4)`, f.tenant.ID, hrID, entity, dept)
		return err
	})

	sub, err := f.svc.Subject(f.ctx(), f.tenant, Principal{UserID: hrID})
	if err != nil {
		t.Fatal(err)
	}
	if sub.Scope.All || !slices.Equal(sub.Scope.EntityIDs, []uuid.UUID{entity}) || !slices.Equal(sub.Scope.DepartmentIDs, []uuid.UUID{dept}) {
		t.Errorf("hr scope = %+v", sub.Scope)
	}
	if !sub.Can(rbac.EmployeesManage) || sub.Can(rbac.EmployeeSalaryView) {
		t.Error("hr admin permissions do not follow the matrix")
	}

	sub, err = f.svc.Subject(f.ctx(), f.tenant, Principal{UserID: noScopeID})
	if err != nil {
		t.Fatal(err)
	}
	if !sub.Scope.Empty() || !sub.Filter(rbac.EmployeesView).None() {
		t.Errorf("hr admin without user_scopes sees %+v", sub.Filter(rbac.EmployeesView))
	}

	f.activateAdmin(adminPassword)
	sub, err = f.svc.Subject(f.ctx(), f.tenant, Principal{UserID: f.adminID})
	if err != nil {
		t.Fatal(err)
	}
	if !sub.Scope.All || !sub.Filter(rbac.PayrollView).All {
		t.Errorf("super admin scope = %+v", sub.Scope)
	}
}

func TestLoadSubject(t *testing.T) {
	f := newFixture(t)
	id := f.createUser("budi@uji.test", employeePassword, RoleEmployee)
	h := NewHandler(f.svc)

	req := func(p *Principal) *http.Request {
		ctx := tenant.WithTenant(f.ctx(), f.tenant)
		if p != nil {
			ctx = WithPrincipal(ctx, *p)
		}
		return httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/x", nil)
	}
	sub, err := h.LoadSubject(req(&Principal{UserID: id}))
	if err != nil || sub.UserID != id || !slices.Equal(sub.Roles, []rbac.Grantee{rbac.Employee}) {
		t.Errorf("LoadSubject = %+v, %v", sub, err)
	}
	if _, err := h.LoadSubject(req(nil)); err == nil {
		t.Error("LoadSubject without a principal succeeded")
	}
	if _, err := h.LoadSubject(req(&Principal{UserID: id, Pending: PendingVerify})); err == nil {
		t.Error("LoadSubject with a pending session succeeded")
	}

	// Wired like cmd/api: an employee gets 403 for an operation outside
	// the role. The operation is set by hand because the contract has no
	// protected operation yet.
	ew := httpapi.NewErrorWriter(slog.New(slog.NewJSONHandler(io.Discard, nil)))
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r := req(&Principal{UserID: id})
	r = r.WithContext(httpapi.WithOperationID(r.Context(), "NotInTheContract"))
	rec := httptest.NewRecorder()
	rbac.Authorize(ew, h.LoadSubject)(next).ServeHTTP(rec, r)
	if rec.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403; body %s", rec.Code, rec.Body)
	}
}
