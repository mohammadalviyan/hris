package org

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/oapi-codegen/nullable"

	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/platform/dbtest"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

// fakeCounter answers a fixed number of active employees per id.
type fakeCounter struct{ n map[uuid.UUID]int }

func (f *fakeCounter) count(id uuid.UUID) (int, error) { return f.n[id], nil }

func (f *fakeCounter) ActiveInBranch(_ context.Context, _ pgx.Tx, id uuid.UUID) (int, error) {
	return f.count(id)
}

func (f *fakeCounter) ActiveInDepartment(_ context.Context, _ pgx.Tx, id uuid.UUID) (int, error) {
	return f.count(id)
}

func (f *fakeCounter) ActiveWithPosition(_ context.Context, _ pgx.Tx, id uuid.UUID) (int, error) {
	return f.count(id)
}

func (f *fakeCounter) ActiveWithGrade(_ context.Context, _ pgx.Tx, id uuid.UUID) (int, error) {
	return f.count(id)
}

// chartRow is an employee of the fake chart source with its placement.
type chartRow struct {
	name string
	row  rbac.Row
}

// fakeChart is a ChartSource over in-memory employees that applies the
// query the way HRIS-008 must: Filter.Allows plus the picker.
type fakeChart struct {
	rows  []chartRow
	calls int
}

func (f *fakeChart) ChartNodes(_ context.Context, _ pgx.Tx, q ChartQuery) ([]ChartNode, error) {
	f.calls++
	var out []ChartNode
	for _, r := range f.rows {
		if !q.Filter.Allows(r.row) {
			continue
		}
		if q.EntityID != nil && r.row.EntityID != *q.EntityID {
			continue
		}
		if q.BranchID != nil && r.row.BranchID != *q.BranchID {
			continue
		}
		out = append(out, ChartNode{EmployeeID: r.row.EmployeeID, FullName: r.name, ManagerID: r.row.ManagerEmployeeID})
	}
	return out, nil
}

type fixture struct {
	t       *testing.T
	app     *pgxpool.Pool
	owner   *pgxpool.Pool
	keys    *fieldcrypt.Keyring
	tenant  tenant.Tenant
	counter *fakeCounter
	chart   *fakeChart
	svc     *Service
}

func newKeyring(t *testing.T) *fieldcrypt.Keyring {
	t.Helper()
	master := make([]byte, fieldcrypt.KeySize)
	if _, err := rand.Read(master); err != nil {
		t.Fatal(err)
	}
	w, err := fieldcrypt.NewLocalWrapper("test:v1", master)
	if err != nil {
		t.Fatal(err)
	}
	return fieldcrypt.NewKeyring(w)
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	app, owner := dbtest.Open(t)
	return newFixtureOn(t, app, owner, newKeyring(t))
}

func newFixtureOn(t *testing.T, app, owner *pgxpool.Pool, keys *fieldcrypt.Keyring) *fixture {
	t.Helper()
	slug := dbtest.RandomSlug(t)
	created, err := tenant.Create(t.Context(), owner, keys, tenant.CreateParams{
		Slug: slug, Name: "PT Uji " + slug, AdminEmail: "admin@" + slug + ".test",
	}, time.Now())
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	f := &fixture{
		t: t, app: app, owner: owner, keys: keys, tenant: created.Tenant,
		counter: &fakeCounter{n: map[uuid.UUID]int{}}, chart: &fakeChart{},
	}
	f.svc = NewService(app, keys, WithActiveEmployeeCounter(f.counter), WithChartSource(f.chart))
	return f
}

func (f *fixture) ctx() context.Context { return f.t.Context() }

func (f *fixture) tx(fn func(pgx.Tx) error) {
	f.t.Helper()
	if err := platform.InTenantTx(f.ctx(), f.app, f.tenant.Session(uuid.Nil), pgx.TxOptions{}, fn); err != nil {
		f.t.Fatal(err)
	}
}

// caller builds a Caller for a fresh user id with roles and scopes.
func (f *fixture) caller(roles []string, scopes []rbac.ScopeRow, employee *uuid.UUID, rep rbac.Reporting) Caller {
	return Caller{Tenant: f.tenant, Subject: rbac.NewSubject(uuid.New(), employee, roles, scopes, rep)}
}

func (f *fixture) superAdmin() Caller {
	return f.caller([]string{string(rbac.SuperAdmin)}, nil, nil, rbac.Reporting{})
}

func (f *fixture) hrAdmin(scopes ...rbac.ScopeRow) Caller {
	return f.caller([]string{string(rbac.HRAdmin)}, scopes, nil, rbac.Reporting{})
}

func (f *fixture) payrollAdmin(scopes ...rbac.ScopeRow) Caller {
	return f.caller([]string{string(rbac.PayrollAdmin)}, scopes, nil, rbac.Reporting{})
}

func entityScope(id uuid.UUID) rbac.ScopeRow { return rbac.ScopeRow{Type: rbac.ScopeEntity, ID: id} }
func branchScope(id uuid.UUID) rbac.ScopeRow { return rbac.ScopeRow{Type: rbac.ScopeBranch, ID: id} }
func departmentScope(id uuid.UUID) rbac.ScopeRow {
	return rbac.ScopeRow{Type: rbac.ScopeDepartment, ID: id}
}

func (f *fixture) entity(name string) httpapi.Entity {
	f.t.Helper()
	e, err := f.svc.CreateEntity(f.ctx(), f.superAdmin(), httpapi.EntityCreate{LegalName: name, JkkRiskRate: "0.0024"})
	if err != nil {
		f.t.Fatalf("create entity %s: %v", name, err)
	}
	return e
}

