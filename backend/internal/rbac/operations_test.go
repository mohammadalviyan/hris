package rbac

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

// specOperations returns every operation of the embedded contract by name,
// with its method and path.
func specOperations(t *testing.T) map[string]string {
	t.Helper()
	spec, err := httpapi.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	ops := map[string]string{}
	for path, item := range spec.Paths.Map() {
		for method, op := range item.Operations() {
			if op.OperationID == "" {
				t.Errorf("%s %s has no operationId", method, path)
				continue
			}
			ops[op.OperationID] = method + " " + path
		}
	}
	if len(ops) == 0 {
		t.Fatal("the contract has no operations")
	}
	return ops
}

// TestEveryOperationHasARule: deny by default is only safe when nothing is
// forgotten, so a new operation in backend/api/openapi.yaml must get its
// rule in operations.go in the same change.
func TestEveryOperationHasARule(t *testing.T) {
	ops := specOperations(t)
	for _, name := range slices.Sorted(maps.Keys(ops)) {
		if _, ok := operations[name]; !ok {
			t.Errorf("%s (%s) has no rule in internal/rbac/operations.go", name, ops[name])
		}
	}
	for name := range operations {
		if _, ok := ops[name]; !ok {
			t.Errorf("operations.go has a rule for %s, which is not in the contract", name)
		}
	}
}

// TestRulesFitTheContract: operations that check a permission declare the
// 403 they can answer, use permissions of the matrix, and live under
// /api/; public and pending rules stay on the auth endpoints and healthz.
func TestRulesFitTheContract(t *testing.T) {
	spec, err := httpapi.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	for path, item := range spec.Paths.Map() {
		for method, op := range item.Operations() {
			rule, ok := operations[op.OperationID]
			if !ok {
				continue // reported by TestEveryOperationHasARule
			}
			where := method + " " + path
			if rule.Checked() {
				if op.Responses.Status(403) == nil {
					t.Errorf("%s checks a permission but declares no 403 response", where)
				}
				for _, p := range rule.Permissions() {
					if _, ok := matrix[p]; !ok {
						t.Errorf("%s requires %s, which is not in the matrix", where, p)
					}
				}
			}
			if rule.Authentication() != AuthComplete && path != "/healthz" && !strings.HasPrefix(path, "/api/v1/auth/") {
				t.Errorf("%s does not need a complete session; only auth endpoints may", where)
			}
		}
	}
}

func TestRuleFor(t *testing.T) {
	all := []Subject{superAdmin(), hrAdmin(), payrollAdmin(), employee(), manager()}

	unknown := RuleFor("DeleteTenant")
	if unknown.Authentication() != AuthComplete || !unknown.Checked() {
		t.Errorf("unknown operation rule = %+v", unknown)
	}
	for _, s := range all {
		if unknown.Allows(s) {
			t.Errorf("unknown operation allowed for %v", s.Roles)
		}
	}

	if r := RuleFor("Login"); r.Authentication() != AuthPublic || r.Checked() {
		t.Errorf("Login rule = %+v", r)
	}
	if r := RuleFor("VerifyTwoFactor"); r.Authentication() != AuthPending || r.Checked() {
		t.Errorf("VerifyTwoFactor rule = %+v", r)
	}
	if r := RuleFor("GetMe"); r.Authentication() != AuthComplete || r.Checked() || !r.Allows(Subject{}) {
		t.Errorf("GetMe rule = %+v", r)
	}

	salary := Require(EmployeeSalaryView)
	for _, tc := range []struct {
		sub  Subject
		want bool
	}{{superAdmin(), true}, {payrollAdmin(), true}, {hrAdmin(), false}, {employee(), false}, {manager(), false}} {
		if got := salary.Allows(tc.sub); got != tc.want {
			t.Errorf("salary rule allows %v = %v, want %v", tc.sub.Roles, got, tc.want)
		}
	}
	either := Require(ReportsHR, ReportsTeam)
	if !either.Allows(manager()) || !either.Allows(hrAdmin()) || either.Allows(payrollAdmin()) {
		t.Error("Require with several permissions must allow any of them")
	}
}
