package employee

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/platform/dbtest"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// draftCaller is a caller backed by a real users row (drafts reference
// their owner).
func (f *fixture) draftCaller(roles []rbac.Grantee, scopes ...rbac.ScopeRow) Caller {
	f.t.Helper()
	var id uuid.UUID
	err := platform.InTenantTx(f.ctx(), f.owner, f.ten.Session(uuid.Nil), pgx.TxOptions{}, func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx(), "INSERT INTO users (tenant_id, email) VALUES ($1, $2) RETURNING id",
			f.ten.ID, "draf-"+uuid.NewString()+"@uji.test").Scan(&id)
	})
	if err != nil {
		f.t.Fatalf("create user: %v", err)
	}
	names := make([]string, len(roles))
	for i, r := range roles {
		names[i] = string(r)
	}
	if len(scopes) == 0 && !containsRole(roles, rbac.SuperAdmin) {
		scopes = []rbac.ScopeRow{entityScope(f.entity1), entityScope(f.entity2)}
	}
	return Caller{Tenant: f.ten, Subject: rbac.NewSubject(id, nil, names, scopes, rbac.Reporting{})}
}

func containsRole(roles []rbac.Grantee, r rbac.Grantee) bool {
	for _, x := range roles {
		if x == r {
			return true
		}
	}
	return false
}

func (f *fixture) newDraft(c Caller, in httpapi.EmployeeDraftCreate) httpapi.EmployeeDraftSummary {
	f.t.Helper()
	out, err := f.svc.CreateDraft(f.ctx(), c, in)
	if err != nil {
		f.t.Fatalf("create draft: %v", err)
	}
	return out
}

