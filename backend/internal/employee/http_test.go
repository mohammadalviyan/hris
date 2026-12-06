package employee

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/oapi-codegen/nullable"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

func nullableOf[T any](v T) nullable.Nullable[T] { return nullable.NewNullableWithValue(v) }

// otherOperations stands in for the handlers of other modules; nesting it
// one level deeper lets Handler's methods win.
type otherOperations struct{ httpapi.StrictServerInterface }

type testServer struct {
	otherOperations
	*Handler
}

// router serves the employee operations as cmd/api does from operation
// match on (rule check, request validation, strict handler), with c as the
// signed-in subject.
func (f *fixture) router(c Caller) http.Handler {
	f.t.Helper()
	ew := httpapi.NewErrorWriter(slog.New(slog.DiscardHandler))
	spec, err := httpapi.GetSpec()
	if err != nil {
		f.t.Fatal(err)
	}
	match, err := httpapi.NewOperationMatcher(spec)
	if err != nil {
		f.t.Fatal(err)
	}
	validate, err := httpapi.NewRequestValidator(spec, ew)
	if err != nil {
		f.t.Fatal(err)
	}
	r := chi.NewRouter()
	r.Use(
		func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				next.ServeHTTP(w, req.WithContext(tenant.WithTenant(req.Context(), f.ten)))
			})
		},
		match,
		rbac.Authorize(ew, func(*http.Request) (rbac.Subject, error) { return c.Subject, nil }),
		validate,
	)
	strict := httpapi.NewStrictHandlerWithOptions(testServer{Handler: NewHandler(f.svc)}, nil, httpapi.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  ew.WriteRequestError,
		ResponseErrorHandlerFunc: ew.WriteError,
	})
	httpapi.HandlerWithOptions(strict, httpapi.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: ew.WriteRequestError})
	return r
}

type response struct {
	status int
	header http.Header
	body   string
}

func (f *fixture) do(c Caller, method, path string, body any) response {
	f.t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			f.t.Fatal(err)
		}
		rd = strings.NewReader(string(b))
	}
	req := httptest.NewRequestWithContext(f.ctx(), method, path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	f.router(c).ServeHTTP(rec, req)
	return response{status: rec.Code, header: rec.Header(), body: rec.Body.String()}
}

