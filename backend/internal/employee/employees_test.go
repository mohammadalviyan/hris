package employee

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/oapi-codegen/nullable"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/org"
	"github.com/mohammadalviyan/hris/backend/internal/platform/dbtest"
)

func TestCreateEmployee(t *testing.T) {
	f := newFixture(t)
	in := f.employeeInput(person{name: "Ani Lestari", dept: &f.dept1})
	in.Job.PositionID, in.Job.GradeID = &f.position1, &f.grade1
	got, err := f.svc.CreateEmployee(f.ctx(), f.superAdmin(), in)
	if err != nil {
		t.Fatal(err)
	}
	if got.EmployeeNumber != "00001" || got.Status != httpapi.EmployeeStatusActive {
		t.Errorf("number, status = %s, %s; want 00001, active", got.EmployeeNumber, got.Status)
	}
	if want := in.Nik[:4] + "********" + in.Nik[12:]; got.NikMasked != want {
		t.Errorf("nik_masked = %s, want %s", got.NikMasked, want)
	}
	if got.CurrentJob == nil || got.CurrentJob.Branch.ID != f.branchNoRegion || got.CurrentJob.Position == nil ||
		got.CurrentJob.Position.Name != "Staf keuangan" || !got.CurrentJob.IsCurrent {
		t.Errorf("current job = %+v", got.CurrentJob)
	}
	if got.CurrentContract == nil || got.CurrentContract.Type != httpapi.ContractTypePkwtt {
		t.Errorf("current contract = %+v", got.CurrentContract)
	}
	if got.SalaryStatus == nil || *got.SalaryStatus != httpapi.SalaryStatusMissing || hasWarning(got.Warnings, httpapi.EmployeeWarningCodeSalaryMissing) == nil {
		t.Errorf("salary status = %v, warnings = %+v; want missing with a warning", got.SalaryStatus, got.Warnings)
	}
	for _, m := range []httpapi.EmployeeDetailMissingFields{
		httpapi.EmployeeDetailMissingFieldsTaxProfile, httpapi.EmployeeDetailMissingFieldsBpjs, httpapi.EmployeeDetailMissingFieldsBankAccount,
	} {
		if !hasMissing(got.MissingFields, m) {
			t.Errorf("missing_fields %v lacks %s", got.MissingFields, m)
		}
	}
	if a := got.Access; !a.Edit || !a.RevealIdentity || !a.ViewDocuments || !a.ViewSalary || !a.ManageSalary {
		t.Errorf("super admin access = %+v, want all", a)
	}
	if f.auditCount(ActionCreate, got.ID) != 1 || strings.Contains(f.auditJSON(ActionCreate, got.ID), in.Nik) {
		t.Errorf("create audit: %d rows, %s", f.auditCount(ActionCreate, got.ID), f.auditJSON(ActionCreate, got.ID))
	}

	// NIK is sealed at rest.
	var raw []byte
	f.tx(func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx(), "SELECT nik FROM employees WHERE id = $1", got.ID).Scan(&raw)
	})
	if bytes.Contains(raw, []byte(in.Nik)) {
		t.Error("nik stored in clear")
	}

	second := f.newEmployee(person{name: "Budi"})
	if second.EmployeeNumber != "00002" {
		t.Errorf("second number = %s, want 00002", second.EmployeeNumber)
	}

	t.Run("duplicates", func(t *testing.T) {
		dup := f.employeeInput(person{name: "Dup"})
		dup.Nik = in.Nik
		dup.Email = openapi_types.Email(strings.ToUpper(string(in.Email)))
		dup.EmployeeNumber = ptr("00001")
		_, err := f.svc.CreateEmployee(f.ctx(), f.superAdmin(), dup)
		wantField(t, err, "nik", httpapi.FieldCodeDuplicate)
		wantField(t, err, "email", httpapi.FieldCodeDuplicate)
		wantField(t, err, "employee_number", httpapi.FieldCodeDuplicate)
	})

	t.Run("job and contract rules", func(t *testing.T) {
		bad := f.employeeInput(person{name: "Salah"})
		bad.Job.BranchID = f.branch2 // belongs to entity2
		bad.Job.PositionID = &f.position1
		bad.Contract = httpapi.EmployeeInitialContract{Type: httpapi.ContractTypePkwt, StartDate: bad.JoinDate}
		_, err := f.svc.CreateEmployee(f.ctx(), f.superAdmin(), bad)
		wantField(t, err, "job.branch_id", httpapi.FieldCodeInvalid)
		wantField(t, err, "job.position_id", httpapi.FieldCodeInvalid)
		wantField(t, err, "contract.end_date", httpapi.FieldCodeRequired)
	})

	t.Run("outside the creator's scope", func(t *testing.T) {
		_, err := f.svc.CreateEmployee(f.ctx(), f.hrAdmin(entityScope(f.entity2)), f.employeeInput(person{name: "Luar"}))
		wantField(t, err, "job.entity_id", httpapi.FieldCodeInvalid)
	})
}