// expireDraft moves a draft's expiry into the past (owner pool: the app
// role cannot see other users' drafts through the service).
func (f *fixture) expireDraft(id uuid.UUID) {
	f.t.Helper()
	err := platform.InTenantTx(f.ctx(), f.owner, f.ten.Session(uuid.Nil), pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, err := tx.Exec(f.ctx(), "UPDATE employee_drafts SET expires_at = now() - interval '1 second' WHERE id = $1", id)
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) draftRows(id uuid.UUID) int {
	f.t.Helper()
	var n int
	err := platform.InTenantTx(f.ctx(), f.owner, f.ten.Session(uuid.Nil), pgx.TxOptions{}, func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx(), "SELECT count(*) FROM employee_drafts WHERE id = $1", id).Scan(&n)
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return n
}

func formPayload(nik string) httpapi.EmployeeDraftPayload {
	return httpapi.EmployeeDraftPayload{
		"personal": map[string]any{"full_name": "Rina Wijaya", "nik": nik},
		"tax":      map[string]any{"npwp": "0123456789012345"},
	}
}

func TestDraftLifecycle(t *testing.T) {
	f := newFixture(t)
	hr := f.draftCaller([]rbac.Grantee{rbac.HRAdmin})
	nik := randomNIK()

	d := f.newDraft(hr, httpapi.EmployeeDraftCreate{Step: 1, Title: "Rina Wijaya", Payload: formPayload(nik)})
	if d.EmployeeID != nil || d.Step != 1 || d.Title != "Rina Wijaya" {
		t.Fatalf("created = %+v", d)
	}
	if got := d.ExpiresAt.Sub(d.UpdatedAt).Hours(); got != 30*24 {
		t.Errorf("expires %v after the save, want 30 days", got)
	}
	if n := f.auditCount(ActionDraftCreate, d.ID); n != 1 {
		t.Errorf("create audits = %d, want 1", n)
	}
	if a := f.auditJSON(ActionDraftCreate, d.ID); strings.Contains(a, nik) || strings.Contains(a, "Rina") {
		t.Errorf("create audit carries form data: %s", a)
	}

	got, err := f.svc.GetDraft(f.ctx(), hr, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := got.Payload["personal"].(map[string]any); p["nik"] != nik {
		t.Errorf("payload = %+v, want the NIK back", got.Payload)
	}

	upd, err := f.svc.UpdateDraft(f.ctx(), hr, d.ID, httpapi.EmployeeDraftUpdate{
		Step: 3, Title: "Rina W.", Payload: httpapi.EmployeeDraftPayload{"personal": map[string]any{"nik": nik}, "n": 12500000},
	})
	if err != nil {
		t.Fatal(err)
	}
	if upd.Step != 3 || upd.Title != "Rina W." || !upd.ExpiresAt.After(d.ExpiresAt) {
		t.Errorf("updated = %+v (before %+v)", upd, d)
	}
	got, err = f.svc.GetDraft(f.ctx(), hr, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(got.Payload); !bytes.Contains(b, []byte(`"n":12500000`)) || bytes.Contains(b, []byte("npwp")) {
		t.Errorf("payload after update = %s", b)
	}

	list, err := f.svc.ListDrafts(f.ctx(), hr, httpapi.ListEmployeeDraftsParams{})
	if err != nil || len(list.Items) != 1 || list.Items[0].ID != d.ID {
		t.Fatalf("list = %+v, %v", list, err)
	}

	if err := f.svc.DeleteDraft(f.ctx(), hr, d.ID); err != nil {
		t.Fatal(err)
	}
	if n := f.auditCount(ActionDraftDelete, d.ID); n != 1 {
		t.Errorf("delete audits = %d, want 1", n)
	}
	_, err = f.svc.GetDraft(f.ctx(), hr, d.ID)
	wantError(t, err, http.StatusNotFound)
	wantError(t, f.svc.DeleteDraft(f.ctx(), hr, d.ID), http.StatusNotFound)
}

func TestDraftOwnerOnly(t *testing.T) {
	f := newFixture(t)
	hr := f.draftCaller([]rbac.Grantee{rbac.HRAdmin})
	otherHR := f.draftCaller([]rbac.Grantee{rbac.HRAdmin})
	sa := f.draftCaller([]rbac.Grantee{rbac.SuperAdmin})
	d := f.newDraft(hr, httpapi.EmployeeDraftCreate{Step: 2, Title: "Milik HR", Payload: formPayload(randomNIK())})

	for name, c := range map[string]Caller{"other HR admin": otherHR, "super admin": sa} {
		t.Run(name, func(t *testing.T) {
			_, err := f.svc.GetDraft(f.ctx(), c, d.ID)
			wantError(t, err, http.StatusNotFound)
			_, err = f.svc.UpdateDraft(f.ctx(), c, d.ID, httpapi.EmployeeDraftUpdate{Step: 1, Payload: httpapi.EmployeeDraftPayload{}})
			wantError(t, err, http.StatusNotFound)
			wantError(t, f.svc.DeleteDraft(f.ctx(), c, d.ID), http.StatusNotFound)
			list, err := f.svc.ListDrafts(f.ctx(), c, httpapi.ListEmployeeDraftsParams{})
			if err != nil || len(list.Items) != 0 {
				t.Errorf("list = %+v, %v; want none", list, err)
			}
		})
	}
	if n := f.draftRows(d.ID); n != 1 {
		t.Errorf("draft rows after the attempts = %d, want 1", n)
	}
	// Directly through hris_app: another user's session sees no row.
	err := platform.InTenantTx(f.ctx(), f.app, f.ten.Session(otherHR.Subject.UserID), pgx.TxOptions{}, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(f.ctx(), "SELECT count(*) FROM employee_drafts WHERE owner_user_id = app_user_id()").Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			t.Errorf("other user's session: %d own drafts, want 0", n)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestDraftEncryptedAtRest(t *testing.T) {
	f := newFixture(t)
	sa := f.draftCaller([]rbac.Grantee{rbac.SuperAdmin})
	nik := randomNIK()
	payload := formPayload(nik)
	payload["salary"] = map[string]any{"base_salary": 12345678}
	d := f.newDraft(sa, httpapi.EmployeeDraftCreate{Step: 4, Title: "Rina Wijaya", Payload: payload})

	var raw []byte
	err := platform.InTenantTx(f.ctx(), f.owner, f.ten.Session(uuid.Nil), pgx.TxOptions{}, func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx(), "SELECT payload FROM employee_drafts WHERE id = $1", d.ID).Scan(&raw)
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, clear := range []string{nik, "0123456789012345", "12345678", "full_name"} {
		if bytes.Contains(raw, []byte(clear)) {
			t.Errorf("payload column holds %q in clear", clear)
		}
	}

	// A sealed payload copied onto another draft does not open there.
	other := f.newDraft(sa, httpapi.EmployeeDraftCreate{Step: 1, Payload: httpapi.EmployeeDraftPayload{}})
	err = platform.InTenantTx(f.ctx(), f.owner, f.ten.Session(uuid.Nil), pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, err := tx.Exec(f.ctx(), "UPDATE employee_drafts SET payload = $1 WHERE id = $2", raw, other.ID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.GetDraft(f.ctx(), sa, other.ID); err == nil {
		t.Error("payload copied to another draft opened")
	}
}

func TestDraftSalaryByRole(t *testing.T) {
	f := newFixture(t)
	withSalary := formPayload(randomNIK())
	withSalary["salary"] = map[string]any{"base_salary": 9000000}

	hr := f.draftCaller([]rbac.Grantee{rbac.HRAdmin})
	_, err := f.svc.CreateDraft(f.ctx(), hr, httpapi.EmployeeDraftCreate{Step: 3, Payload: withSalary})
	wantField(t, err, "payload.salary", httpapi.FieldCodeUnknownField)
	d := f.newDraft(hr, httpapi.EmployeeDraftCreate{Step: 3, Payload: formPayload(randomNIK())})
	_, err = f.svc.UpdateDraft(f.ctx(), hr, d.ID, httpapi.EmployeeDraftUpdate{Step: 3, Payload: withSalary})
	wantField(t, err, "payload.salary", httpapi.FieldCodeUnknownField)

	sa := f.draftCaller([]rbac.Grantee{rbac.SuperAdmin})
	sd := f.newDraft(sa, httpapi.EmployeeDraftCreate{Step: 4, Payload: withSalary})
	got, err := f.svc.GetDraft(f.ctx(), sa, sd.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := got.Payload["salary"].(map[string]any); s["base_salary"] != json.Number("9000000") {
		t.Errorf("super admin salary = %#v", got.Payload["salary"])
	}

	// The same owner without salary permission (role changed): the salary
	// step is dropped on read.
	demoted := sa
	demoted.Subject = rbac.NewSubject(sa.Subject.UserID, nil, []string{string(rbac.HRAdmin)},
		[]rbac.ScopeRow{entityScope(f.entity1)}, rbac.Reporting{})
	got, err = f.svc.GetDraft(f.ctx(), demoted, sd.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Payload["salary"]; ok {
		t.Errorf("salary returned to a caller without salary permission: %+v", got.Payload)
	}
	if _, ok := got.Payload["personal"]; !ok {
		t.Errorf("rest of the payload dropped: %+v", got.Payload)
	}
}

func TestDraftValidation(t *testing.T) {
	f := newFixture(t)
	hr := f.draftCaller([]rbac.Grantee{rbac.HRAdmin}, entityScope(f.entity1))

	big := httpapi.EmployeeDraftPayload{"notes": strings.Repeat("x", maxDraftPayload)}
	_, err := f.svc.CreateDraft(f.ctx(), hr, httpapi.EmployeeDraftCreate{Step: 1, Payload: big})
	wantField(t, err, "payload", httpapi.FieldCodeTooLarge)

	// Edit drafts: the employee must exist and be in reach.
	_, err = f.svc.CreateDraft(f.ctx(), hr, httpapi.EmployeeDraftCreate{EmployeeID: ptr(uuid.New()), Step: 1, Payload: httpapi.EmployeeDraftPayload{}})
	wantField(t, err, "employee_id", httpapi.FieldCodeInvalid)
	outside := f.newEmployee(person{name: "Di Luar", entity: f.entity2, branch: f.branch2})
	_, err = f.svc.CreateDraft(f.ctx(), hr, httpapi.EmployeeDraftCreate{EmployeeID: &outside.ID, Step: 1, Payload: httpapi.EmployeeDraftPayload{}})
	wantField(t, err, "employee_id", httpapi.FieldCodeInvalid)

	inside := f.newEmployee(person{name: "Di Dalam"})
	ed := f.newDraft(hr, httpapi.EmployeeDraftCreate{EmployeeID: &inside.ID, Step: 1, Payload: httpapi.EmployeeDraftPayload{}})
	if ed.EmployeeID == nil || *ed.EmployeeID != inside.ID {
		t.Errorf("edit draft employee = %v", ed.EmployeeID)
	}
	_, err = f.svc.CreateDraft(f.ctx(), hr, httpapi.EmployeeDraftCreate{EmployeeID: &inside.ID, Step: 1, Payload: httpapi.EmployeeDraftPayload{}})
	wantError(t, err, http.StatusConflict)
	list, err := f.svc.ListDrafts(f.ctx(), hr, httpapi.ListEmployeeDraftsParams{EmployeeID: &inside.ID})
	if err != nil || len(list.Items) != 1 || list.Items[0].ID != ed.ID {
		t.Errorf("list by employee = %+v, %v", list, err)
	}

	// The employee moves out of the caller's scope: the edit draft is no
	// longer listed or opened, but can still be deleted.
	if _, err := f.svc.CreateJob(f.ctx(), f.superAdmin(), inside.ID, httpapi.EmployeeJobCreate{
		EffectiveFrom: dateOf(today()), EntityID: f.entity2, BranchID: f.branch2, WorkPattern: httpapi.WorkPatternN5Day,
	}); err != nil {
		t.Fatal(err)
	}
	list, err = f.svc.ListDrafts(f.ctx(), hr, httpapi.ListEmployeeDraftsParams{})
	if err != nil || len(list.Items) != 0 {
		t.Errorf("list after the move = %+v, %v; want none", list, err)
	}
	_, err = f.svc.GetDraft(f.ctx(), hr, ed.ID)
	wantError(t, err, http.StatusNotFound)
	if err := f.svc.DeleteDraft(f.ctx(), hr, ed.ID); err != nil {
		t.Errorf("delete after the move: %v", err)
	}
}

func TestDraftLimit(t *testing.T) {
	f := newFixture(t)
	hr := f.draftCaller([]rbac.Grantee{rbac.HRAdmin})
	var first httpapi.EmployeeDraftSummary
	for i := range maxDrafts {
		d := f.newDraft(hr, httpapi.EmployeeDraftCreate{Step: 1, Payload: httpapi.EmployeeDraftPayload{}})
		if i == 0 {
			first = d
		}
	}
	_, err := f.svc.CreateDraft(f.ctx(), hr, httpapi.EmployeeDraftCreate{Step: 1, Payload: httpapi.EmployeeDraftPayload{}})
	wantError(t, err, http.StatusConflict)
	// The limit is per user.
	f.newDraft(f.draftCaller([]rbac.Grantee{rbac.HRAdmin}), httpapi.EmployeeDraftCreate{Step: 1, Payload: httpapi.EmployeeDraftPayload{}})
	// An expired draft no longer counts.
	f.expireDraft(first.ID)
	f.newDraft(hr, httpapi.EmployeeDraftCreate{Step: 1, Payload: httpapi.EmployeeDraftPayload{}})
}

func TestDraftExpiry(t *testing.T) {
	f := newFixture(t)
	hr := f.draftCaller([]rbac.Grantee{rbac.HRAdmin})
	other := f.draftCaller([]rbac.Grantee{rbac.HRAdmin})
	d := f.newDraft(hr, httpapi.EmployeeDraftCreate{Step: 2, Payload: formPayload(randomNIK())})
	od := f.newDraft(other, httpapi.EmployeeDraftCreate{Step: 2, Payload: httpapi.EmployeeDraftPayload{}})
	f.expireDraft(d.ID)
	f.expireDraft(od.ID)

	_, err := f.svc.GetDraft(f.ctx(), hr, d.ID)
	wantError(t, err, http.StatusNotFound)
	_, err = f.svc.UpdateDraft(f.ctx(), hr, d.ID, httpapi.EmployeeDraftUpdate{Step: 3, Payload: httpapi.EmployeeDraftPayload{}})
	wantError(t, err, http.StatusNotFound)
	wantError(t, f.svc.DeleteDraft(f.ctx(), hr, d.ID), http.StatusNotFound)
	if n := f.draftRows(d.ID); n != 1 {
		t.Fatalf("expired row before cleanup = %d, want 1 (reads do not delete)", n)
	}

	// Listing cleans up every expired draft of the tenant, any owner's.
	list, err := f.svc.ListDrafts(f.ctx(), hr, httpapi.ListEmployeeDraftsParams{})
	if err != nil || len(list.Items) != 0 {
		t.Fatalf("list = %+v, %v; want none", list, err)
	}
	if n := f.draftRows(d.ID) + f.draftRows(od.ID); n != 0 {
		t.Errorf("expired rows after list = %d, want 0", n)
	}
}

func TestDraftTenantIsolation(t *testing.T) {
	app, owner := dbtest.Open(t)
	keys := newKeyring(t)
	a := newFixtureOn(t, app, owner, keys)
	b := newFixtureOn(t, app, owner, keys)
	hrA := a.draftCaller([]rbac.Grantee{rbac.HRAdmin})
	d := a.newDraft(hrA, httpapi.EmployeeDraftCreate{Step: 1, Payload: formPayload(randomNIK())})

	// The same user id in tenant B's session (a forged session) sees
	// nothing: RLS hides tenant A's row.
	asB := Caller{Tenant: b.ten, Subject: hrA.Subject}
	_, err := b.svc.GetDraft(b.ctx(), asB, d.ID)
	wantError(t, err, http.StatusNotFound)
	wantError(t, b.svc.DeleteDraft(b.ctx(), asB, d.ID), http.StatusNotFound)
	list, err := b.svc.ListDrafts(b.ctx(), asB, httpapi.ListEmployeeDraftsParams{})
	if err != nil || len(list.Items) != 0 {
		t.Errorf("tenant B list = %+v, %v", list, err)
	}
	// An edit draft in tenant B for tenant A's employee is refused.
	e := a.newEmployee(person{name: "Kiki"})
	_, err = b.svc.CreateDraft(b.ctx(), b.draftCaller([]rbac.Grantee{rbac.SuperAdmin}),
		httpapi.EmployeeDraftCreate{EmployeeID: &e.ID, Step: 1, Payload: httpapi.EmployeeDraftPayload{}})
	wantField(t, err, "employee_id", httpapi.FieldCodeInvalid)
	if n := a.draftRows(d.ID); n != 1 {
		t.Errorf("tenant A draft rows = %d, want 1", n)
	}
}

// TestHTTPDrafts runs the drafts through the rule table and validator:
// role 403s, contract validation and the no-store header.
func TestHTTPDrafts(t *testing.T) {
	f := newFixture(t)
	boss := f.newEmployee(person{name: "Umar Atasan"})
	f.newEmployee(person{name: "Vina Staf", manager: &boss.ID})
	sa := f.draftCaller([]rbac.Grantee{rbac.SuperAdmin})
	hr := f.draftCaller([]rbac.Grantee{rbac.HRAdmin})
	payroll := f.draftCaller([]rbac.Grantee{rbac.PayrollAdmin})
	atasan := f.employeeUser(boss.ID)
	body := map[string]any{"step": 1, "title": "", "payload": map[string]any{"personal": map[string]any{"nik": "1"}}}

	for _, tc := range []struct {
		name string
		c    Caller
		want int
	}{
		{"super admin", sa, http.StatusCreated},
		{"HR admin", hr, http.StatusCreated},
		{"payroll admin", payroll, http.StatusForbidden},
		{"atasan", atasan, http.StatusForbidden},
	} {
		t.Run("create by "+tc.name, func(t *testing.T) {
			if res := f.do(tc.c, http.MethodPost, "/api/v1/employee-drafts", body); res.status != tc.want {
				t.Fatalf("status = %d, want %d: %s", res.status, tc.want, res.body)
			}
			if res := f.do(tc.c, http.MethodGet, "/api/v1/employee-drafts", nil); tc.want == http.StatusForbidden && res.status != http.StatusForbidden {
				t.Errorf("list status = %d, want 403", res.status)
			}
		})
	}

	res := f.do(hr, http.MethodPost, "/api/v1/employee-drafts", map[string]any{"step": 1, "title": "x", "payload": map[string]any{}})
	if res.status != http.StatusCreated {
		t.Fatalf("create: %d %s", res.status, res.body)
	}
	var d httpapi.EmployeeDraftSummary
	if err := json.Unmarshal([]byte(res.body), &d); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/employee-drafts/" + d.ID.String()
	res = f.do(hr, http.MethodGet, path, nil)
	if res.status != http.StatusOK || res.header.Get("Cache-Control") != "no-store" {
		t.Errorf("get: %d, Cache-Control %q", res.status, res.header.Get("Cache-Control"))
	}
	if res := f.do(payroll, http.MethodGet, path, nil); res.status != http.StatusForbidden {
		t.Errorf("get by payroll admin = %d, want 403", res.status)
	}
	if res := f.do(sa, http.MethodGet, path, nil); res.status != http.StatusNotFound {
		t.Errorf("get by super admin (not the owner) = %d, want 404", res.status)
	}

	for _, tc := range []struct {
		name  string
		body  any
		field string
	}{
		{"step 0", map[string]any{"step": 0, "title": "", "payload": map[string]any{}}, "step"},
		{"step 5", map[string]any{"step": 5, "title": "", "payload": map[string]any{}}, "step"},
		{"payload not an object", map[string]any{"step": 1, "title": "", "payload": []int{1}}, "payload"},
		{"no payload", map[string]any{"step": 1, "title": ""}, "payload"},
		{"title too long", map[string]any{"step": 1, "title": strings.Repeat("a", 201), "payload": map[string]any{}}, "title"},
		{"unknown field", map[string]any{"step": 1, "title": "", "payload": map[string]any{}, "employee_id": uuid.NewString()}, "employee_id"},
	} {
		t.Run("put "+tc.name, func(t *testing.T) {
			res := f.do(hr, http.MethodPut, path, tc.body)
			if res.status != http.StatusUnprocessableEntity || !strings.Contains(res.body, `"field":"`+tc.field+`"`) {
				t.Errorf("status = %d, body %s; want 422 on %s", res.status, res.body, tc.field)
			}
		})
	}
	salary := map[string]any{"step": 3, "title": "", "payload": map[string]any{"salary": map[string]any{"base_salary": 1}}}
	if res := f.do(hr, http.MethodPut, path, salary); res.status != http.StatusUnprocessableEntity || !strings.Contains(res.body, "payload.salary") {
		t.Errorf("salary by HR admin = %d %s", res.status, res.body)
	}
	if res := f.do(hr, http.MethodDelete, path, nil); res.status != http.StatusNoContent {
		t.Errorf("delete = %d %s", res.status, res.body)
	}
}
