package rbac

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

func TestAuthorize(t *testing.T) {
	// A protected operation the contract does not have yet; business
	// modules (HRIS-007+) add theirs to operations.go.
	operations["TestListEmployees"] = Require(EmployeesView)
	operations["TestGetSalary"] = Require(EmployeeSalaryView)
	t.Cleanup(func() {
		delete(operations, "TestListEmployees")
		delete(operations, "TestGetSalary")
	})

	ew := httpapi.NewErrorWriter(slog.New(slog.NewJSONHandler(io.Discard, nil)))
	errDB := errors.New("connection refused")

	tests := []struct {
		name       string
		op         string // "" = the request matched no operation
		sub        Subject
		loadErr    error
		wantStatus int
		wantType   string
		wantLoad   bool
		// wantDetail is the 403 detail; empty means ForbiddenDetail.
		wantDetail string
	}{
		{name: "no operation passes to the router", wantStatus: http.StatusOK},
		{name: "public operation needs no subject", op: "Login", wantStatus: http.StatusOK},
		{name: "own-account operation needs no subject", op: "GetMe", wantStatus: http.StatusOK},
		{name: "signed-in operation that reads the subject loads it", op: "ListHolidays", sub: employee(), wantStatus: http.StatusOK, wantLoad: true},
		{name: "hr admin lists employees", op: "TestListEmployees", sub: hrAdmin(), wantStatus: http.StatusOK, wantLoad: true},
		{name: "manager lists the team", op: "TestListEmployees", sub: manager(), wantStatus: http.StatusOK, wantLoad: true},
		{name: "employee may not list employees", op: "TestListEmployees", sub: employee(), wantStatus: http.StatusForbidden, wantType: httpapi.ProblemTypeForbidden, wantLoad: true},
		{name: "hr admin may not read salaries", op: "TestGetSalary", sub: hrAdmin(), wantStatus: http.StatusForbidden, wantType: httpapi.ProblemTypeForbidden, wantLoad: true},
		{name: "payroll admin reads salaries", op: "TestGetSalary", sub: payrollAdmin(), wantStatus: http.StatusOK, wantLoad: true},
		{name: "operation without a rule is refused even for super admin", op: "TestNoRule", sub: superAdmin(), wantStatus: http.StatusForbidden, wantType: httpapi.ProblemTypeForbidden, wantLoad: true},
		{name: "employee enrolls a face", op: "CreateFaceEnrollment", sub: employee(), wantStatus: http.StatusOK, wantLoad: true},
		{name: "user without a linked employee is told so", op: "CreateFaceEnrollment", sub: superAdmin(), wantStatus: http.StatusForbidden, wantType: httpapi.ProblemTypeForbidden, wantLoad: true, wantDetail: NotLinkedDetail},
		{name: "loader failure is a 500", op: "TestListEmployees", loadErr: errDB, wantStatus: http.StatusInternalServerError, wantType: httpapi.ProblemTypeInternal, wantLoad: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			loaded := false
			load := func(*http.Request) (Subject, error) {
				loaded = true
				return tc.sub, tc.loadErr
			}
			var gotSub *Subject
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if s, ok := SubjectFrom(r.Context()); ok {
					gotSub = &s
				}
				w.WriteHeader(http.StatusOK)
			})
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/x", nil)
			if tc.op != "" {
				req = req.WithContext(httpapi.WithOperationID(req.Context(), tc.op))
			}
			rec := httptest.NewRecorder()
			Authorize(ew, load)(next).ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tc.wantStatus, rec.Body)
			}
			if loaded != tc.wantLoad {
				t.Errorf("subject loaded = %v, want %v", loaded, tc.wantLoad)
			}
			if tc.wantStatus == http.StatusOK && tc.wantLoad && (gotSub == nil || gotSub.UserID != tc.sub.UserID) {
				t.Errorf("handler got subject %v, want the loaded one", gotSub)
			}
			if tc.wantType == "" {
				return
			}
			if ct := rec.Header().Get("Content-Type"); ct != httpapi.ProblemContentType {
				t.Errorf("content type = %q", ct)
			}
			var p httpapi.Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			if p.Type != tc.wantType {
				t.Errorf("type = %q, want %q", p.Type, tc.wantType)
			}
			wantDetail := tc.wantDetail
			if wantDetail == "" {
				wantDetail = ForbiddenDetail
			}
			if tc.wantType == httpapi.ProblemTypeForbidden && (p.Title != "Akses ditolak" || p.Detail == nil || *p.Detail != wantDetail) {
				t.Errorf("problem = %+v", p)
			}
		})
	}
}