func TestUpdateEmployee(t *testing.T) {
	f := newFixture(t)
	e := f.newEmployee(person{name: "Citra", join: "2024-03-01"})
	sa := f.superAdmin()

	_, err := f.svc.UpdateEmployee(f.ctx(), sa, e.ID, httpapi.EmployeeUpdate{Status: ptr(httpapi.EmployeeStatusInactive)})
	wantField(t, err, "end_date", httpapi.FieldCodeRequired)

	// join_date cannot move past the first job.
	_, err = f.svc.UpdateEmployee(f.ctx(), sa, e.ID, httpapi.EmployeeUpdate{JoinDate: ptr(date("2024-04-01"))})
	wantField(t, err, "join_date", httpapi.FieldCodeInvalid)

	got, err := f.svc.UpdateEmployee(f.ctx(), sa, e.ID, httpapi.EmployeeUpdate{
		FullName: ptr("Citra Dewi"), Phone: nullable.NewNullableWithValue("08123"),
		Status: ptr(httpapi.EmployeeStatusInactive), EndDate: nullable.NewNullableWithValue(date("2026-06-30")),
		EndReason: nullable.NewNullableWithValue("Resign"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.FullName != "Citra Dewi" || got.Status != httpapi.EmployeeStatusInactive || got.EndDate == nil || got.Phone == nil {
		t.Errorf("updated = %+v", got)
	}
	got, err = f.svc.UpdateEmployee(f.ctx(), sa, e.ID, httpapi.EmployeeUpdate{
		Status: ptr(httpapi.EmployeeStatusActive), Phone: nullable.NewNullNullable[string](),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != httpapi.EmployeeStatusActive || got.EndDate != nil || got.EndReason != nil || got.Phone != nil {
		t.Errorf("reactivated = %+v", got)
	}
	if n := f.auditCount(ActionUpdate, e.ID); n != 2 {
		t.Errorf("update audits = %d, want 2", n)
	}
}

func TestListEmployees(t *testing.T) {
	f := newFixture(t)
	for _, n := range []string{"Dewi", "Agus", "Citra"} {
		f.newEmployee(person{name: n})
	}
	other := f.newEmployee(person{name: "Bayu", branch: f.branch2, entity: f.entity2, dept: &f.dept2})
	if _, err := f.svc.CreateSalary(f.ctx(), f.superAdmin(), other.ID, httpapi.SalaryAssignmentCreate{
		EffectiveFrom: date("2024-01-02"), BaseSalary: 9_000_000,
	}); err != nil {
		t.Fatal(err)
	}
	sa := f.superAdmin()

	page, err := f.svc.ListEmployees(f.ctx(), sa, httpapi.ListEmployeesParams{Limit: ptr(int32(3))})
	if err != nil {
		t.Fatal(err)
	}
	names := func(items []httpapi.EmployeeListItem) string {
		var s []string
		for _, i := range items {
			s = append(s, i.FullName)
		}
		return strings.Join(s, ",")
	}
	if names(page.Items) != "Agus,Bayu,Citra" || page.Total != 4 || page.NextCursor == nil {
		t.Fatalf("page 1 = %s total %d next %v", names(page.Items), page.Total, page.NextCursor)
	}
	page2, err := f.svc.ListEmployees(f.ctx(), sa, httpapi.ListEmployeesParams{Limit: ptr(int32(3)), Cursor: page.NextCursor})
	if err != nil {
		t.Fatal(err)
	}
	if names(page2.Items) != "Dewi" || page2.NextCursor != nil || page2.Total != 4 {
		t.Errorf("page 2 = %s total %d next %v", names(page2.Items), page2.Total, page2.NextCursor)
	}
	_, err = f.svc.ListEmployees(f.ctx(), sa, httpapi.ListEmployeesParams{Cursor: page.NextCursor, Q: ptr("x")})
	wantField(t, err, "cursor", httpapi.FieldCodeInvalid)

	desc, err := f.svc.ListEmployees(f.ctx(), sa, httpapi.ListEmployeesParams{Sort: ptr(httpapi.EmployeeSortMinusFullName)})
	if err != nil || names(desc.Items) != "Dewi,Citra,Bayu,Agus" {
		t.Errorf("sorted desc = %s, %v", names(desc.Items), err)
	}
	found, err := f.svc.ListEmployees(f.ctx(), sa, httpapi.ListEmployeesParams{Q: ptr("AGU")})
	if err != nil || names(found.Items) != "Agus" || found.Items[0].Entity == nil || found.Items[0].ContractType == nil {
		t.Errorf("search = %+v, %v", found.Items, err)
	}
	byEntity, err := f.svc.ListEmployees(f.ctx(), sa, httpapi.ListEmployeesParams{EntityID: &f.entity2})
	if err != nil || names(byEntity.Items) != "Bayu" {
		t.Errorf("entity filter = %s, %v", names(byEntity.Items), err)
	}

	// Salary status: payroll roles only.
	missing, err := f.svc.ListEmployees(f.ctx(), f.payrollAdmin(), httpapi.ListEmployeesParams{SalaryStatus: ptr(httpapi.SalaryStatusMissing)})
	if err != nil {
		t.Fatal(err)
	}
	if names(missing.Items) != "Agus,Citra,Dewi" || missing.Items[0].SalaryStatus == nil || *missing.Items[0].SalaryStatus != httpapi.SalaryStatusMissing {
		t.Errorf("salary missing = %s", names(missing.Items))
	}
	_, err = f.svc.ListEmployees(f.ctx(), f.hrAdmin(), httpapi.ListEmployeesParams{SalaryStatus: ptr(httpapi.SalaryStatusMissing)})
	wantError(t, err, http.StatusForbidden)
	hr, err := f.svc.ListEmployees(f.ctx(), f.hrAdmin(), httpapi.ListEmployeesParams{})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range hr.Items {
		if it.SalaryStatus != nil {
			t.Errorf("HR sees salary_status of %s", it.FullName)
		}
	}
}

// TestRoleReach covers the reach of each role on reads (decision #18 for
// the chart) and the scope filter on lists.
func TestRoleReach(t *testing.T) {
	f := newFixture(t)
	boss := f.newEmployee(person{name: "Maya Atasan", dept: &f.dept1})
	staff := f.newEmployee(person{name: "Andi Staf", dept: &f.dept1, manager: &boss.ID})
	peer := f.newEmployee(person{name: "Rina Rekan", dept: &f.dept1, manager: &boss.ID})
	far := f.newEmployee(person{name: "Bayu Jauh", branch: f.branch2, entity: f.entity2, dept: &f.dept2})

	ids := func(items []httpapi.EmployeeListItem) map[uuid.UUID]bool {
		m := map[uuid.UUID]bool{}
		for _, i := range items {
			m[i.ID] = true
		}
		return m
	}
	list := func(c Caller) map[uuid.UUID]bool {
		t.Helper()
		out, err := f.svc.ListEmployees(f.ctx(), c, httpapi.ListEmployeesParams{})
		if err != nil {
			t.Fatal(err)
		}
		if int(out.Total) != len(out.Items) {
			t.Errorf("total %d, items %d", out.Total, len(out.Items))
		}
		return ids(out.Items)
	}

	if got := list(f.superAdmin()); len(got) != 4 {
		t.Errorf("super admin sees %d, want 4", len(got))
	}
	hr2 := f.hrAdmin(entityScope(f.entity2))
	if got := list(hr2); len(got) != 1 || !got[far.ID] {
		t.Errorf("HR of entity2 sees %v, want only Bayu", got)
	}
	if _, err := f.svc.GetEmployee(f.ctx(), hr2, staff.ID); err == nil {
		t.Error("HR of entity2 reads an employee of entity1")
	} else {
		wantError(t, err, http.StatusNotFound)
	}
	pay1 := f.payrollAdmin(branchScope(f.branchNoRegion))
	if got := list(pay1); len(got) != 3 || got[far.ID] {
		t.Errorf("payroll of branch sees %v, want the 3 of entity1", got)
	}

	// Atasan: the direct team only, read-only, no identity or salary.
	bossUser := f.employeeUser(boss.ID)
	if !bossUser.Subject.IsManager {
		t.Fatal("Directory did not mark the boss as manager")
	}
	if got := list(bossUser); len(got) != 2 || !got[staff.ID] || !got[peer.ID] {
		t.Errorf("atasan sees %v, want staff and peer", got)
	}
	d, err := f.svc.GetEmployee(f.ctx(), bossUser, staff.ID)
	if err != nil {
		t.Fatal(err)
	}
	if a := d.Access; a.Edit || a.RevealIdentity || a.ViewDocuments || a.ViewSalary || a.ManageSalary || d.SalaryStatus != nil {
		t.Errorf("atasan access = %+v, salary %v", a, d.SalaryStatus)
	}
	_, err = f.svc.GetEmployee(f.ctx(), bossUser, far.ID)
	wantError(t, err, http.StatusNotFound)
	_, err = f.svc.CreateJob(f.ctx(), bossUser, staff.ID, httpapi.EmployeeJobCreate{
		EffectiveFrom: date("2026-01-01"), EntityID: f.entity1, BranchID: f.branchNoRegion, WorkPattern: httpapi.WorkPatternN5Day,
	})
	wantError(t, err, http.StatusNotFound)

	// HR reads but never sees salary; payroll reads salary.
	hrAll := f.hrAdmin()
	d, err = f.svc.GetEmployee(f.ctx(), hrAll, staff.ID)
	if err != nil || d.Access.ViewSalary || !d.Access.RevealIdentity || d.SalaryStatus != nil {
		t.Errorf("HR detail access = %+v, salary %v, %v", d.Access, d.SalaryStatus, err)
	}
	d, err = f.svc.GetEmployee(f.ctx(), pay1, staff.ID)
	if err != nil || !d.Access.ViewSalary || d.Access.RevealIdentity || d.Access.ViewDocuments || d.Access.Edit {
		t.Errorf("payroll detail access = %+v, %v", d.Access, err)
	}

	// Reporting line of the auth hook.
	f.tx(func(tx pgx.Tx) error {
		rep, err := NewDirectory().Reporting(f.ctx(), tx, staff.ID)
		if err != nil {
			return err
		}
		if rep.IsManager || rep.ReportsTo == nil || *rep.ReportsTo != boss.ID {
			t.Errorf("staff reporting = %+v, want reports to boss", rep)
		}
		return nil
	})

	t.Run("org chart reach", func(t *testing.T) {
		chart := func(c Caller, entity *uuid.UUID) map[uuid.UUID]bool {
			t.Helper()
			nodes, err := f.org.OrgChart(f.ctx(), org.Caller{Tenant: f.ten, Subject: c.Subject}, entity, nil)
			if err != nil {
				t.Fatal(err)
			}
			m := map[uuid.UUID]bool{}
			for _, n := range nodes {
				m[n.ID] = true
				if n.ID == staff.ID && (n.ManagerID == nil || *n.ManagerID != boss.ID || n.BranchName == nil || n.DepartmentName == nil) {
					t.Errorf("staff node = %+v", n)
				}
			}
			return m
		}
		if got := chart(f.superAdmin(), nil); len(got) != 4 {
			t.Errorf("super admin chart = %d nodes, want 4", len(got))
		}
		if got := chart(f.superAdmin(), &f.entity2); len(got) != 1 || !got[far.ID] {
			t.Errorf("entity2 picker = %v", got)
		}
		if got := chart(hr2, nil); len(got) != 1 || !got[far.ID] {
			t.Errorf("HR entity2 chart = %v", got)
		}
		// Karyawan: own manager, own peers and self; not other branches.
		if got := chart(f.employeeUser(staff.ID), nil); !got[boss.ID] || !got[staff.ID] || !got[peer.ID] || got[far.ID] {
			t.Errorf("staff chart = %v", got)
		}
		if got := chart(bossUser, nil); !got[staff.ID] || !got[peer.ID] || got[far.ID] {
			t.Errorf("atasan chart = %v", got)
		}
	})

	t.Run("org deletes with active employees", func(t *testing.T) {
		oc := org.Caller{Tenant: f.ten, Subject: f.superAdmin().Subject}
		wantError(t, f.org.DeleteBranch(f.ctx(), oc, f.branch2), http.StatusConflict)
		wantError(t, f.org.DeleteDepartment(f.ctx(), oc, f.dept2), http.StatusConflict)
		// A branch nobody works in still goes.
		if err := f.org.DeleteBranch(f.ctx(), oc, f.branchNoAmount); err != nil {
			t.Errorf("delete empty branch: %v", err)
		}
		var n int
		f.tx(func(tx pgx.Tx) error {
			var err error
			n, err = NewDirectory().ActiveInDepartment(f.ctx(), tx, f.dept1)
			return err
		})
		if n != 3 {
			t.Errorf("active in dept1 = %d, want 3", n)
		}
	})
}

// TestHistory: a job or salary change adds a dated row; the old rows stay.
func TestHistory(t *testing.T) {
	f := newFixture(t)
	a := f.newEmployee(person{name: "Eka", join: "2024-01-02", dept: &f.dept1})
	b := f.newEmployee(person{name: "Fajar", join: "2024-01-02"})
	sa := f.superAdmin()

	moved, err := f.svc.CreateJob(f.ctx(), sa, a.ID, httpapi.EmployeeJobCreate{
		EffectiveFrom: date("2025-07-01"), EntityID: f.entity2, BranchID: f.branch2, DepartmentID: &f.dept2,
		ManagerEmployeeID: &b.ID, WorkPattern: httpapi.WorkPatternN6Day,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !moved.IsCurrent || moved.Manager == nil || moved.Manager.ID != b.ID {
		t.Errorf("new job = %+v", moved)
	}
	future, err := f.svc.CreateJob(f.ctx(), sa, a.ID, httpapi.EmployeeJobCreate{
		EffectiveFrom: dateOf(today().AddDate(1, 0, 0)), EntityID: f.entity1, BranchID: f.branch1, WorkPattern: httpapi.WorkPatternN5Day,
	})
	if err != nil {
		t.Fatal(err)
	}
	jobs, err := f.svc.ListJobs(f.ctx(), sa, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 3 || jobs[0].ID != future.ID || jobs[0].IsCurrent || jobs[1].ID != moved.ID || !jobs[1].IsCurrent || jobs[2].IsCurrent {
		t.Errorf("jobs = %+v", jobs)
	}
	d, _ := f.svc.GetEmployee(f.ctx(), sa, a.ID)
	if d.CurrentJob == nil || d.CurrentJob.ID != moved.ID {
		t.Errorf("current job = %+v, want the July 2025 row", d.CurrentJob)
	}
	if f.auditCount(ActionJobCreate, moved.ID) != 1 {
		t.Error("job create not audited")
	}

	job := func(from string, manager *uuid.UUID) httpapi.EmployeeJobCreate {
		return httpapi.EmployeeJobCreate{EffectiveFrom: date(from), EntityID: f.entity1, BranchID: f.branchNoRegion,
			ManagerEmployeeID: manager, WorkPattern: httpapi.WorkPatternN5Day}
	}
	_, err = f.svc.CreateJob(f.ctx(), sa, a.ID, job("2025-07-01", nil))
	wantField(t, err, "effective_from", httpapi.FieldCodeDuplicate)
	_, err = f.svc.CreateJob(f.ctx(), sa, a.ID, job("2023-12-31", nil))
	wantField(t, err, "effective_from", httpapi.FieldCodeInvalid)
	_, err = f.svc.CreateJob(f.ctx(), sa, a.ID, job("2025-08-01", &a.ID))
	wantField(t, err, "manager_employee_id", httpapi.FieldCodeInvalid)
	// b reporting to a would close a loop (a reports to b).
	_, err = f.svc.CreateJob(f.ctx(), sa, b.ID, job("2025-08-01", &a.ID))
	wantField(t, err, "manager_employee_id", httpapi.FieldCodeInvalid)

	// Salary history.
	for _, s := range []struct {
		from   string
		amount int64
	}{{"2024-01-02", 5_000_000}, {"2025-01-01", 6_000_000}, {"2099-01-01", 7_000_000}} {
		if _, err := f.svc.CreateSalary(f.ctx(), sa, b.ID, httpapi.SalaryAssignmentCreate{
			EffectiveFrom: date(s.from), BaseSalary: s.amount,
		}); err != nil {
			t.Fatal(err)
		}
	}
	sal, err := f.svc.GetSalary(f.ctx(), sa, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if sal.Current == nil || sal.Current.BaseSalary != 6_000_000 || len(sal.History) != 3 || sal.History[0].BaseSalary != 7_000_000 {
		t.Errorf("salary = %+v", sal)
	}
	_, err = f.svc.CreateSalary(f.ctx(), sa, b.ID, httpapi.SalaryAssignmentCreate{EffectiveFrom: date("2025-01-01"), BaseSalary: 1})
	wantField(t, err, "effective_from", httpapi.FieldCodeDuplicate)
	var raw []byte
	f.tx(func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx(), "SELECT base_salary FROM salary_assignments WHERE id = $1", sal.Current.ID).Scan(&raw)
	})
	if bytes.Contains(raw, []byte("6000000")) {
		t.Error("salary stored in clear")
	}
	if strings.Contains(f.auditJSON(ActionSalaryCreate, sal.Current.ID), "6000000") {
		t.Error("salary amount in the audit log")
	}

	// Tax profile history.
	for _, p := range []struct {
		from string
		ptkp httpapi.PtkpStatus
	}{{"2024-01-02", httpapi.PtkpStatusTK0}, {"2025-01-01", httpapi.PtkpStatusK1}} {
		if _, err := f.svc.SetTaxProfile(f.ctx(), sa, b.ID, httpapi.EmployeeTaxProfileSet{EffectiveFrom: date(p.from), PtkpStatus: p.ptkp}); err != nil {
			t.Fatal(err)
		}
	}
	tax, err := f.svc.GetTaxProfile(f.ctx(), sa, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if tax.Current == nil || tax.Current.PtkpStatus != httpapi.PtkpStatusK1 || tax.Current.TerCategory != "B" || len(tax.History) != 2 {
		t.Errorf("tax = %+v", tax)
	}
}

// TestSensitiveData: masking, reveal for Super Admin and HR Admin only,
// every reveal audited without the value.
func TestSensitiveData(t *testing.T) {
	f := newFixture(t)
	e := f.newEmployee(person{name: "Gita"})
	other := f.newEmployee(person{name: "Hadi"})
	sa := f.superAdmin()
	const npwp = "0123456789012345"

	if _, err := f.svc.SetTaxProfile(f.ctx(), sa, e.ID, httpapi.EmployeeTaxProfileSet{
		EffectiveFrom: date("2024-01-02"), PtkpStatus: httpapi.PtkpStatusTK0, Npwp: ptr(npwp),
	}); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.SetTaxProfile(f.ctx(), sa, other.ID, httpapi.EmployeeTaxProfileSet{
		EffectiveFrom: date("2024-01-02"), PtkpStatus: httpapi.PtkpStatusTK0, Npwp: ptr(npwp),
	})
	wantField(t, err, "npwp", httpapi.FieldCodeDuplicate)
	tax, _ := f.svc.GetTaxProfile(f.ctx(), sa, e.ID)
	if tax.Current == nil || tax.Current.NpwpMasked == nil || *tax.Current.NpwpMasked != "0123********2345" {
		t.Errorf("npwp masked = %+v", tax.Current)
	}

	acct, err := f.svc.CreateBankAccount(f.ctx(), sa, e.ID, httpapi.EmployeeBankAccountCreate{
		BankCode: "014", AccountNumber: "1234567890", AccountName: "Gita",
	})
	if err != nil {
		t.Fatal(err)
	}
	if acct.AccountNumberMasked != "******7890" || !acct.IsPrimary {
		t.Errorf("account = %+v", acct)
	}

	hr := f.hrAdmin()
	for _, c := range []struct {
		req  httpapi.EmployeeRevealRequest
		want string
	}{
		{httpapi.EmployeeRevealRequest{Field: httpapi.EmployeeRevealRequestFieldNpwp}, npwp},
		{httpapi.EmployeeRevealRequest{Field: httpapi.EmployeeRevealRequestFieldBankAccount, BankAccountID: &acct.ID}, "1234567890"},
	} {
		got, err := f.svc.Reveal(f.ctx(), hr, e.ID, c.req)
		if err != nil || got.Value == nil || *got.Value != c.want {
			t.Errorf("reveal %s = %+v, %v", c.req.Field, got, err)
		}
	}
	nik, err := f.svc.Reveal(f.ctx(), sa, e.ID, httpapi.EmployeeRevealRequest{Field: httpapi.EmployeeRevealRequestFieldNik})
	if err != nil || nik.Value == nil || len(*nik.Value) != 16 || !strings.HasSuffix(e.NikMasked, (*nik.Value)[12:]) {
		t.Errorf("reveal nik = %+v, %v", nik, err)
	}
	_, err = f.svc.Reveal(f.ctx(), hr, e.ID, httpapi.EmployeeRevealRequest{Field: httpapi.EmployeeRevealRequestFieldBankAccount})
	wantField(t, err, "bank_account_id", httpapi.FieldCodeRequired)
	_, err = f.svc.Reveal(f.ctx(), f.hrAdmin(entityScope(f.entity2)), e.ID, httpapi.EmployeeRevealRequest{Field: httpapi.EmployeeRevealRequestFieldNik})
	wantError(t, err, http.StatusNotFound)

	if n := f.auditCount(ActionReveal, e.ID); n != 3 {
		t.Errorf("reveal audits = %d, want 3", n)
	}
	var leaked int
	f.tx(func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx(), `SELECT count(*) FROM audit_logs WHERE tenant_id = $1
			AND (coalesce(after::text, '') || coalesce(before::text, '')) ~ ($2 || '|1234567890|' || $3)`,
			f.ten.ID, npwp, *nik.Value).Scan(&leaked)
	})
	if leaked != 0 {
		t.Errorf("%d audit rows carry a clear NIK, NPWP or account number", leaked)
	}
}

func TestBankAccounts(t *testing.T) {
	f := newFixture(t)
	e := f.newEmployee(person{name: "Indah"})
	sa := f.superAdmin()
	add := func(number string, primary *bool) httpapi.EmployeeBankAccount {
		t.Helper()
		a, err := f.svc.CreateBankAccount(f.ctx(), sa, e.ID, httpapi.EmployeeBankAccountCreate{
			BankCode: "008", AccountNumber: number, AccountName: "Indah", IsPrimary: primary,
		})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	first := add("1111111111", nil)
	second := add("2222222222", ptr(true))
	third := add("3333333333", nil)
	if !first.IsPrimary || !second.IsPrimary || third.IsPrimary {
		t.Errorf("primary flags = %v %v %v", first.IsPrimary, second.IsPrimary, third.IsPrimary)
	}
	list, _ := f.svc.ListBankAccounts(f.ctx(), sa, e.ID)
	if len(list) != 3 || list[0].ID != second.ID || list[1].IsPrimary {
		t.Errorf("accounts = %+v", list)
	}
	wantError(t, f.svc.DeleteBankAccount(f.ctx(), sa, e.ID, second.ID), http.StatusConflict)
	if _, err := f.svc.UpdateBankAccount(f.ctx(), sa, e.ID, third.ID, httpapi.EmployeeBankAccountUpdate{
		IsPrimary: ptr(httpapi.EmployeeBankAccountUpdateIsPrimaryTrue),
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DeleteBankAccount(f.ctx(), sa, e.ID, second.ID); err != nil {
		t.Errorf("delete a non-primary account: %v", err)
	}
	if f.auditCount(ActionBankAccountDelete, second.ID) != 1 || strings.Contains(f.auditJSON(ActionBankAccountDelete, second.ID), "2222222222") {
		t.Error("bank account delete audit missing or unmasked")
	}
}

func TestFamilyAndBpjs(t *testing.T) {
	f := newFixture(t)
	e := f.newEmployee(person{name: "Joko"})
	sa := f.superAdmin()
	fam, err := f.svc.ReplaceFamily(f.ctx(), sa, e.ID, []httpapi.EmployeeFamilyMemberInput{
		{Name: "Sari", Relation: httpapi.FamilyRelationSpouse, IsTaxDependent: true},
		{Name: "Adit", Relation: httpapi.FamilyRelationChild, BirthDate: ptr(date("2020-05-01"))},
	})
	if err != nil || len(fam) != 2 {
		t.Fatalf("family = %+v, %v", fam, err)
	}
	_, err = f.svc.ReplaceFamily(f.ctx(), sa, e.ID, []httpapi.EmployeeFamilyMemberInput{
		{Name: "A", Relation: httpapi.FamilyRelationSpouse}, {Name: "B", Relation: httpapi.FamilyRelationSpouse},
	})
	wantField(t, err, "items[1].relation", httpapi.FieldCodeInvalid)
	if fam, _ = f.svc.ReplaceFamily(f.ctx(), sa, e.ID, nil); len(fam) != 0 {
		t.Errorf("family after clearing = %+v", fam)
	}

	b, err := f.svc.GetBpjs(f.ctx(), sa, e.ID)
	if err != nil || !b.JpEnrolled || b.UpdatedAt != nil {
		t.Errorf("default bpjs = %+v, %v", b, err)
	}
	b, err = f.svc.SetBpjs(f.ctx(), sa, e.ID, httpapi.EmployeeBpjsSet{BpjsTkNumber: ptr("12345678901"), ExtraFamilyCount: 1})
	if err != nil || b.JpEnrolled || b.BpjsTkNumber == nil || b.UpdatedAt == nil {
		t.Errorf("bpjs = %+v, %v", b, err)
	}
	d, _ := f.svc.GetEmployee(f.ctx(), sa, e.ID)
	if hasMissing(d.MissingFields, httpapi.EmployeeDetailMissingFieldsBpjs) {
		t.Error("bpjs still listed as missing")
	}
}

// TestTenantIsolation: an employee of one tenant is invisible to another.
func TestTenantIsolation(t *testing.T) {
	app, owner := dbtest.Open(t)
	keys := newKeyring(t)
	a := newFixtureOn(t, app, owner, keys)
	b := newFixtureOn(t, app, owner, keys)
	e := a.newEmployee(person{name: "Kiki"})

	_, err := b.svc.GetEmployee(b.ctx(), b.superAdmin(), e.ID)
	wantError(t, err, http.StatusNotFound)
	list, err := b.svc.ListEmployees(b.ctx(), b.superAdmin(), httpapi.ListEmployeesParams{})
	if err != nil || list.Total != 0 {
		t.Errorf("tenant B list = %+v, %v", list, err)
	}
	_, err = b.svc.CreateJob(b.ctx(), b.superAdmin(), e.ID, httpapi.EmployeeJobCreate{
		EffectiveFrom: date("2025-01-01"), EntityID: b.entity1, BranchID: b.branchNoRegion, WorkPattern: httpapi.WorkPatternN5Day,
	})
	wantError(t, err, http.StatusNotFound)
	// A job in tenant B pointing at tenant A's employee as manager.
	_, err = b.svc.CreateEmployee(b.ctx(), b.superAdmin(), b.employeeInput(person{name: "Lia", manager: &e.ID}))
	wantField(t, err, "job.manager_employee_id", httpapi.FieldCodeInvalid)
}
