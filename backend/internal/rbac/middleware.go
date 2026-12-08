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
				ew.WriteError(w, r, httpapi.NewForbiddenError(ForbiddenDetail))
				return
			}
			next.ServeHTTP(w, r.WithContext(WithSubject(r.Context(), s)))
		})
	}
}
