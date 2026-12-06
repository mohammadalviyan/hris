package employee

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/org"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/platform/dbtest"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
	"github.com/mohammadalviyan/hris/backend/internal/storage"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

// fakeStore is object storage in memory: put marks an object uploaded.
type fakeStore struct {
	mu      sync.Mutex
	objects map[string]int64
}

func (s *fakeStore) PresignPut(key, contentType string, _ int64, ttl time.Duration) (string, map[string]string, time.Time, error) {
	return "https://s3.test/hris/" + key, map[string]string{"Content-Type": contentType}, time.Now().Add(ttl), nil
}

func (s *fakeStore) PresignGet(key, _ string, ttl time.Duration) (string, time.Time, error) {
	return "https://s3.test/hris/" + key + "?signed", time.Now().Add(ttl), nil
}

func (s *fakeStore) Stat(_ context.Context, key string) (storage.ObjectInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	size, ok := s.objects[key]
	if !ok {
		return storage.ObjectInfo{}, storage.ErrNotFound
	}
	return storage.ObjectInfo{Size: size}, nil
}

func (s *fakeStore) put(key string, size int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects[key] = size
}

// Min-wage regions of the tests: minWageRegion gets an amount in
// rule_min_wages for the test, noAmountRegion has none.
const (
	minWageRegion    = "ID-GO"
	minWageAmount    = int64(3_000_000)
	noAmountRegion   = "ID-BE"
	minWageEffective = "2001-01-01"
)

type fixture struct {
	t     *testing.T
	app   *pgxpool.Pool
	owner *pgxpool.Pool
	keys  *fieldcrypt.Keyring
	ten   tenant.Tenant
	org   *org.Service
	svc   *Service
	store *fakeStore

	// Organization: entity1 holds branch1 (region with an amount),
	// branchNoAmount and branchNoRegion; entity2 holds branch2.
	entity1, entity2                                 uuid.UUID
	branch1, branchNoAmount, branchNoRegion, branch2 uuid.UUID
	dept1, dept2, position1, grade1                  uuid.UUID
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
	dir := NewDirectory()
	f := &fixture{
		t: t, app: app, owner: owner, keys: keys, ten: created.Tenant,
		org:   org.NewService(app, keys, org.WithActiveEmployeeCounter(dir), org.WithChartSource(dir)),
		store: &fakeStore{objects: map[string]int64{}},
	}
	f.svc = NewService(app, keys, WithStorage(f.store))

	oc := org.Caller{Tenant: f.ten, Subject: f.superAdmin().Subject}
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("org fixture: %v", err)
		}
	}
	e1, err := f.org.CreateEntity(ctx, oc, httpapi.EntityCreate{LegalName: "PT Satu", JkkRiskRate: "0.0024"})
	must(err)
	e2, err := f.org.CreateEntity(ctx, oc, httpapi.EntityCreate{LegalName: "PT Dua", JkkRiskRate: "0.0024"})
	must(err)
	f.entity1, f.entity2 = e1.ID, e2.ID
	branch := func(entity uuid.UUID, name string, region *string) uuid.UUID {
		b, err := f.org.CreateBranch(ctx, oc, httpapi.BranchCreate{
			EntityID: entity, Name: name, TimeZone: httpapi.TimeZoneAsiaJakarta, MinWageRegionCode: region,
		})
		must(err)
		return b.ID
	}
	f.branch1 = branch(f.entity1, "Gorontalo", ptr(minWageRegion))
	f.branchNoAmount = branch(f.entity1, "Bengkulu", ptr(noAmountRegion))
	f.branchNoRegion = branch(f.entity1, "Tanpa wilayah", nil)
	f.branch2 = branch(f.entity2, "Cabang dua", nil)
	d1, err := f.org.CreateDepartment(ctx, oc, httpapi.DepartmentCreate{Name: "Keuangan"})
	must(err)
	d2, err := f.org.CreateDepartment(ctx, oc, httpapi.DepartmentCreate{Name: "Layanan"})
	must(err)
	f.dept1, f.dept2 = d1.ID, d2.ID
	p, err := f.org.CreatePosition(ctx, oc, httpapi.PositionCreate{DepartmentID: &f.dept1, Name: "Staf keuangan"})
	must(err)
	f.position1 = p.ID
	g, err := f.org.CreateGrade(ctx, oc, httpapi.GradeCreate{Name: "G1"})
	must(err)
	f.grade1 = g.ID
	return f
}

func (f *fixture) ctx() context.Context { return f.t.Context() }

func (f *fixture) tx(fn func(pgx.Tx) error) {
	f.t.Helper()
	if err := platform.InTenantTx(f.ctx(), f.app, f.ten.Session(uuid.Nil), pgx.TxOptions{}, fn); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) caller(roles []string, scopes []rbac.ScopeRow, employee *uuid.UUID, rep rbac.Reporting) Caller {
	return Caller{Tenant: f.ten, Subject: rbac.NewSubject(uuid.New(), employee, roles, scopes, rep)}
}

func (f *fixture) superAdmin() Caller {
	return f.caller([]string{string(rbac.SuperAdmin)}, nil, nil, rbac.Reporting{})
}

