package employee

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/oapi-codegen/nullable"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// newUser inserts a user of the fixture tenant linked to employee (nil for
// none) and returns its id, so audit entries get a real actor name.
func (f *fixture) newUser(employee *uuid.UUID) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	if err := f.owner.QueryRow(f.ctx(), `INSERT INTO users (tenant_id, employee_id, email)
		VALUES ($1, $2, $3) RETURNING id`, f.ten.ID, employee, "u"+uuid.NewString()[:8]+"@uji.id").Scan(&id); err != nil {
		f.t.Fatalf("insert user: %v", err)
	}
	return id
}

func (f *fixture) history(c Caller, id uuid.UUID, limit int, cursor *string) httpapi.EmployeeHistoryPage {
	f.t.Helper()
	p := httpapi.ListEmployeeHistoryParams{Cursor: cursor}
	if limit > 0 {
		l := int32(limit) //nolint:gosec // G115: small test limits
		p.Limit = &l
	}
	page, err := f.svc.ListHistory(f.ctx(), c, id, p)
	if err != nil {
		f.t.Fatalf("history: %v", err)
	}
	return page
}

func findEntry(items []httpapi.EmployeeHistoryEntry, action httpapi.EmployeeHistoryAction) *httpapi.EmployeeHistoryEntry {
	for i := range items {
		if items[i].Action == action {
			return &items[i]
		}
	}
	return nil
}

func findChange(e *httpapi.EmployeeHistoryEntry, field string) *httpapi.EmployeeHistoryChange {
	for i := range e.Changes {
		if e.Changes[i].Field == field {
			return &e.Changes[i]
		}
	}
	return nil
}

