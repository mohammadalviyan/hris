package attendance

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/oapi-codegen/nullable"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mohammadalviyan/hris/backend/internal/facematch"
	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/org"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/platform/dbtest"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

type fixture struct {
	t      *testing.T
	app    *pgxpool.Pool
	owner  *pgxpool.Pool
	tenant tenant.Tenant
	org    *org.Service
	svc    *Service
	keys   *fieldcrypt.Keyring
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
	keys := newKeyring(t)
	slug := dbtest.RandomSlug(t)
	created, err := tenant.Create(t.Context(), owner, keys, tenant.CreateParams{
		Slug: slug, Name: "PT Uji " + slug, AdminEmail: "admin@" + slug + ".test",
	}, time.Now())
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	return &fixture{
		t: t, app: app, owner: owner, tenant: created.Tenant, org: org.NewService(app, keys), keys: keys,
		svc: NewService(app, WithFaceMatch(keys, facematch.NewFake())),
	}
}

func (f *fixture) ctx() context.Context { return f.t.Context() }

func (f *fixture) tx(fn func(pgx.Tx) error) {
	f.t.Helper()
	if err := platform.InTenantTx(f.ctx(), f.app, f.tenant.Session(uuid.Nil), pgx.TxOptions{}, fn); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) caller(roles []string, scopes []rbac.ScopeRow, employee *uuid.UUID) Caller {
	return Caller{Tenant: f.tenant, Subject: rbac.NewSubject(uuid.New(), employee, roles, scopes, rbac.Reporting{})}
}

func (f *fixture) superAdmin() Caller { return f.caller([]string{string(rbac.SuperAdmin)}, nil, nil) }

func (f *fixture) hrAdmin(scopes ...rbac.ScopeRow) Caller {
	return f.caller([]string{string(rbac.HRAdmin)}, scopes, nil)
}

func (f *fixture) orgCaller() org.Caller {
	return org.Caller{Tenant: f.tenant, Subject: rbac.NewSubject(uuid.New(), nil, []string{string(rbac.SuperAdmin)}, nil, rbac.Reporting{})}
}

func entityScope(id uuid.UUID) rbac.ScopeRow { return rbac.ScopeRow{Type: rbac.ScopeEntity, ID: id} }
func branchScope(id uuid.UUID) rbac.ScopeRow { return rbac.ScopeRow{Type: rbac.ScopeBranch, ID: id} }

func (f *fixture) entity(name string) httpapi.Entity {
	f.t.Helper()
	e, err := f.org.CreateEntity(f.ctx(), f.orgCaller(), httpapi.EntityCreate{LegalName: name, JkkRiskRate: "0.0024"})
	if err != nil {
		f.t.Fatalf("create entity %s: %v", name, err)
	}
	return e
}

func (f *fixture) branch(entityID uuid.UUID, name string, withPoint bool) httpapi.Branch {
	f.t.Helper()
	in := httpapi.BranchCreate{EntityID: entityID, Name: name, TimeZone: httpapi.TimeZoneAsiaJakarta}
	if withPoint {
		in.Latitude, in.Longitude = ptr(-6.2), ptr(106.8)
	}
	b, err := f.org.CreateBranch(f.ctx(), f.orgCaller(), in)
	if err != nil {
		f.t.Fatalf("create branch %s: %v", name, err)
	}
	return b
}

func (f *fixture) schedule(name string) httpapi.WorkSchedule {
	f.t.Helper()
	s, err := f.svc.CreateWorkSchedule(f.ctx(), f.superAdmin(), officeHours(name))
	if err != nil {
		f.t.Fatalf("create schedule %s: %v", name, err)
	}
	return s
}

// employeeIn inserts an employee whose current job is in the branch and
// returns its id.
func (f *fixture) employeeIn(entityID, branchID uuid.UUID) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	f.tx(func(tx pgx.Tx) error {
		n := uuid.NewString()[:8]
		b := make([]byte, 32)
		_, _ = rand.Read(b)
		if err := tx.QueryRow(f.ctx(), `INSERT INTO employees (tenant_id, employee_number, full_name, nik, nik_bidx, email, join_date)
			VALUES ($1, $2, 'Karyawan Uji', $3, $3, $4, '2020-01-01') RETURNING id`,
			f.tenant.ID, "E"+n, b, n+"@uji.test").Scan(&id); err != nil {
			return err
		}
		_, err := tx.Exec(f.ctx(), `INSERT INTO employee_jobs (tenant_id, employee_id, effective_from, entity_id, branch_id, work_pattern)
			VALUES ($1, $2, '2020-01-01', $3, $4, '5_day')`, f.tenant.ID, id, entityID, branchID)
		return err
	})
	return id
}

