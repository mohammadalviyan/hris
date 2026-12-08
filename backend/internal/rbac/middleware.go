package rbac

import (
	"net/http"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

// SubjectLoader loads the Subject of a request that already passed the
// session middleware (auth.Handler.LoadSubject).
type SubjectLoader func(r *http.Request) (Subject, error)

// ForbiddenDetail is the detail of the 403 an operation outside the
// caller's roles gets.
const ForbiddenDetail = "Anda tidak punya akses ke fitur ini. Hubungi admin perusahaan bila Anda memerlukannya."

// NotLinkedDetail is the detail of the 403 a user without a linked
// employee record gets on a "Saya" operation (granted to Self only).
const NotLinkedDetail = "Akun Anda belum tertaut ke data karyawan, jadi fitur ini belum bisa dipakai. Hubungi admin perusahaan untuk menautkannya."

// Authorize returns middleware that enforces the rule of each operation
// (operations.go) after the session middleware and CSRF. Operations whose
// rule needs a permission (or SignedInSubject) load the Subject, answer 403
// urn:hris:problem:forbidden when it holds none of the permissions, and
// otherwise carry it in the context (SubjectFrom). An operation without a
// rule is refused (403). Requests that match no operation pass through to
// the router (404, 405). 403s are not written to the audit log: the audit
// events of docs/06-modules.md#log-audit do not include them.
func Authorize(ew *httpapi.ErrorWriter, load SubjectLoader) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			op, ok := httpapi.OperationIDFrom(r.Context())
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			rule := RuleFor(op)
			if !rule.NeedsSubject() {
				next.ServeHTTP(w, r)
				return
			}
			s, err := load(r)
			if err != nil {
				ew.WriteError(w, r, err)
				return
			}
			if !rule.Allows(s) {
				ew.WriteError(w, r, httpapi.NewForbiddenError(forbiddenDetail(rule, s)))
				return
			}
			next.ServeHTTP(w, r.WithContext(WithSubject(r.Context(), s)))
		})
	}
}

// forbiddenDetail explains a 403: NotLinkedDetail when every permission of
// the rule is granted to Self only and the user has no linked employee,
// ForbiddenDetail otherwise.
func forbiddenDetail(rule Rule, s Subject) string {
	if s.EmployeeID != nil || len(rule.anyOf) == 0 {
		return ForbiddenDetail
	}
	for _, p := range rule.anyOf {
		if def, ok := matrix[p]; !ok || len(def.grantees) != 1 || def.grantees[0] != Self {
			return ForbiddenDetail
		}
	}
	return NotLinkedDetail
}