func (f *fixture) branch(entityID uuid.UUID, name string) httpapi.Branch {
	f.t.Helper()
	b, err := f.svc.CreateBranch(f.ctx(), f.superAdmin(), httpapi.BranchCreate{
		EntityID: entityID, Name: name, TimeZone: httpapi.TimeZoneAsiaJakarta,
	})
	if err != nil {
		f.t.Fatalf("create branch %s: %v", name, err)
	}
	return b
}

func (f *fixture) department(parent *uuid.UUID, name string) httpapi.Department {
	f.t.Helper()
	d, err := f.svc.CreateDepartment(f.ctx(), f.superAdmin(), httpapi.DepartmentCreate{ParentID: parent, Name: name})
	if err != nil {
		f.t.Fatalf("create department %s: %v", name, err)
	}
	return d
}

// auditCount counts audit_logs rows of action about entityID.
func (f *fixture) auditCount(action string, entityID uuid.UUID) int {
	f.t.Helper()
	var n int
	f.tx(func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx(), "SELECT count(*) FROM audit_logs WHERE action = $1 AND entity_id = $2",
			action, entityID).Scan(&n)
	})
	return n
}

// auditAfter returns the after JSON of the latest audit row of action.
func (f *fixture) auditAfter(action string, entityID uuid.UUID) string {
	f.t.Helper()
	var s string
	f.tx(func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx(), `SELECT coalesce(before::text, '') || ' ' || coalesce(after::text, '')
			FROM audit_logs WHERE action = $1 AND entity_id = $2 ORDER BY at DESC LIMIT 1`, action, entityID).Scan(&s)
	})
	return s
}

// wantError asserts err is an *httpapi.Error with status.
func wantError(t *testing.T, err error, status int) {
	t.Helper()
	_ = asError(t, err, status)
}

// asError asserts err is an *httpapi.Error with status and returns it.
func asError(t *testing.T, err error, status int) *httpapi.Error {
	t.Helper()
	var he *httpapi.Error
	if !errors.As(err, &he) {
		t.Fatalf("err = %v, want httpapi.Error %d", err, status)
	}
	if he.Status != status {
		t.Fatalf("status = %d (%v), want %d", he.Status, he, status)
	}
	return he
}

// wantField asserts a 422 with a field error on field with code.
func wantField(t *testing.T, err error, field, code string) httpapi.FieldError {
	t.Helper()
	he := asError(t, err, http.StatusUnprocessableEntity)
	for _, fe := range he.Fields {
		if fe.Field == field {
			if fe.Code != code {
				t.Fatalf("field %s code = %s, want %s", field, fe.Code, code)
			}
			if fe.Message == "" {
				t.Fatalf("field %s has no message", field)
			}
			return fe
		}
	}
	t.Fatalf("no field error for %s in %+v", field, he.Fields)
	return httpapi.FieldError{}
}

func ptr[T any](v T) *T { return &v }

func TestCompanyProfile(t *testing.T) {
	f := newFixture(t)
	sa := f.superAdmin()

	got, err := f.svc.GetCompanyProfile(f.ctx(), sa)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != f.tenant.Name || got.Slug != f.tenant.Slug || got.TimezoneDefault != httpapi.TimeZone(f.tenant.TimezoneDefault) {
		t.Fatalf("profile without row = %+v, want the tenant values", got)
	}

	_, err = f.svc.UpdateCompanyProfile(f.ctx(), sa, httpapi.TenantUpdate{Name: ptr("   ")})
	wantField(t, err, "name", httpapi.FieldCodeRequired)

	upd, err := f.svc.UpdateCompanyProfile(f.ctx(), sa, httpapi.TenantUpdate{
		Name: ptr("  Nusantara Group  "), TimezoneDefault: ptr(httpapi.TimeZoneAsiaMakassar),
	})
	if err != nil {
		t.Fatal(err)
	}
	if upd.Name != "Nusantara Group" || upd.TimezoneDefault != httpapi.TimeZoneAsiaMakassar {
		t.Fatalf("updated = %+v", upd)
	}
	// Only the time zone: the name stays.
	upd, err = f.svc.UpdateCompanyProfile(f.ctx(), sa, httpapi.TenantUpdate{TimezoneDefault: ptr(httpapi.TimeZoneAsiaJayapura)})
	if err != nil {
		t.Fatal(err)
	}
	got, err = f.svc.GetCompanyProfile(f.ctx(), f.hrAdmin())
	if err != nil {
		t.Fatal(err)
	}
	if got != upd || got.Name != "Nusantara Group" || got.TimezoneDefault != httpapi.TimeZoneAsiaJayapura {
		t.Fatalf("reloaded = %+v, want %+v", got, upd)
	}
	if n := f.auditCount(ActionCompanyProfileUpdate, f.tenant.ID); n != 2 {
		t.Fatalf("audit rows = %d, want 2", n)
	}
}