func val(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func hasAction(items []httpapi.EmployeeHistoryEntry, prefix string) bool {
	for _, it := range items {
		if strings.HasPrefix(string(it.Action), prefix) {
			return true
		}
	}
	return false
}

// TestHistoryDiffAndMasking walks the changes of one employee and checks
// the diff, the labels, the actor and that no clear sensitive value leaves
// the server.
func TestHistoryDiffAndMasking(t *testing.T) {
	f := newFixture(t)
	rina := f.newEmployee(person{name: "Rina Wijaya"})
	boss := f.newEmployee(person{name: "Budi Atasan"})
	userID := f.newUser(&rina.ID)
	sa := Caller{Tenant: f.ten, Subject: rbac.NewSubject(userID, nil, []string{string(rbac.SuperAdmin)}, nil, rbac.Reporting{})}
	ctx := f.ctx()

	in := f.employeeInput(person{name: "Sari"})
	oldNIK := in.Nik
	e, err := f.svc.CreateEmployee(ctx, sa, in)
	if err != nil {
		t.Fatal(err)
	}
	newNIK := randomNIK()
	if _, err := f.svc.UpdateEmployee(ctx, sa, e.ID, httpapi.EmployeeUpdate{
		FullName: ptr("Sari Lestari"), Nik: &newNIK, Gender: nullable.NewNullableWithValue(string(httpapi.GenderFemale)),
	}); err != nil {
		t.Fatal(err)
	}
	npwp1, npwp2 := "1234567890123456", "6543210987654321"
	if _, err := f.svc.SetTaxProfile(ctx, sa, e.ID, httpapi.EmployeeTaxProfileSet{
		EffectiveFrom: date("2024-01-02"), Npwp: &npwp1, PtkpStatus: httpapi.PtkpStatusTK0,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SetTaxProfile(ctx, sa, e.ID, httpapi.EmployeeTaxProfileSet{
		EffectiveFrom: date("2025-01-01"), Npwp: &npwp2, PtkpStatus: httpapi.PtkpStatusK1,
	}); err != nil {
		t.Fatal(err)
	}
	account := "0987654321"
	if _, err := f.svc.CreateBankAccount(ctx, sa, e.ID, httpapi.EmployeeBankAccountCreate{
		BankCode: "014", AccountName: "Sari Lestari", AccountNumber: account,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateJob(ctx, sa, e.ID, httpapi.EmployeeJobCreate{
		EffectiveFrom: date("2025-03-01"), EntityID: f.entity1, BranchID: f.branch1,
		ManagerEmployeeID: &boss.ID, WorkPattern: httpapi.WorkPatternN6Day,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Reveal(ctx, sa, e.ID, httpapi.EmployeeRevealRequest{Field: httpapi.EmployeeRevealRequestFieldNik}); err != nil {
		t.Fatal(err)
	}
	// An entry without a user (a job or hrisctl).
	f.tx(func(tx pgx.Tx) error {
		_, err := audit.Write(ctx, tx, f.ten.Session(uuid.Nil), audit.Entry{
			Action: ActionBpjsSet, EntityType: auditEntityBpjs, EntityID: e.ID, EmployeeID: e.ID,
			After: map[string]any{"jp_enrolled": false, "extra_family_count": 2},
		})
		return err
	})

	page := f.history(f.superAdmin(), e.ID, 50, nil)
	if page.NextCursor != nil {
		t.Errorf("next_cursor = %v on the only page", *page.NextCursor)
	}
	gotActions := make([]httpapi.EmployeeHistoryAction, 0, len(page.Items))
	for _, it := range page.Items {
		gotActions = append(gotActions, it.Action)
	}
	want := []httpapi.EmployeeHistoryAction{
		httpapi.EmployeeHistoryActionEmployeeBpjsSet, httpapi.EmployeeHistoryActionEmployeeReveal,
		httpapi.EmployeeHistoryActionEmployeeJobCreate, httpapi.EmployeeHistoryActionEmployeeBankAccountCreate,
		httpapi.EmployeeHistoryActionEmployeeTaxProfileSet, httpapi.EmployeeHistoryActionEmployeeTaxProfileSet,
		httpapi.EmployeeHistoryActionEmployeeUpdate, httpapi.EmployeeHistoryActionEmployeeCreate,
	}
	if len(gotActions) != len(want) {
		t.Fatalf("actions = %v, want %v", gotActions, want)
	}
	for i := range want {
		if gotActions[i] != want[i] {
			t.Fatalf("actions = %v, want %v (newest first)", gotActions, want)
		}
	}

	raw, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	for name, clear := range map[string]string{"old NIK": oldNIK, "new NIK": newNIK, "NPWP 1": npwp1, "NPWP 2": npwp2, "account": account} {
		if strings.Contains(string(raw), clear) {
			t.Errorf("history carries the clear %s", name)
		}
	}

	sys := page.Items[0]
	if sys.Actor.UserID != nil || sys.Actor.Name != "Sistem" {
		t.Errorf("system actor = %+v", sys.Actor)
	}
	if c := findChange(&sys, "bpjs.jp_enrolled"); c == nil || val(c.After) != "Tidak" || c.Before != nil {
		t.Errorf("bpjs.jp_enrolled = %+v", c)
	}
	if c := findChange(&sys, "bpjs.extra_family_count"); c == nil || val(c.After) != "2" {
		t.Errorf("bpjs.extra_family_count = %+v", c)
	}

	rev := page.Items[1]
	if rev.Label != "NIK ditampilkan" || len(rev.Changes) != 0 || rev.Actor.Name != "Rina Wijaya" || rev.Actor.UserID == nil || *rev.Actor.UserID != userID {
		t.Errorf("reveal entry = %+v", rev)
	}

	job := page.Items[2]
	if val(job.Detail) != "Berlaku mulai 1 Mar 2025" {
		t.Errorf("job detail = %s", val(job.Detail))
	}
	if c := findChange(&job, "job.branch"); c == nil || val(c.Before) != "Tanpa wilayah" || val(c.After) != "Gorontalo" || c.Kind != httpapi.EmployeeHistoryChangeKindText {
		t.Errorf("job.branch = %+v", c)
	}
	if c := findChange(&job, "job.manager"); c == nil || c.Before != nil || val(c.After) != "Budi Atasan" {
		t.Errorf("job.manager = %+v", c)
	}
	if c := findChange(&job, "job.work_pattern"); c == nil || val(c.Before) != "5 hari kerja" || val(c.After) != "6 hari kerja" {
		t.Errorf("job.work_pattern = %+v", c)
	}
	if findChange(&job, "job.entity") != nil {
		t.Error("unchanged entity listed as a change")
	}

	bank := page.Items[3]
	if c := findChange(&bank, "bank_account.account_number"); c == nil || c.Kind != httpapi.EmployeeHistoryChangeKindSensitive ||
		val(c.After) != maskTail(account) || c.Before != nil {
		t.Errorf("bank account number = %+v", c)
	}
	if val(bank.Detail) != "Kode bank 014" {
		t.Errorf("bank detail = %s", val(bank.Detail))
	}

	tax := page.Items[4]
	if c := findChange(&tax, "tax.npwp"); c == nil || c.Kind != httpapi.EmployeeHistoryChangeKindSensitive ||
		val(c.Before) != maskID(npwp1) || val(c.After) != maskID(npwp2) {
		t.Errorf("tax.npwp = %+v", c)
	}
	if c := findChange(&tax, "tax.ptkp_status"); c == nil || val(c.Before) != "TK/0" || val(c.After) != "K/1" {
		t.Errorf("tax.ptkp_status = %+v", c)
	}
	if first := page.Items[5]; findChange(&first, "tax.npwp") == nil || findChange(&first, "tax.npwp").Before != nil {
		t.Errorf("first tax profile = %+v", first)
	}

	upd := page.Items[6]
	if upd.Label != "Data karyawan diubah" || len(upd.Changes) != 3 {
		t.Errorf("update = %+v", upd)
	}
	if c := findChange(&upd, "nik"); c == nil || c.Kind != httpapi.EmployeeHistoryChangeKindSensitive ||
		val(c.Before) != maskID(oldNIK) || val(c.After) != maskID(newNIK) {
		t.Errorf("nik = %+v", c)
	}
	if c := findChange(&upd, "full_name"); c == nil || val(c.Before) != "Sari" || val(c.After) != "Sari Lestari" {
		t.Errorf("full_name = %+v", c)
	}
	if c := findChange(&upd, "gender"); c == nil || c.Before != nil || val(c.After) != "Perempuan" {
		t.Errorf("gender = %+v", c)
	}

	created := page.Items[7]
	if created.Label != "Karyawan ditambahkan" || findChange(&created, "join_date") == nil ||
		findChange(&created, "join_date").Kind != httpapi.EmployeeHistoryChangeKindDate || val(findChange(&created, "join_date").After) != "2024-01-02" {
		t.Errorf("create = %+v", created)
	}

	// Deactivation gets its own label.
	if _, err := f.svc.UpdateEmployee(ctx, sa, e.ID, httpapi.EmployeeUpdate{
		Status: ptr(httpapi.EmployeeStatusInactive), EndDate: nullable.NewNullableWithValue(date("2026-06-30")),
	}); err != nil {
		t.Fatal(err)
	}
	if top := f.history(sa, e.ID, 1, nil).Items[0]; top.Label != "Karyawan dinonaktifkan" {
		t.Errorf("deactivation label = %q", top.Label)
	}
}

// TestHistoryReachAndFiltering checks 403/404 per role and that salary and
// document entries only reach the roles that may see them.
func TestHistoryReachAndFiltering(t *testing.T) {
	f := newFixture(t)
	ctx := f.ctx()
	boss := f.newEmployee(person{name: "Umar Atasan"})
	staff := f.newEmployee(person{name: "Vina Staf", manager: &boss.ID})
	other := f.newEmployee(person{name: "Wawan Lain", branch: f.branch2, entity: f.entity2})
	sa, hr, payroll := f.superAdmin(), f.hrAdmin(), f.payrollAdmin()

	if _, err := f.svc.CreateSalary(ctx, payroll, staff.ID, httpapi.SalaryAssignmentCreate{EffectiveFrom: date("2024-01-02"), BaseSalary: 7_654_321}); err != nil {
		t.Fatal(err)
	}
	ticket, err := f.svc.CreateUpload(ctx, hr, staff.ID, httpapi.UploadRequest{
		Purpose: httpapi.UploadPurposeDocument, FileName: "KTP Vina.pdf",
		ContentType: httpapi.UploadRequestContentTypeApplicationPdf, SizeBytes: 2048,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.store.put(ticket.ObjectKey, 2048)
	doc, err := f.svc.CreateDocument(ctx, hr, staff.ID, httpapi.EmployeeDocumentCreate{ObjectKey: ticket.ObjectKey, Type: httpapi.DocumentTypeKtp})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.DownloadDocument(ctx, hr, staff.ID, doc.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CreateContract(ctx, hr, staff.ID, httpapi.EmployeeContractCreate{
		Type: httpapi.ContractTypePkwt, StartDate: date("2025-01-02"), EndDate: ptr(date("2025-12-31")),
	}); err != nil {
		t.Fatal(err)
	}

	atasan := f.employeeUser(boss.ID)
	cases := []struct {
		name               string
		c                  Caller
		salary, documents  bool
		contractDocVisible bool
	}{
		{"super admin", sa, true, true, true},
		{"HR admin", hr, false, true, true},
		{"payroll admin", payroll, true, false, false},
		{"atasan", atasan, false, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			items := f.history(tc.c, staff.ID, 100, nil).Items
			if got := hasAction(items, "employee.salary."); got != tc.salary {
				t.Errorf("salary entries = %v, want %v", got, tc.salary)
			}
			if got := hasAction(items, "employee.document."); got != tc.documents {
				t.Errorf("document entries = %v, want %v", got, tc.documents)
			}
			ct := findEntry(items, httpapi.EmployeeHistoryActionEmployeeContractCreate)
			if ct == nil {
				t.Fatal("contract entry missing")
			}
			if got := findChange(ct, "contract.document") != nil; got != tc.contractDocVisible {
				t.Errorf("contract.document visible = %v, want %v", got, tc.contractDocVisible)
			}
			if c := findChange(ct, "contract.end_date"); c == nil || val(c.After) != "2025-12-31" || c.Kind != httpapi.EmployeeHistoryChangeKindDate {
				t.Errorf("contract.end_date = %+v", c)
			}
			if tc.documents {
				dl := findEntry(items, httpapi.EmployeeHistoryActionEmployeeDocumentDownload)
				if dl == nil || dl.Label != "Dokumen diunduh" || val(dl.Detail) != "KTP" || len(dl.Changes) != 0 {
					t.Errorf("document download entry = %+v", dl)
				}
			}
			if tc.salary {
				s := findEntry(items, httpapi.EmployeeHistoryActionEmployeeSalaryCreate)
				raw, _ := json.Marshal(s)
				if s == nil || val(s.Detail) != "Berlaku mulai 2 Jan 2024" || strings.Contains(string(raw), "7654321") {
					t.Errorf("salary entry = %s", raw)
				}
			}
		})
	}

	// Outside reach is 404, also for an unknown id.
	notFound := []struct {
		name string
		c    Caller
		id   uuid.UUID
	}{
		{"HR admin scoped to another branch", f.hrAdmin(branchScope(f.branch2)), staff.ID},
		{"payroll admin scoped to another entity", f.payrollAdmin(entityScope(f.entity2)), staff.ID},
		{"atasan of another team", atasan, other.ID},
		{"unknown employee", sa, uuid.New()},
	}
	for _, tc := range notFound {
		t.Run(tc.name, func(t *testing.T) {
			_, err := f.svc.ListHistory(ctx, tc.c, tc.id, httpapi.ListEmployeeHistoryParams{})
			wantError(t, err, http.StatusNotFound)
		})
	}

	// Through the rule table: a plain employee has no employees.view, even
	// for their own record.
	base := "/api/v1/employees/" + staff.ID.String() + "/history"
	for name, tc := range map[string]struct {
		c    Caller
		want int
	}{
		"own history by a plain employee": {f.employeeUser(staff.ID), http.StatusForbidden},
		"atasan":                          {atasan, http.StatusOK},
		"HR admin out of scope":           {f.hrAdmin(branchScope(f.branch2)), http.StatusNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			if res := f.do(tc.c, http.MethodGet, base, nil); res.status != tc.want {
				t.Fatalf("status = %d, want %d: %s", res.status, tc.want, res.body)
			}
		})
	}
}

func TestHistoryPagination(t *testing.T) {
	f := newFixture(t)
	sa := f.superAdmin()
	e := f.newEmployee(person{name: "Yuni"})
	for i := range 4 {
		if _, err := f.svc.UpdateEmployee(f.ctx(), sa, e.ID, httpapi.EmployeeUpdate{FullName: ptr("Yuni " + string(rune('A'+i)))}); err != nil {
			t.Fatal(err)
		}
	}
	// 1 create + 4 updates in pages of 2: 2, 2, 1.
	var all []httpapi.EmployeeHistoryEntry
	var cursor *string
	sizes := []int{}
	for range 5 {
		page := f.history(sa, e.ID, 2, cursor)
		all = append(all, page.Items...)
		sizes = append(sizes, len(page.Items))
		if page.NextCursor == nil {
			break
		}
		cursor = page.NextCursor
	}
	if len(sizes) != 3 || sizes[0] != 2 || sizes[1] != 2 || sizes[2] != 1 {
		t.Fatalf("page sizes = %v, want [2 2 1]", sizes)
	}
	seen := map[uuid.UUID]bool{}
	for i, it := range all {
		if seen[it.ID] {
			t.Errorf("entry %s repeated", it.ID)
		}
		seen[it.ID] = true
		if i > 0 && it.At.After(all[i-1].At) {
			t.Errorf("entry %d is newer than the one before", i)
		}
	}
	if all[0].Action != httpapi.EmployeeHistoryActionEmployeeUpdate || val(findChange(&all[0], "full_name").After) != "Yuni D" ||
		all[4].Action != httpapi.EmployeeHistoryActionEmployeeCreate {
		t.Errorf("order: first %s, last %s", all[0].Action, all[4].Action)
	}

	// Default page size and the 422 of a foreign cursor.
	if n := len(f.history(sa, e.ID, 0, nil).Items); n != 5 {
		t.Errorf("default page = %d items", n)
	}
	for _, bad := range []string{"not-base64!", "aDF8eA", encodeHistoryCursor(all[0].At, all[0].ID)[2:]} {
		_, err := f.svc.ListHistory(f.ctx(), sa, e.ID, httpapi.ListEmployeeHistoryParams{Cursor: ptr(bad)})
		wantField(t, err, "cursor", httpapi.FieldCodeInvalid)
	}

	res := f.do(sa, http.MethodGet, "/api/v1/employees/"+e.ID.String()+"/history?limit=2", nil)
	if res.status != http.StatusOK || !strings.Contains(res.body, `"next_cursor":"`) || !strings.Contains(res.body, `"kind":"text"`) {
		t.Errorf("HTTP page: %d %s", res.status, res.body)
	}
	if res := f.do(sa, http.MethodGet, "/api/v1/employees/"+e.ID.String()+"/history?limit=0", nil); res.status != http.StatusUnprocessableEntity {
		t.Errorf("limit=0: %d", res.status)
	}
}

// TestHistoryTenantIsolation checks that RLS keeps another tenant's audit
// entries out, even when they name this tenant's employee id.
func TestHistoryTenantIsolation(t *testing.T) {
	a := newFixture(t)
	b := newFixtureOn(t, a.app, a.owner, a.keys)
	e := a.newEmployee(person{name: "Zaki"})

	// Tenant B forges an entry about A's employee id.
	b.tx(func(tx pgx.Tx) error {
		_, err := audit.Write(b.ctx(), tx, b.ten.Session(uuid.Nil), audit.Entry{
			Action: ActionUpdate, EntityType: auditEntityEmployee, EntityID: e.ID, EmployeeID: e.ID,
			After: map[string]any{"full_name": "Dari tenant lain"},
		})
		return err
	})

	items := a.history(a.superAdmin(), e.ID, 100, nil).Items
	if len(items) != 1 || items[0].Action != httpapi.EmployeeHistoryActionEmployeeCreate {
		t.Errorf("tenant A history = %+v", items)
	}
	// B cannot reach A's employee at all.
	_, err := b.svc.ListHistory(b.ctx(), b.superAdmin(), e.ID, httpapi.ListEmployeeHistoryParams{})
	wantError(t, err, http.StatusNotFound)

	// Without the tenant filter of the query, RLS alone still hides A's rows
	// from B's session.
	var n int
	if err := platform.InTenantTx(b.ctx(), b.app, b.ten.Session(uuid.Nil), pgx.TxOptions{}, func(tx pgx.Tx) error {
		return tx.QueryRow(b.ctx(), `SELECT count(*) FROM audit_logs WHERE employee_id = $1 AND action = 'employee.create'`, e.ID).Scan(&n)
	}); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("tenant B sees %d of tenant A's entries", n)
	}
}

// TestHistoryUsesIndex checks the page query can run on
// audit_logs_employee_idx.
func TestHistoryUsesIndex(t *testing.T) {
	f := newFixture(t)
	e := f.newEmployee(person{name: "Indah"})
	var plan strings.Builder
	if err := platform.InTenantTx(f.ctx(), f.app, f.ten.Session(uuid.Nil), pgx.TxOptions{}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(f.ctx(), "SET LOCAL enable_seqscan = off"); err != nil {
			return err
		}
		rows, err := tx.Query(f.ctx(), `EXPLAIN SELECT id FROM audit_logs a
			WHERE a.tenant_id = $1 AND a.employee_id = $2 AND a.action = ANY($3::text[])
			ORDER BY a.at DESC, a.id DESC LIMIT 26`, f.ten.ID, e.ID, historyView{}.actions())
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				return err
			}
			plan.WriteString(line + "\n")
		}
		return rows.Err()
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.String(), "audit_logs_employee_idx") {
		t.Errorf("plan does not use audit_logs_employee_idx:\n%s", plan.String())
	}
}