// TestHTTPRoleGuards checks the 403s of decisions #11 and #19 through the
// real rule table and validator.
func TestHTTPRoleGuards(t *testing.T) {
	f := newFixture(t)
	boss := f.newEmployee(person{name: "Umar Atasan"})
	staff := f.newEmployee(person{name: "Vina Staf", manager: &boss.ID})
	base := "/api/v1/employees/" + staff.ID.String()
	reveal := map[string]string{"field": "nik"}
	salary := map[string]any{"effective_from": "2025-01-01", "base_salary": 5_000_000}

	sa, hr, payroll, atasan := f.superAdmin(), f.hrAdmin(), f.payrollAdmin(), f.employeeUser(boss.ID)
	cases := []struct {
		name   string
		c      Caller
		method string
		path   string
		body   any
		want   int
	}{
		{"reveal by super admin", sa, http.MethodPost, base + "/reveal", reveal, http.StatusOK},
		{"reveal by HR admin", hr, http.MethodPost, base + "/reveal", reveal, http.StatusOK},
		{"reveal by payroll admin", payroll, http.MethodPost, base + "/reveal", reveal, http.StatusForbidden},
		{"reveal by atasan", atasan, http.MethodPost, base + "/reveal", reveal, http.StatusForbidden},
		{"documents by HR admin", hr, http.MethodGet, base + "/documents", nil, http.StatusOK},
		{"documents by payroll admin", payroll, http.MethodGet, base + "/documents", nil, http.StatusForbidden},
		{"documents by atasan", atasan, http.MethodGet, base + "/documents", nil, http.StatusForbidden},
		{"salary read by payroll admin", payroll, http.MethodGet, base + "/salary", nil, http.StatusOK},
		{"salary read by HR admin", hr, http.MethodGet, base + "/salary", nil, http.StatusForbidden},
		{"salary write by HR admin", hr, http.MethodPost, base + "/salary", salary, http.StatusForbidden},
		{"salary write by payroll admin", payroll, http.MethodPost, base + "/salary", salary, http.StatusCreated},
		{"salary read by atasan", atasan, http.MethodGet, base + "/salary", nil, http.StatusForbidden},
		{"detail by atasan", atasan, http.MethodGet, base, nil, http.StatusOK},
		{"edit by atasan", atasan, http.MethodPatch, base, map[string]string{"full_name": "X"}, http.StatusForbidden},
		{"edit by payroll admin", payroll, http.MethodPatch, base, map[string]string{"full_name": "X"}, http.StatusForbidden},
		{"salary status filter by HR admin", hr, http.MethodGet, "/api/v1/employees?salary_status=missing", nil, http.StatusForbidden},
		{"salary status filter by payroll admin", payroll, http.MethodGet, "/api/v1/employees?salary_status=missing", nil, http.StatusOK},
		{"own detail by a plain employee", f.employeeUser(staff.ID), http.MethodGet, base, nil, http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := f.do(tc.c, tc.method, tc.path, tc.body)
			if res.status != tc.want {
				t.Fatalf("status = %d, want %d: %s", res.status, tc.want, res.body)
			}
			if tc.want == http.StatusOK && strings.HasSuffix(tc.path, "/reveal") && res.header.Get("Cache-Control") != "no-store" {
				t.Errorf("reveal Cache-Control = %q", res.header.Get("Cache-Control"))
			}
		})
	}
	if n := f.auditCount(ActionReveal, staff.ID); n != 2 {
		t.Errorf("reveal audits = %d, want 2 (the refused ones write none)", n)
	}
}

func TestHTTPCreateValidation(t *testing.T) {
	f := newFixture(t)
	valid := func() map[string]any {
		return map[string]any{
			"full_name": "Wati", "nik": randomNIK(), "email": "wati@uji.id", "join_date": "2025-01-02",
			"job":      map[string]any{"entity_id": f.entity1, "branch_id": f.branchNoRegion, "work_pattern": "5_day"},
			"contract": map[string]any{"type": "pkwtt", "start_date": "2025-01-02"},
		}
	}
	withSalary := valid()
	withSalary["base_salary"] = 5_000_000
	shortNIK := valid()
	shortNIK["nik"] = "12345"
	for name, tc := range map[string]struct {
		body  map[string]any
		field string
	}{
		"salary is not accepted": {withSalary, "base_salary"},
		"nik is 16 digits":       {shortNIK, "nik"},
	} {
		t.Run(name, func(t *testing.T) {
			res := f.do(f.superAdmin(), http.MethodPost, "/api/v1/employees", tc.body)
			if res.status != http.StatusUnprocessableEntity || !strings.Contains(res.body, tc.field) {
				t.Fatalf("status = %d, body %s; want 422 on %s", res.status, res.body, tc.field)
			}
		})
	}
	npwp := f.do(f.superAdmin(), http.MethodPut, "/api/v1/employees/"+f.newEmployee(person{name: "Xena"}).ID.String()+"/tax-profile",
		map[string]any{"effective_from": "2025-01-01", "ptkp_status": "TK/0", "npwp": "123"})
	if npwp.status != http.StatusUnprocessableEntity || !strings.Contains(npwp.body, "npwp") {
		t.Errorf("short npwp: %d %s", npwp.status, npwp.body)
	}
	res := f.do(f.hrAdmin(), http.MethodPost, "/api/v1/employees", valid())
	if res.status != http.StatusCreated {
		t.Fatalf("create by HR admin: %d %s", res.status, res.body)
	}
	if strings.Contains(res.body, `"salary_status":"`) {
		t.Errorf("HR create response carries salary_status: %s", res.body)
	}
}