func (f *fixture) auditCount(action string, entityID uuid.UUID) int {
	f.t.Helper()
	var n int
	f.tx(func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx(), "SELECT count(*) FROM audit_logs WHERE action = $1 AND entity_id = $2", action, entityID).Scan(&n)
	})
	return n
}

func officeHours(name string) httpapi.WorkScheduleInput {
	return httpapi.WorkScheduleInput{
		Name: name, DaysOfWeek: []int32{5, 1, 2, 3, 4, 1}, StartTime: "08:00", EndTime: "17:00",
		BreakMinutes: 60, LateToleranceMin: 15,
	}
}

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

// wantStatus fails the test unless err is an httpapi.Error with status.
func wantStatus(t *testing.T, err error, status int) {
	t.Helper()
	_ = asError(t, err, status)
}

func wantField(t *testing.T, err error, field, code string) {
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
			return
		}
	}
	t.Fatalf("no field error for %s in %+v", field, he.Fields)
}

func ptr[T any](v T) *T { return &v }

func date(s string) openapi_types.Date {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return openapi_types.Date{Time: d}
}

func TestWorkSchedules(t *testing.T) {
	f := newFixture(t)
	sa := f.superAdmin()

	s, err := f.svc.CreateWorkSchedule(f.ctx(), sa, officeHours("  Kantor pusat  "))
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "Kantor pusat" || len(s.DaysOfWeek) != 5 || s.DaysOfWeek[0] != 1 || s.DaysOfWeek[4] != 5 ||
		s.StartTime != "08:00" || s.EndTime != "17:00" || s.BranchCount != 0 {
		t.Fatalf("created = %+v", s)
	}
	if n := f.auditCount(ActionWorkScheduleCreate, s.ID); n != 1 {
		t.Fatalf("create audit rows = %d", n)
	}

	_, err = f.svc.CreateWorkSchedule(f.ctx(), f.hrAdmin(), officeHours("KANTOR PUSAT"))
	wantField(t, err, "name", httpapi.FieldCodeDuplicate)

	bad := officeHours("Malam")
	bad.StartTime, bad.EndTime = "22:00", "06:00"
	_, err = f.svc.CreateWorkSchedule(f.ctx(), sa, bad)
	wantField(t, err, "end_time", httpapi.FieldCodeInvalid)

	bad = officeHours("Pendek")
	bad.StartTime, bad.EndTime, bad.BreakMinutes = "08:00", "09:00", 60
	_, err = f.svc.CreateWorkSchedule(f.ctx(), sa, bad)
	wantField(t, err, "break_minutes", httpapi.FieldCodeInvalid)

	bad = officeHours(" ")
	bad.DaysOfWeek, bad.StartTime = []int32{}, "8:00"
	_, err = f.svc.CreateWorkSchedule(f.ctx(), sa, bad)
	wantField(t, err, "name", httpapi.FieldCodeRequired)
	wantField(t, err, "days_of_week", httpapi.FieldCodeRequired)
	wantField(t, err, "start_time", httpapi.FieldCodeInvalidFormat)

	in := officeHours("Kantor pusat")
	in.DaysOfWeek, in.EndTime, in.LateToleranceMin = []int32{6, 1, 2, 3, 4, 5}, "16:30", 0
	upd, err := f.svc.UpdateWorkSchedule(f.ctx(), sa, s.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(upd.DaysOfWeek) != 6 || upd.EndTime != "16:30" || upd.LateToleranceMin != 0 {
		t.Fatalf("updated = %+v", upd)
	}
	if n := f.auditCount(ActionWorkScheduleUpdate, s.ID); n != 1 {
		t.Fatalf("update audit rows = %d", n)
	}
	_, err = f.svc.UpdateWorkSchedule(f.ctx(), sa, uuid.New(), in)
	wantStatus(t, err, http.StatusNotFound)

	// In use by a policy: 409, with the count in the detail.
	e := f.entity("PT Jadwal")
	b := f.branch(e.ID, "Bandung", false)
	if _, err := f.svc.SetBranchAttendancePolicy(f.ctx(), sa, b.ID, httpapi.AttendancePolicyInput{ScheduleID: s.ID, RequireFace: true}); err != nil {
		t.Fatal(err)
	}
	list, err := f.svc.ListWorkSchedules(f.ctx(), f.hrAdmin())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].BranchCount != 1 {
		t.Fatalf("list = %+v", list)
	}
	he := asError(t, f.svc.DeleteWorkSchedule(f.ctx(), sa, s.ID), http.StatusConflict)
	if he.Detail == "" {
		t.Fatal("409 without detail")
	}

	other := f.schedule("Shift pagi")
	if err := f.svc.DeleteWorkSchedule(f.ctx(), sa, other.ID); err != nil {
		t.Fatal(err)
	}
	if n := f.auditCount(ActionWorkScheduleDelete, other.ID); n != 1 {
		t.Fatalf("delete audit rows = %d", n)
	}
	wantStatus(t, f.svc.DeleteWorkSchedule(f.ctx(), sa, other.ID), http.StatusNotFound)
}