// hrAdmin and payrollAdmin without scopes reach both entities.
func (f *fixture) hrAdmin(scopes ...rbac.ScopeRow) Caller {
	if len(scopes) == 0 {
		scopes = []rbac.ScopeRow{entityScope(f.entity1), entityScope(f.entity2)}
	}
	return f.caller([]string{string(rbac.HRAdmin)}, scopes, nil, rbac.Reporting{})
}

func (f *fixture) payrollAdmin(scopes ...rbac.ScopeRow) Caller {
	if len(scopes) == 0 {
		scopes = []rbac.ScopeRow{entityScope(f.entity1), entityScope(f.entity2)}
	}
	return f.caller([]string{string(rbac.PayrollAdmin)}, scopes, nil, rbac.Reporting{})
}

// employeeUser is the Karyawan account of an employee, with the reporting
// line the Directory derives (Atasan when the employee manages someone).
func (f *fixture) employeeUser(id uuid.UUID) Caller {
	f.t.Helper()
	var rep rbac.Reporting
	f.tx(func(tx pgx.Tx) error {
		var err error
		rep, err = NewDirectory().Reporting(f.ctx(), tx, id)
		return err
	})
	return f.caller([]string{string(rbac.Employee)}, nil, &id, rep)
}

func entityScope(id uuid.UUID) rbac.ScopeRow { return rbac.ScopeRow{Type: rbac.ScopeEntity, ID: id} }
func branchScope(id uuid.UUID) rbac.ScopeRow { return rbac.ScopeRow{Type: rbac.ScopeBranch, ID: id} }

func ptr[T any](v T) *T { return &v }

func date(s string) openapi_types.Date {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return openapi_types.Date{Time: t}
}

// today is the date in WIB, the day the service uses.
func today() time.Time {
	n := time.Now().In(time.FixedZone("WIB", 7*3600))
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

func dateOf(t time.Time) openapi_types.Date { return openapi_types.Date{Time: t} }

func randomNIK() string {
	n, err := rand.Int(rand.Reader, big.NewInt(9_000_000_000_000_000))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%016d", n.Int64()+1_000_000_000_000_000)
}

// person is the input of a test employee.
type person struct {
	name     string
	join     string
	branch   uuid.UUID
	entity   uuid.UUID
	dept     *uuid.UUID
	manager  *uuid.UUID
	contract httpapi.EmployeeInitialContract
}

func (f *fixture) newEmployee(p person) httpapi.EmployeeDetail {
	f.t.Helper()
	out, err := f.svc.CreateEmployee(f.ctx(), f.superAdmin(), f.employeeInput(p))
	if err != nil {
		f.t.Fatalf("create %s: %v", p.name, err)
	}
	return out
}

func (f *fixture) employeeInput(p person) httpapi.EmployeeCreate {
	if p.join == "" {
		p.join = "2024-01-02"
	}
	if p.branch == uuid.Nil {
		p.branch, p.entity = f.branchNoRegion, f.entity1
	}
	if p.entity == uuid.Nil {
		p.entity = f.entity1
	}
	if p.contract.Type == "" {
		p.contract = httpapi.EmployeeInitialContract{Type: httpapi.ContractTypePkwtt, StartDate: date(p.join)}
	}
	return httpapi.EmployeeCreate{
		FullName: p.name, Nik: randomNIK(),
		Email:    openapi_types.Email(strings.ReplaceAll(strings.ToLower(p.name), " ", ".") + "." + uuid.NewString()[:6] + "@uji.id"),
		JoinDate: date(p.join),
		Job: httpapi.EmployeeInitialJob{
			EntityID: p.entity, BranchID: p.branch, DepartmentID: p.dept,
			ManagerEmployeeID: p.manager, WorkPattern: httpapi.WorkPatternN5Day,
		},
		Contract: p.contract,
	}
}

func (f *fixture) auditCount(action string, entityID uuid.UUID) int {
	f.t.Helper()
	var n int
	f.tx(func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx(), "SELECT count(*) FROM audit_logs WHERE action = $1 AND entity_id = $2",
			action, entityID).Scan(&n)
	})
	return n
}

// auditJSON returns before and after of the latest audit row of action.
func (f *fixture) auditJSON(action string, entityID uuid.UUID) string {
	f.t.Helper()
	var s string
	f.tx(func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx(), `SELECT coalesce(before::text, '') || ' ' || coalesce(after::text, '') FROM audit_logs
			WHERE action = $1 AND entity_id = $2 ORDER BY at DESC LIMIT 1`, action, entityID).Scan(&s)
	})
	return s
}

func asError(t *testing.T, err error, status int) *httpapi.Error {
	t.Helper()
	var he *httpapi.Error
	if !errors.As(err, &he) {
		t.Fatalf("err = %v, want httpapi.Error %d", err, status)
	}
	if he.Status != status {
		t.Fatalf("status = %d (%v %+v), want %d", he.Status, he, he.Fields, status)
	}
	return he
}

func wantError(t *testing.T, err error, status int) {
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

func hasWarning(ws []httpapi.EmployeeWarning, code httpapi.EmployeeWarningCode) *httpapi.EmployeeWarning {
	for i := range ws {
		if ws[i].Code == code {
			return &ws[i]
		}
	}
	return nil
}

func hasMissing(ms []httpapi.EmployeeDetailMissingFields, m httpapi.EmployeeDetailMissingFields) bool {
	for _, x := range ms {
		if x == m {
			return true
		}
	}
	return false
}