func TestEntityCRUD(t *testing.T) {
	f := newFixture(t)
	sa := f.superAdmin()

	_, err := f.svc.CreateEntity(f.ctx(), sa, httpapi.EntityCreate{LegalName: " ", JkkRiskRate: "0.00000"})
	wantField(t, err, "legal_name", httpapi.FieldCodeRequired)
	wantField(t, err, "jkk_risk_rate", httpapi.FieldCodeTooSmall)

	e, err := f.svc.CreateEntity(f.ctx(), sa, httpapi.EntityCreate{
		LegalName: "PT Nusantara Jaya", JkkRiskRate: "0.00240", Npwp: ptr("0012345678901000"),
		BpjsTkNumber: ptr("12345678"), Address: ptr("Jl. Sudirman 1, Jakarta"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if e.JkkRiskRate == nil || *e.JkkRiskRate != "0.0024" {
		t.Fatalf("jkk_risk_rate = %v, want 0.0024", e.JkkRiskRate)
	}
	if e.NpwpMasked == nil || *e.NpwpMasked != "0012********1000" {
		t.Fatalf("npwp_masked = %v", e.NpwpMasked)
	}
	if a := f.auditAfter(ActionEntityCreate, e.ID); strings.Contains(a, "0012345678901000") {
		t.Fatalf("audit holds the plain NPWP: %s", a)
	}

	_, err = f.svc.CreateEntity(f.ctx(), sa, httpapi.EntityCreate{
		LegalName: "PT Lain", JkkRiskRate: "0.0054", Npwp: ptr("0012345678901000"),
	})
	wantField(t, err, "npwp", httpapi.FieldCodeDuplicate)

	npwp, err := f.svc.RevealEntity(f.ctx(), sa, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	if npwp == nil || *npwp != "0012345678901000" {
		t.Fatalf("revealed = %v", npwp)
	}
	if n := f.auditCount(ActionEntityReveal, e.ID); n != 1 {
		t.Fatalf("reveal audit rows = %d, want 1", n)
	}

	upd, err := f.svc.UpdateEntity(f.ctx(), sa, e.ID, httpapi.EntityUpdate{
		LegalName: ptr("PT Nusantara Jaya Tbk"), Npwp: nullable.NewNullNullable[string](), Address: nullable.NewNullNullable[string](),
	})
	if err != nil {
		t.Fatal(err)
	}
	if upd.LegalName != "PT Nusantara Jaya Tbk" || upd.NpwpMasked != nil || upd.Address != nil || upd.BpjsTkNumber == nil {
		t.Fatalf("updated = %+v", upd)
	}
	// The NPWP is free again.
	if _, err := f.svc.CreateEntity(f.ctx(), sa, httpapi.EntityCreate{
		LegalName: "PT Lain", JkkRiskRate: "0.0054", Npwp: ptr("0012345678901000"),
	}); err != nil {
		t.Fatalf("reuse cleared NPWP: %v", err)
	}
	if n := f.auditCount(ActionEntityUpdate, e.ID); n != 1 {
		t.Fatalf("update audit rows = %d, want 1", n)
	}

	_, err = f.svc.UpdateEntity(f.ctx(), sa, uuid.New(), httpapi.EntityUpdate{LegalName: ptr("X")})
	wantError(t, err, http.StatusNotFound)
}

func TestEntityAndBranchScope(t *testing.T) {
	f := newFixture(t)
	a, b := f.entity("PT A"), f.entity("PT B")
	a1, a2 := f.branch(a.ID, "Jakarta"), f.branch(a.ID, "Bandung")
	b1, b2 := f.branch(b.ID, "Surabaya"), f.branch(b.ID, "Medan")
	dept := f.department(nil, "Keuangan")

	ids := func(es []httpapi.Entity) []uuid.UUID {
		out := []uuid.UUID{}
		for _, e := range es {
			out = append(out, e.ID)
		}
		return out
	}
	branchIDs := func(bs []httpapi.Branch) []uuid.UUID {
		out := []uuid.UUID{}
		for _, b := range bs {
			out = append(out, b.ID)
		}
		return out
	}
	sameSet := func(t *testing.T, got, want []uuid.UUID) {
		t.Helper()
		slices.SortFunc(got, func(x, y uuid.UUID) int { return strings.Compare(x.String(), y.String()) })
		slices.SortFunc(want, func(x, y uuid.UUID) int { return strings.Compare(x.String(), y.String()) })
		if !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}

	cases := []struct {
		name         string
		c            Caller
		entities     []uuid.UUID
		branches     []uuid.UUID
		hiddenEntity uuid.UUID
		hiddenBranch uuid.UUID
	}{
		{"super admin", f.superAdmin(), []uuid.UUID{a.ID, b.ID}, []uuid.UUID{a1.ID, a2.ID, b1.ID, b2.ID}, uuid.Nil, uuid.Nil},
		{"hr admin entity A", f.hrAdmin(entityScope(a.ID)), []uuid.UUID{a.ID}, []uuid.UUID{a1.ID, a2.ID}, b.ID, b1.ID},
		{"hr admin branch B1", f.hrAdmin(branchScope(b1.ID)), []uuid.UUID{}, []uuid.UUID{b1.ID}, b.ID, b2.ID},
		{"payroll admin entity B", f.payrollAdmin(entityScope(b.ID)), []uuid.UUID{b.ID}, []uuid.UUID{b1.ID, b2.ID}, a.ID, a1.ID},
		{"hr admin department only", f.hrAdmin(departmentScope(dept.ID)), []uuid.UUID{}, []uuid.UUID{}, a.ID, a1.ID},
		{"hr admin without scope", f.hrAdmin(), []uuid.UUID{}, []uuid.UUID{}, a.ID, a1.ID},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			es, err := f.svc.ListEntities(f.ctx(), tc.c)
			if err != nil {
				t.Fatal(err)
			}
			sameSet(t, ids(es), tc.entities)
			bs, err := f.svc.ListBranches(f.ctx(), tc.c, nil)
			if err != nil {
				t.Fatal(err)
			}
			sameSet(t, branchIDs(bs), tc.branches)
			if tc.hiddenEntity != uuid.Nil {
				_, err := f.svc.GetEntity(f.ctx(), tc.c, tc.hiddenEntity)
				wantError(t, err, http.StatusNotFound)
			}
			if tc.hiddenBranch != uuid.Nil {
				_, err := f.svc.GetBranch(f.ctx(), tc.c, tc.hiddenBranch)
				wantError(t, err, http.StatusNotFound)
			}
		})
	}

	t.Run("entity filter", func(t *testing.T) {
		bs, err := f.svc.ListBranches(f.ctx(), f.superAdmin(), &b.ID)
		if err != nil {
			t.Fatal(err)
		}
		sameSet(t, branchIDs(bs), []uuid.UUID{b1.ID, b2.ID})
		if bs[0].EntityName != "PT B" {
			t.Fatalf("entity_name = %q", bs[0].EntityName)
		}
	})

	t.Run("manage reach", func(t *testing.T) {
		hrA, hrB1 := f.hrAdmin(entityScope(a.ID)), f.hrAdmin(branchScope(b1.ID))
		if _, err := f.svc.CreateBranch(f.ctx(), hrA, httpapi.BranchCreate{EntityID: a.ID, Name: "Bogor", TimeZone: httpapi.TimeZoneAsiaJakarta}); err != nil {
			t.Fatalf("hr admin creates in own entity: %v", err)
		}
		_, err := f.svc.CreateBranch(f.ctx(), hrA, httpapi.BranchCreate{EntityID: b.ID, Name: "Bogor", TimeZone: httpapi.TimeZoneAsiaJakarta})
		wantField(t, err, "entity_id", httpapi.FieldCodeInvalid)
		// A branch scope never covers its entity: no new branches there.
		_, err = f.svc.CreateBranch(f.ctx(), hrB1, httpapi.BranchCreate{EntityID: b.ID, Name: "Malang", TimeZone: httpapi.TimeZoneAsiaJakarta})
		wantField(t, err, "entity_id", httpapi.FieldCodeInvalid)
		// ...but the branch itself is in reach.
		if _, err := f.svc.UpdateBranch(f.ctx(), hrB1, b1.ID, httpapi.BranchUpdate{Address: nullable.NewNullableWithValue("Jl. Pemuda 2")}); err != nil {
			t.Fatalf("hr admin updates own branch: %v", err)
		}
		_, err = f.svc.UpdateBranch(f.ctx(), hrB1, b2.ID, httpapi.BranchUpdate{Address: nullable.NewNullableWithValue("x")})
		wantError(t, err, http.StatusNotFound)
		_, err = f.svc.UpdateEntity(f.ctx(), hrA, b.ID, httpapi.EntityUpdate{LegalName: ptr("x")})
		wantError(t, err, http.StatusNotFound)
		err = f.svc.DeleteBranch(f.ctx(), hrA, b2.ID)
		wantError(t, err, http.StatusNotFound)
	})
}

func TestBranchValidationAndDelete(t *testing.T) {
	f := newFixture(t)
	sa := f.superAdmin()
	e := f.entity("PT A")

	_, err := f.svc.CreateBranch(f.ctx(), sa, httpapi.BranchCreate{
		EntityID: e.ID, Name: " ", TimeZone: httpapi.TimeZoneAsiaJakarta, Latitude: ptr(-6.2), MinWageRegionCode: ptr("ID-XX"),
	})
	wantField(t, err, "name", httpapi.FieldCodeRequired)
	wantField(t, err, "longitude", httpapi.FieldCodeRequired)
	wantField(t, err, "min_wage_region_code", httpapi.FieldCodeInvalid)

	b, err := f.svc.CreateBranch(f.ctx(), sa, httpapi.BranchCreate{
		EntityID: e.ID, Name: "Jakarta Pusat", TimeZone: httpapi.TimeZoneAsiaJakarta,
		Latitude: ptr(-6.2), Longitude: ptr(106.8), MinWageRegionCode: ptr("ID-JK"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if b.GeofenceRadiusM != defaultGeofenceM || b.MinWageRegionCode == nil || *b.MinWageRegionCode != "ID-JK" || b.EntityName != "PT A" {
		t.Fatalf("branch = %+v", b)
	}
	_, err = f.svc.CreateBranch(f.ctx(), sa, httpapi.BranchCreate{EntityID: e.ID, Name: "jakarta pusat", TimeZone: httpapi.TimeZoneAsiaJakarta})
	wantField(t, err, "name", httpapi.FieldCodeDuplicate)

	// Clearing one coordinate alone is refused.
	_, err = f.svc.UpdateBranch(f.ctx(), sa, b.ID, httpapi.BranchUpdate{Latitude: nullable.NewNullNullable[float64]()})
	wantField(t, err, "latitude", httpapi.FieldCodeRequired)
	upd, err := f.svc.UpdateBranch(f.ctx(), sa, b.ID, httpapi.BranchUpdate{
		Latitude: nullable.NewNullNullable[float64](), Longitude: nullable.NewNullNullable[float64](),
		MinWageRegionCode: nullable.NewNullNullable[string](), GeofenceRadiusM: ptr[int32](250),
	})
	if err != nil {
		t.Fatal(err)
	}
	if upd.Latitude != nil || upd.Longitude != nil || upd.MinWageRegionCode != nil || upd.GeofenceRadiusM != 250 || upd.Name != b.Name {
		t.Fatalf("updated = %+v", upd)
	}

	// A user scoped to the branch loses that scope row with it.
	userID := uuid.New()
	f.tx(func(tx pgx.Tx) error {
		if _, err := tx.Exec(f.ctx(), "INSERT INTO users (id, tenant_id, email) VALUES ($1, $2, $3)",
			userID, f.tenant.ID, "hr-"+userID.String()[:8]+"@uji.test"); err != nil {
			return err
		}
		_, err := tx.Exec(f.ctx(), "INSERT INTO user_scopes (tenant_id, user_id, scope_type, scope_id) VALUES ($1, $2, 'branch', $3)",
			f.tenant.ID, userID, b.ID)
		return err
	})

	f.counter.n[b.ID] = 3
	err = f.svc.DeleteBranch(f.ctx(), sa, b.ID)
	he := asError(t, err, http.StatusConflict)
	if he.Detail != "Cabang Jakarta Pusat masih punya 3 karyawan aktif. Pindahkan mereka ke cabang lain sebelum menghapus." {
		t.Fatalf("detail = %q", he.Detail)
	}
	if _, err := f.svc.GetBranch(f.ctx(), sa, b.ID); err != nil {
		t.Fatalf("refused delete removed the branch: %v", err)
	}

	f.counter.n[b.ID] = 0
	if err := f.svc.DeleteBranch(f.ctx(), sa, b.ID); err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.GetBranch(f.ctx(), sa, b.ID)
	wantError(t, err, http.StatusNotFound)
	var scopes int
	f.tx(func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx(), "SELECT count(*) FROM user_scopes WHERE scope_id = $1", b.ID).Scan(&scopes)
	})
	if scopes != 0 {
		t.Fatalf("user_scopes left = %d", scopes)
	}
	for _, action := range []string{ActionBranchCreate, ActionBranchUpdate, ActionBranchDelete} {
		if f.auditCount(action, b.ID) == 0 {
			t.Fatalf("no audit row for %s", action)
		}
	}
	if a := f.auditAfter(ActionBranchDelete, b.ID); !strings.Contains(a, `"user_scopes_removed": 1`) {
		t.Fatalf("delete audit = %s", a)
	}
}

func TestDepartments(t *testing.T) {
	f := newFixture(t)
	sa := f.superAdmin()

	root := f.department(nil, "Produksi")
	child := f.department(&root.ID, "Gudang")
	grandchild := f.department(&child.ID, "Gudang Timur")

	_, err := f.svc.CreateDepartment(f.ctx(), sa, httpapi.DepartmentCreate{Name: "produksi"})
	wantField(t, err, "name", httpapi.FieldCodeDuplicate)
	if _, err := f.svc.CreateDepartment(f.ctx(), sa, httpapi.DepartmentCreate{ParentID: &child.ID, Name: "Produksi"}); err != nil {
		t.Fatalf("same name under another parent: %v", err)
	}
	_, err = f.svc.CreateDepartment(f.ctx(), sa, httpapi.DepartmentCreate{ParentID: ptr(uuid.New()), Name: "X"})
	wantField(t, err, "parent_id", httpapi.FieldCodeInvalid)

	// No cycles: not under itself, not under a descendant.
	_, err = f.svc.UpdateDepartment(f.ctx(), sa, root.ID, httpapi.DepartmentUpdate{ParentID: nullable.NewNullableWithValue(root.ID)})
	wantField(t, err, "parent_id", httpapi.FieldCodeInvalid)
	_, err = f.svc.UpdateDepartment(f.ctx(), sa, root.ID, httpapi.DepartmentUpdate{ParentID: nullable.NewNullableWithValue(grandchild.ID)})
	wantField(t, err, "parent_id", httpapi.FieldCodeInvalid)

	// Depth: a chain of MaxDepartmentDepth fits, one more does not.
	parent := root.ID
	for i := 2; i <= MaxDepartmentDepth; i++ {
		parent = f.department(&parent, fmt.Sprintf("Tingkat %d", i)).ID
	}
	_, err = f.svc.CreateDepartment(f.ctx(), sa, httpapi.DepartmentCreate{ParentID: &parent, Name: "Terlalu dalam"})
	fe := wantField(t, err, "parent_id", httpapi.FieldCodeInvalid)
	if fe.Message != depthMessage {
		t.Fatalf("message = %q", fe.Message)
	}
	// Moving a two-level subtree (child → grandchild) under level 9 would
	// reach level 11.
	var level9 uuid.UUID
	f.tx(func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx(), "SELECT id FROM departments WHERE name = 'Tingkat 9'").Scan(&level9)
	})
	_, err = f.svc.UpdateDepartment(f.ctx(), sa, child.ID, httpapi.DepartmentUpdate{ParentID: nullable.NewNullableWithValue(level9)})
	wantField(t, err, "parent_id", httpapi.FieldCodeInvalid)

	moved, err := f.svc.UpdateDepartment(f.ctx(), sa, grandchild.ID, httpapi.DepartmentUpdate{
		ParentID: nullable.NewNullNullable[uuid.UUID](), CostCenter: nullable.NewNullableWithValue(" CC-01 "),
	})
	if err != nil {
		t.Fatal(err)
	}
	if moved.ParentID != nil || moved.CostCenter == nil || *moved.CostCenter != "CC-01" || moved.Name != "Gudang Timur" {
		t.Fatalf("moved = %+v", moved)
	}

	// Deletes: subdepartments, positions and active employees block.
	err = f.svc.DeleteDepartment(f.ctx(), sa, root.ID)
	he := asError(t, err, http.StatusConflict)
	if !strings.Contains(he.Detail, "subdepartemen") {
		t.Fatalf("detail = %q", he.Detail)
	}
	pos, err := f.svc.CreatePosition(f.ctx(), sa, httpapi.PositionCreate{DepartmentID: &grandchild.ID, Name: "Kepala gudang"})
	if err != nil {
		t.Fatal(err)
	}
	err = f.svc.DeleteDepartment(f.ctx(), sa, grandchild.ID)
	he = asError(t, err, http.StatusConflict)
	if !strings.Contains(he.Detail, "1 jabatan") {
		t.Fatalf("detail = %q", he.Detail)
	}
	if err := f.svc.DeletePosition(f.ctx(), sa, pos.ID); err != nil {
		t.Fatal(err)
	}
	f.counter.n[grandchild.ID] = 2
	err = f.svc.DeleteDepartment(f.ctx(), sa, grandchild.ID)
	he = asError(t, err, http.StatusConflict)
	if he.Detail != "Departemen Gudang Timur masih punya 2 karyawan aktif. Pindahkan mereka ke departemen lain sebelum menghapus." {
		t.Fatalf("detail = %q", he.Detail)
	}
	f.counter.n[grandchild.ID] = 0
	if err := f.svc.DeleteDepartment(f.ctx(), sa, grandchild.ID); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{ActionDepartmentCreate, ActionDepartmentUpdate, ActionDepartmentDelete} {
		if f.auditCount(action, grandchild.ID) != 1 {
			t.Fatalf("audit rows for %s != 1", action)
		}
	}

	list, err := f.svc.ListDepartments(f.ctx(), f.payrollAdmin())
	if err != nil {
		t.Fatal(err)
	}
	// root, child, "Produksi" under child and levels 2..10 (9); the
	// grandchild is gone.
	if len(list) != 12 {
		t.Fatalf("departments = %d, want 12", len(list))
	}
}

func TestPositions(t *testing.T) {
	f := newFixture(t)
	sa := f.superAdmin()
	d := f.department(nil, "Keuangan")

	p, err := f.svc.CreatePosition(f.ctx(), sa, httpapi.PositionCreate{DepartmentID: &d.ID, Name: "Staf akuntansi"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.CreatePosition(f.ctx(), sa, httpapi.PositionCreate{DepartmentID: &d.ID, Name: "staf akuntansi"})
	wantField(t, err, "name", httpapi.FieldCodeDuplicate)
	if _, err := f.svc.CreatePosition(f.ctx(), sa, httpapi.PositionCreate{Name: "Staf akuntansi"}); err != nil {
		t.Fatalf("same name without department: %v", err)
	}
	_, err = f.svc.CreatePosition(f.ctx(), f.hrAdmin(), httpapi.PositionCreate{DepartmentID: ptr(uuid.New()), Name: "X"})
	wantField(t, err, "department_id", httpapi.FieldCodeInvalid)

	upd, err := f.svc.UpdatePosition(f.ctx(), sa, p.ID, httpapi.PositionUpdate{DepartmentID: nullable.NewNullNullable[uuid.UUID]()})
	if err == nil {
		t.Fatalf("moving onto a taken name without department = %+v, want duplicate", upd)
	}
	wantField(t, err, "name", httpapi.FieldCodeDuplicate)

	f.counter.n[p.ID] = 1
	err = f.svc.DeletePosition(f.ctx(), sa, p.ID)
	he := asError(t, err, http.StatusConflict)
	if !strings.Contains(he.Detail, "1 karyawan aktif") {
		t.Fatalf("detail = %q", he.Detail)
	}
	f.counter.n[p.ID] = 0
	if err := f.svc.DeletePosition(f.ctx(), sa, p.ID); err != nil {
		t.Fatal(err)
	}
	err = f.svc.DeletePosition(f.ctx(), sa, p.ID)
	wantError(t, err, http.StatusNotFound)
	if f.auditCount(ActionPositionDelete, p.ID) != 1 {
		t.Fatal("no position.delete audit row")
	}
}

func TestGradeSalaryRange(t *testing.T) {
	f := newFixture(t)
	sa, hr, pa := f.superAdmin(), f.hrAdmin(), f.payrollAdmin()

	_, err := f.svc.CreateGrade(f.ctx(), sa, httpapi.GradeCreate{Name: "G1", SalaryMin: ptr[int64](9_000_000), SalaryMax: ptr[int64](5_000_000)})
	wantField(t, err, "salary_max", httpapi.FieldCodeTooSmall)

	g, err := f.svc.CreateGrade(f.ctx(), sa, httpapi.GradeCreate{Name: "G1", SalaryMin: ptr[int64](5_000_000), SalaryMax: ptr[int64](9_000_000)})
	if err != nil {
		t.Fatal(err)
	}
	if g.SalaryRangeHidden || *g.SalaryMin != 5_000_000 || *g.SalaryMax != 9_000_000 {
		t.Fatalf("grade = %+v", g)
	}
	_, err = f.svc.CreateGrade(f.ctx(), sa, httpapi.GradeCreate{Name: "g1"})
	wantField(t, err, "name", httpapi.FieldCodeDuplicate)

	// HR Admin: names yes, the range never.
	_, err = f.svc.CreateGrade(f.ctx(), hr, httpapi.GradeCreate{Name: "G2", SalaryMin: ptr[int64](1)})
	wantError(t, err, http.StatusForbidden)
	g2, err := f.svc.CreateGrade(f.ctx(), hr, httpapi.GradeCreate{Name: "G2"})
	if err != nil {
		t.Fatal(err)
	}
	if !g2.SalaryRangeHidden || g2.SalaryMin != nil {
		t.Fatalf("hr admin create = %+v", g2)
	}
	_, err = f.svc.UpdateGrade(f.ctx(), hr, g.ID, httpapi.GradeUpdate{SalaryMax: nullable.NewNullNullable[int64]()})
	wantError(t, err, http.StatusForbidden)
	renamed, err := f.svc.UpdateGrade(f.ctx(), hr, g.ID, httpapi.GradeUpdate{Name: ptr("Grade 1")})
	if err != nil {
		t.Fatal(err)
	}
	if !renamed.SalaryRangeHidden || renamed.SalaryMin != nil || renamed.SalaryMax != nil {
		t.Fatalf("hr admin sees the range: %+v", renamed)
	}
	list, err := f.svc.ListGrades(f.ctx(), hr)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range list {
		if !x.SalaryRangeHidden || x.SalaryMin != nil || x.SalaryMax != nil {
			t.Fatalf("hr admin list shows a range: %+v", x)
		}
	}

	// Payroll Admin: the range yes, names never.
	_, err = f.svc.UpdateGrade(f.ctx(), pa, g.ID, httpapi.GradeUpdate{Name: ptr("x")})
	wantError(t, err, http.StatusForbidden)
	_, err = f.svc.UpdateGrade(f.ctx(), pa, g.ID, httpapi.GradeUpdate{SalaryMin: nullable.NewNullableWithValue[int64](10_000_000)})
	wantField(t, err, "salary_max", httpapi.FieldCodeTooSmall)
	upd, err := f.svc.UpdateGrade(f.ctx(), pa, g.ID, httpapi.GradeUpdate{SalaryMax: nullable.NewNullNullable[int64]()})
	if err != nil {
		t.Fatal(err)
	}
	if upd.Name != "Grade 1" || upd.SalaryRangeHidden || *upd.SalaryMin != 5_000_000 || upd.SalaryMax != nil {
		t.Fatalf("payroll admin update = %+v", upd)
	}
	list, err = f.svc.ListGrades(f.ctx(), pa)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("grades = %d", len(list))
	}
	for _, x := range list {
		if x.SalaryRangeHidden {
			t.Fatalf("payroll admin list hides the range: %+v", x)
		}
	}

	// Salary amounts are sealed at rest and never in the audit log.
	f.tx(func(tx pgx.Tx) error {
		var sealed []byte
		if err := tx.QueryRow(f.ctx(), "SELECT salary_min FROM grades WHERE id = $1", g.ID).Scan(&sealed); err != nil {
			return err
		}
		if strings.Contains(string(sealed), "5000000") {
			t.Errorf("salary_min stored in plain text")
		}
		return nil
	})
	for _, action := range []string{ActionGradeCreate, ActionGradeUpdate} {
		a := f.auditAfter(action, g.ID)
		if strings.Contains(a, "5000000") || strings.Contains(a, "9000000") || !strings.Contains(a, "salary_range_set") {
			t.Fatalf("%s audit = %s", action, a)
		}
	}

	f.counter.n[g.ID] = 4
	err = f.svc.DeleteGrade(f.ctx(), hr, g.ID)
	wantError(t, err, http.StatusConflict)
	f.counter.n[g.ID] = 0
	if err := f.svc.DeleteGrade(f.ctx(), hr, g.ID); err != nil {
		t.Fatal(err)
	}
}

func TestOrgChartReach(t *testing.T) {
	f := newFixture(t)
	entA, entB := uuid.New(), uuid.New()
	brA, brB := uuid.New(), uuid.New()
	// boss (A) ← mgr (A) ← {emp, peer} (A); boss ← other (B), other ← far (B).
	boss, mgr, emp, peer, other, far := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	f.chart.rows = []chartRow{
		{"Boss", rbac.Row{EmployeeID: boss, EntityID: entA, BranchID: brA}},
		{"Manager", rbac.Row{EmployeeID: mgr, EntityID: entA, BranchID: brA, ManagerEmployeeID: &boss}},
		{"Employee", rbac.Row{EmployeeID: emp, EntityID: entA, BranchID: brA, ManagerEmployeeID: &mgr}},
		{"Peer", rbac.Row{EmployeeID: peer, EntityID: entA, BranchID: brA, ManagerEmployeeID: &mgr}},
		{"Other", rbac.Row{EmployeeID: other, EntityID: entB, BranchID: brB, ManagerEmployeeID: &boss}},
		{"Far", rbac.Row{EmployeeID: far, EntityID: entB, BranchID: brB, ManagerEmployeeID: &other}},
	}
	employee := string(rbac.Employee)
	cases := []struct {
		name string
		c    Caller
		want []string
	}{
		{"super admin", f.superAdmin(), []string{"Boss", "Manager", "Employee", "Peer", "Other", "Far"}},
		{"hr admin entity B", f.hrAdmin(entityScope(entB)), []string{"Other", "Far"}},
		{"payroll admin branch A", f.payrollAdmin(branchScope(brA)), []string{"Boss", "Manager", "Employee", "Peer"}},
		{"atasan", f.caller([]string{employee}, nil, &mgr, rbac.Reporting{IsManager: true, ReportsTo: &boss}),
			// Own team (direct reports), plus the Karyawan circle: own
			// manager, peers (Other) and self.
			[]string{"Boss", "Manager", "Employee", "Peer", "Other"}},
		{"karyawan", f.caller([]string{employee}, nil, &emp, rbac.Reporting{ReportsTo: &mgr}),
			[]string{"Manager", "Employee", "Peer"}},
		{"atasan without manager", f.caller([]string{employee}, nil, &boss, rbac.Reporting{IsManager: true}),
			[]string{"Boss", "Manager", "Other"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			nodes, err := f.svc.OrgChart(f.ctx(), tc.c, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, n := range nodes {
				got = append(got, n.FullName)
			}
			slices.Sort(got)
			want := slices.Clone(tc.want)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Fatalf("chart = %v, want %v", got, want)
			}
		})
	}

	t.Run("picker narrows", func(t *testing.T) {
		nodes, err := f.svc.OrgChart(f.ctx(), f.superAdmin(), &entB, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(nodes) != 2 {
			t.Fatalf("entity B nodes = %d, want 2", len(nodes))
		}
		nodes, err = f.svc.OrgChart(f.ctx(), f.superAdmin(), nil, &brA)
		if err != nil {
			t.Fatal(err)
		}
		if len(nodes) != 4 {
			t.Fatalf("branch A nodes = %d, want 4", len(nodes))
		}
	})

	t.Run("no reach skips the source", func(t *testing.T) {
		calls := f.chart.calls
		for _, c := range []Caller{
			f.hrAdmin(),
			f.caller([]string{employee}, nil, nil, rbac.Reporting{}),
		} {
			nodes, err := f.svc.OrgChart(f.ctx(), c, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(nodes) != 0 {
				t.Fatalf("nodes = %v", nodes)
			}
		}
		if f.chart.calls != calls {
			t.Fatal("source asked without reach")
		}
	})

	t.Run("default source is empty", func(t *testing.T) {
		svc := NewService(f.app, f.keys)
		nodes, err := svc.OrgChart(f.ctx(), f.superAdmin(), nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if nodes == nil || len(nodes) != 0 {
			t.Fatalf("nodes = %#v, want empty non-nil", nodes)
		}
	})
}

func TestDefaultCounterAllowsDelete(t *testing.T) {
	f := newFixture(t)
	svc := NewService(f.app, f.keys)
	e := f.entity("PT A")
	b := f.branch(e.ID, "Jakarta")
	if err := svc.DeleteBranch(f.ctx(), f.superAdmin(), b.ID); err != nil {
		t.Fatalf("delete with the default counter: %v", err)
	}
}

func TestTenantIsolation(t *testing.T) {
	app, owner := dbtest.Open(t)
	keys := newKeyring(t)
	f1, f2 := newFixtureOn(t, app, owner, keys), newFixtureOn(t, app, owner, keys)
	e := f1.entity("PT Satu")
	b := f1.branch(e.ID, "Jakarta")
	d := f1.department(nil, "Keuangan")
	g, err := f1.svc.CreateGrade(f1.ctx(), f1.superAdmin(), httpapi.GradeCreate{Name: "G1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f1.svc.UpdateCompanyProfile(f1.ctx(), f1.superAdmin(), httpapi.TenantUpdate{Name: ptr("Grup Satu")}); err != nil {
		t.Fatal(err)
	}

	sa2 := f2.superAdmin()
	_, err = f2.svc.GetEntity(f2.ctx(), sa2, e.ID)
	wantError(t, err, http.StatusNotFound)
	_, err = f2.svc.GetBranch(f2.ctx(), sa2, b.ID)
	wantError(t, err, http.StatusNotFound)
	_, err = f2.svc.UpdateDepartment(f2.ctx(), sa2, d.ID, httpapi.DepartmentUpdate{Name: ptr("x")})
	wantError(t, err, http.StatusNotFound)
	err = f2.svc.DeleteGrade(f2.ctx(), sa2, g.ID)
	wantError(t, err, http.StatusNotFound)
	// A branch cannot hang off another tenant's entity.
	_, err = f2.svc.CreateBranch(f2.ctx(), sa2, httpapi.BranchCreate{EntityID: e.ID, Name: "X", TimeZone: httpapi.TimeZoneAsiaJakarta})
	wantField(t, err, "entity_id", httpapi.FieldCodeInvalid)
	_, err = f2.svc.CreatePosition(f2.ctx(), sa2, httpapi.PositionCreate{DepartmentID: &d.ID, Name: "X"})
	wantField(t, err, "department_id", httpapi.FieldCodeInvalid)

	for _, list := range []func() (int, error){
		func() (int, error) { x, err := f2.svc.ListEntities(f2.ctx(), sa2); return len(x), err },
		func() (int, error) { x, err := f2.svc.ListBranches(f2.ctx(), sa2, nil); return len(x), err },
		func() (int, error) { x, err := f2.svc.ListDepartments(f2.ctx(), sa2); return len(x), err },
		func() (int, error) { x, err := f2.svc.ListGrades(f2.ctx(), sa2); return len(x), err },
	} {
		n, err := list()
		if err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("tenant 2 sees %d rows of tenant 1", n)
		}
	}
	p2, err := f2.svc.GetCompanyProfile(f2.ctx(), sa2)
	if err != nil {
		t.Fatal(err)
	}
	if p2.Name != f2.tenant.Name {
		t.Fatalf("tenant 2 profile name = %q", p2.Name)
	}
}

func TestListMinWageRegions(t *testing.T) {
	f := newFixture(t)
	regions, err := f.svc.ListMinWageRegions(f.ctx(), f.hrAdmin())
	if err != nil {
		t.Fatal(err)
	}
	if len(regions) < 38 {
		t.Fatalf("regions = %d, want at least the 38 provinces", len(regions))
	}
	found := false
	for _, r := range regions {
		if r.Code == "ID-JK" {
			found = r.Name != "" && r.Province != ""
		}
	}
	if !found {
		t.Fatal("ID-JK missing or unnamed")
	}
}