func TestAttendancePolicies(t *testing.T) {
	f := newFixture(t)
	sa := f.superAdmin()
	ea, eb := f.entity("PT A"), f.entity("PT B")
	withPoint := f.branch(ea.ID, "Jakarta", true)
	noPoint := f.branch(ea.ID, "Bogor", false)
	elsewhere := f.branch(eb.ID, "Surabaya", true)
	s := f.schedule("Kantor")

	hrA := f.hrAdmin(entityScope(ea.ID))
	hrBranch := f.hrAdmin(branchScope(elsewhere.ID))

	list, err := f.svc.ListAttendancePolicies(f.ctx(), hrA, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].BranchName != "Bogor" || list[1].BranchName != "Jakarta" || list[0].Policy != nil {
		t.Fatalf("hr A list = %+v", list)
	}
	if list[1].Latitude == nil || list[1].GeofenceRadiusM != 100 || list[1].TimeZone != httpapi.TimeZoneAsiaJakarta {
		t.Fatalf("geofence of Jakarta = %+v", list[1])
	}
	list, err = f.svc.ListAttendancePolicies(f.ctx(), hrBranch, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].BranchID != elsewhere.ID {
		t.Fatalf("branch-scoped list = %+v", list)
	}
	list, err = f.svc.ListAttendancePolicies(f.ctx(), sa, &eb.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("sa list of entity B = %+v", list)
	}
	list, err = f.svc.ListAttendancePolicies(f.ctx(), f.hrAdmin(), nil)
	if err != nil || len(list) != 0 {
		t.Fatalf("no-scope list = %+v, %v", list, err)
	}

	// Out of scope: 404 for read and write.
	_, err = f.svc.GetBranchAttendancePolicy(f.ctx(), hrA, elsewhere.ID)
	wantStatus(t, err, http.StatusNotFound)
	_, err = f.svc.SetBranchAttendancePolicy(f.ctx(), hrA, elsewhere.ID, httpapi.AttendancePolicyInput{ScheduleID: s.ID})
	wantStatus(t, err, http.StatusNotFound)

	_, err = f.svc.SetBranchAttendancePolicy(f.ctx(), hrA, noPoint.ID, httpapi.AttendancePolicyInput{
		ScheduleID: uuid.New(), RequireGeofence: true,
	})
	wantField(t, err, "schedule_id", httpapi.FieldCodeInvalid)
	wantField(t, err, "require_geofence", httpapi.FieldCodeInvalid)
	_, err = f.svc.SetBranchAttendancePolicy(f.ctx(), hrA, noPoint.ID, httpapi.AttendancePolicyInput{
		ScheduleID: s.ID, AllowOutsideWithReason: true,
	})
	wantField(t, err, "allow_outside_with_reason", httpapi.FieldCodeInvalid)

	got, err := f.svc.SetBranchAttendancePolicy(f.ctx(), hrA, withPoint.ID, httpapi.AttendancePolicyInput{
		ScheduleID: s.ID, RequireFace: true, RequireGeofence: true, AllowOutsideWithReason: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Policy == nil || got.Policy.ScheduleName != "Kantor" || !got.Policy.RequireGeofence || got.Policy.UpdatedAt.IsZero() {
		t.Fatalf("policy = %+v", got.Policy)
	}
	if n := f.auditCount(ActionAttendancePolicyCreate, withPoint.ID); n != 1 {
		t.Fatalf("policy create audit rows = %d", n)
	}
	got, err = f.svc.SetBranchAttendancePolicy(f.ctx(), hrA, withPoint.ID, httpapi.AttendancePolicyInput{
		ScheduleID: s.ID, RequireFace: false, RequireGeofence: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Policy.RequireFace || got.Policy.AllowOutsideWithReason {
		t.Fatalf("updated policy = %+v", got.Policy)
	}
	if n := f.auditCount(ActionAttendancePolicyUpdate, withPoint.ID); n != 1 {
		t.Fatalf("policy update audit rows = %d", n)
	}
	read, err := f.svc.GetBranchAttendancePolicy(f.ctx(), hrA, withPoint.ID)
	if err != nil || read.Policy == nil || read.Policy.RequireFace {
		t.Fatalf("read = %+v, %v", read, err)
	}

	// The branch point cannot be cleared under a geofence policy; the
	// radius and other fields still change.
	_, err = f.org.UpdateBranch(f.ctx(), f.orgCaller(), withPoint.ID, httpapi.BranchUpdate{
		Latitude: nullable.NewNullNullable[float64](), Longitude: nullable.NewNullNullable[float64](),
	})
	wantField(t, err, "latitude", httpapi.FieldCodeInvalid)
	if _, err := f.org.UpdateBranch(f.ctx(), f.orgCaller(), withPoint.ID, httpapi.BranchUpdate{
		Latitude: nullable.NewNullableWithValue(-6.3), Longitude: nullable.NewNullableWithValue(106.9), GeofenceRadiusM: ptr(int32(250)),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SetBranchAttendancePolicy(f.ctx(), sa, withPoint.ID, httpapi.AttendancePolicyInput{ScheduleID: s.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.org.UpdateBranch(f.ctx(), f.orgCaller(), withPoint.ID, httpapi.BranchUpdate{
		Latitude: nullable.NewNullNullable[float64](), Longitude: nullable.NewNullNullable[float64](),
	}); err != nil {
		t.Fatalf("clear point without geofence policy: %v", err)
	}

	// The policy goes with its branch.
	if err := f.org.DeleteBranch(f.ctx(), f.orgCaller(), withPoint.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DeleteWorkSchedule(f.ctx(), sa, s.ID); err != nil {
		t.Fatalf("delete schedule after its branch went: %v", err)
	}
}

func TestCompanyHolidays(t *testing.T) {
	f := newFixture(t)
	sa := f.superAdmin()
	ea, eb := f.entity("PT A"), f.entity("PT B")
	bb := f.branch(eb.ID, "Medan", false)
	hrA := f.hrAdmin(entityScope(ea.ID))
	hrBranchB := f.hrAdmin(branchScope(bb.ID))

	all, err := f.svc.CreateCompanyHoliday(f.ctx(), sa, httpapi.CompanyHolidayCreate{Date: date("2030-04-10"), Name: " Ulang tahun grup "})
	if err != nil {
		t.Fatal(err)
	}
	if all.EntityID != nil || all.Name != "Ulang tahun grup" {
		t.Fatalf("all-entity holiday = %+v", all)
	}
	if n := f.auditCount(ActionCompanyHolidayCreate, all.ID); n != 1 {
		t.Fatalf("create audit rows = %d", n)
	}
	_, err = f.svc.CreateCompanyHoliday(f.ctx(), sa, httpapi.CompanyHolidayCreate{Date: date("2030-04-10"), Name: "Lagi"})
	wantField(t, err, "date", httpapi.FieldCodeDuplicate)

	_, err = f.svc.CreateCompanyHoliday(f.ctx(), hrA, httpapi.CompanyHolidayCreate{Date: date("2030-05-01"), Name: "Semua"})
	wantField(t, err, "entity_id", httpapi.FieldCodeInvalid)
	_, err = f.svc.CreateCompanyHoliday(f.ctx(), hrA, httpapi.CompanyHolidayCreate{Date: date("2030-05-01"), Name: "B", EntityID: &eb.ID})
	wantField(t, err, "entity_id", httpapi.FieldCodeInvalid)
	// A branch scope never covers a whole entity.
	_, err = f.svc.CreateCompanyHoliday(f.ctx(), hrBranchB, httpapi.CompanyHolidayCreate{Date: date("2030-05-01"), Name: "B", EntityID: &eb.ID})
	wantField(t, err, "entity_id", httpapi.FieldCodeInvalid)
	_, err = f.svc.CreateCompanyHoliday(f.ctx(), sa, httpapi.CompanyHolidayCreate{Date: date("2101-01-01"), Name: "Jauh"})
	wantField(t, err, "date", httpapi.FieldCodeInvalid)

	a, err := f.svc.CreateCompanyHoliday(f.ctx(), hrA, httpapi.CompanyHolidayCreate{Date: date("2030-04-10"), Name: "Hari jadi PT A", EntityID: &ea.ID})
	if err != nil {
		t.Fatalf("entity holiday on the date of an all-entity one: %v", err)
	}
	if a.EntityName == nil || *a.EntityName != "PT A" {
		t.Fatalf("entity holiday = %+v", a)
	}
	b, err := f.svc.CreateCompanyHoliday(f.ctx(), sa, httpapi.CompanyHolidayCreate{Date: date("2030-02-02"), Name: "Hari jadi PT B", EntityID: &eb.ID})
	if err != nil {
		t.Fatal(err)
	}

	names := func(c Caller) []string {
		t.Helper()
		items, err := f.svc.ListCompanyHolidays(f.ctx(), c, 2030)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, h := range items {
			out = append(out, h.Name)
		}
		return out
	}
	if got := names(sa); len(got) != 3 || got[0] != "Hari jadi PT B" {
		t.Fatalf("sa sees %v", got)
	}
	if got := names(hrA); len(got) != 2 || got[0] != "Hari jadi PT A" {
		t.Fatalf("hr A sees %v", got)
	}
	if got := names(hrBranchB); len(got) != 2 || got[0] != "Hari jadi PT B" {
		t.Fatalf("branch-scoped hr B sees %v", got)
	}
	if items, err := f.svc.ListCompanyHolidays(f.ctx(), sa, 2031); err != nil || len(items) != 0 {
		t.Fatalf("2031 = %v, %v", items, err)
	}

	// Delete: invisible 404, visible but not covered 403.
	wantStatus(t, f.svc.DeleteCompanyHoliday(f.ctx(), hrA, b.ID), http.StatusNotFound)
	wantStatus(t, f.svc.DeleteCompanyHoliday(f.ctx(), hrA, all.ID), http.StatusForbidden)
	wantStatus(t, f.svc.DeleteCompanyHoliday(f.ctx(), hrBranchB, b.ID), http.StatusForbidden)
	if err := f.svc.DeleteCompanyHoliday(f.ctx(), hrA, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DeleteCompanyHoliday(f.ctx(), sa, all.ID); err != nil {
		t.Fatal(err)
	}
	if n := f.auditCount(ActionCompanyHolidayDelete, all.ID); n != 1 {
		t.Fatalf("delete audit rows = %d", n)
	}
	wantStatus(t, f.svc.DeleteCompanyHoliday(f.ctx(), sa, all.ID), http.StatusNotFound)

	// Another tenant sees none of it (RLS).
	g := newFixture(t)
	if items, err := g.svc.ListCompanyHolidays(g.ctx(), g.superAdmin(), 2030); err != nil || len(items) != 0 {
		t.Fatalf("other tenant sees %v, %v", items, err)
	}
	wantStatus(t, g.svc.DeleteCompanyHoliday(g.ctx(), g.superAdmin(), b.ID), http.StatusNotFound)
}

// testYear is the year of the platform holidays the calendar test writes;
// no other test or seed file uses it.
const testYear = 2091

func importTestHolidays(t *testing.T, owner *pgxpool.Pool, year int, rows ...PlatformHoliday) {
	t.Helper()
	cleanupYear(t, owner, year)
	if _, err := ImportHolidays(t.Context(), owner, rows, true); err != nil {
		t.Fatal(err)
	}
}

func cleanupYear(t *testing.T, owner *pgxpool.Pool, year int) {
	t.Helper()
	del := func(ctx context.Context) {
		if _, err := owner.Exec(ctx, "DELETE FROM holidays WHERE extract(year FROM date) = $1", year); err != nil {
			t.Errorf("clean holidays of %d: %v", year, err)
		}
	}
	del(t.Context())
	t.Cleanup(func() { del(context.Background()) })
}

func day(s string) time.Time { return date(s).Time }

func TestHolidayCalendar(t *testing.T) {
	f := newFixture(t)
	sa := f.superAdmin()
	src := "SKB uji"
	importTestHolidays(t, f.owner, testYear,
		PlatformHoliday{Date: day("2091-03-20"), Name: "Cuti bersama uji", Type: HolidayTypeCollectiveLeave, Source: src},
		PlatformHoliday{Date: day("2091-03-21"), Name: "Hari raya uji", Type: HolidayTypeNational, Source: src},
		PlatformHoliday{Date: day("2091-01-01"), Name: "Tahun baru uji", Type: HolidayTypeNational, Source: src},
	)
	ea, eb := f.entity("PT A"), f.entity("PT B")
	ba, bb := f.branch(ea.ID, "Jakarta", false), f.branch(eb.ID, "Medan", false)
	mustCreate := func(d, name string, entityID *uuid.UUID) {
		t.Helper()
		if _, err := f.svc.CreateCompanyHoliday(f.ctx(), sa, httpapi.CompanyHolidayCreate{Date: date(d), Name: name, EntityID: entityID}); err != nil {
			t.Fatal(err)
		}
	}
	mustCreate("2091-03-21", "Semua entitas", nil)
	mustCreate("2091-03-20", "Khusus A", &ea.ID)
	mustCreate("2091-02-01", "Khusus B", &eb.ID)

	empA := f.employeeIn(ea.ID, ba.ID)
	employeeA := f.caller([]string{string(rbac.Employee)}, nil, &empA)
	noJob := f.caller([]string{string(rbac.Employee)}, nil, nil)
	hrBranchB := f.hrAdmin(branchScope(bb.ID))

	type item struct {
		date, name string
		kind       httpapi.HolidayKind
	}
	cal := func(c Caller, entityID *uuid.UUID) []item {
		t.Helper()
		got, err := f.svc.ListHolidays(f.ctx(), c, testYear, entityID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Year != testYear {
			t.Fatalf("year = %d", got.Year)
		}
		var out []item
		for _, h := range got.Items {
			out = append(out, item{h.Date.Format(time.DateOnly), h.Name, h.Kind})
			if h.Kind == httpapi.HolidayKindCompany {
				if h.ID == nil || h.Source != nil {
					t.Fatalf("company holiday = %+v", h)
				}
			} else if h.Source == nil || *h.Source != src || h.ID != nil || h.EntityID != nil {
				t.Fatalf("platform holiday = %+v", h)
			}
		}
		return out
	}
	equal := func(name string, got, want []item) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s: got %v, want %v", name, got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("%s: got %v, want %v", name, got, want)
			}
		}
	}
	nat, cb, co := httpapi.HolidayKindNational, httpapi.HolidayKindCollectiveLeave, httpapi.HolidayKindCompany

	equal("super admin", cal(sa, nil), []item{
		{"2091-01-01", "Tahun baru uji", nat},
		{"2091-02-01", "Khusus B", co},
		{"2091-03-20", "Cuti bersama uji", cb},
		{"2091-03-20", "Khusus A", co},
		{"2091-03-21", "Hari raya uji", nat},
		{"2091-03-21", "Semua entitas", co},
	})
	equal("employee of A", cal(employeeA, nil), []item{
		{"2091-01-01", "Tahun baru uji", nat},
		{"2091-03-20", "Cuti bersama uji", cb},
		{"2091-03-20", "Khusus A", co},
		{"2091-03-21", "Hari raya uji", nat},
		{"2091-03-21", "Semua entitas", co},
	})
	equal("user without a job", cal(noJob, nil), []item{
		{"2091-01-01", "Tahun baru uji", nat},
		{"2091-03-20", "Cuti bersama uji", cb},
		{"2091-03-21", "Hari raya uji", nat},
		{"2091-03-21", "Semua entitas", co},
	})
	equal("branch-scoped admin of B", cal(hrBranchB, nil), []item{
		{"2091-01-01", "Tahun baru uji", nat},
		{"2091-02-01", "Khusus B", co},
		{"2091-03-20", "Cuti bersama uji", cb},
		{"2091-03-21", "Hari raya uji", nat},
		{"2091-03-21", "Semua entitas", co},
	})
	equal("super admin narrowed to B", cal(sa, &eb.ID), []item{
		{"2091-01-01", "Tahun baru uji", nat},
		{"2091-02-01", "Khusus B", co},
		{"2091-03-20", "Cuti bersama uji", cb},
		{"2091-03-21", "Hari raya uji", nat},
		{"2091-03-21", "Semua entitas", co},
	})

	_, err := f.svc.ListHolidays(f.ctx(), employeeA, testYear, &eb.ID)
	wantField(t, err, "entity_id", httpapi.FieldCodeInvalid)
	_, err = f.svc.ListHolidays(f.ctx(), sa, 1999, nil)
	wantField(t, err, "year", httpapi.FieldCodeInvalid)

	// A year without platform data holds the company holidays only.
	got, err := f.svc.ListHolidays(f.ctx(), sa, testYear+1, nil)
	if err != nil || len(got.Items) != 0 {
		t.Fatalf("empty year = %+v, %v", got, err)
	}
}
