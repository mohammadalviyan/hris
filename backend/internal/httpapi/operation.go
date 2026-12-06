package httpapi

import (
	"context"
	"fmt"
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/routers/gorillamux"
)

type operationIDKey struct{}

// NewOperationMatcher returns middleware that finds the operation of spec a
// request is for and stores its operationId in the context
// (OperationIDFrom). With the embedded spec (GetSpec) the id is spelled
// like the generated code: PascalCase with Go initialisms, the method name
// of StrictServerInterface (getMe → GetMe). Requests that match no
// operation pass through without one; the router answers them 404 or 405.
// Session and authorization middleware look their rules up by this id.
func NewOperationMatcher(spec *openapi3.T) (func(http.Handler) http.Handler, error) {
	router, err := gorillamux.NewRouter(spec)
	if err != nil {
		return nil, fmt.Errorf("build openapi router: %w", err)
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			route, _, err := router.FindRoute(r)
			if err != nil || route.Operation == nil || route.Operation.OperationID == "" {
				next.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithOperationID(r.Context(), route.Operation.OperationID)))
		})
	}, nil
}

// WithOperationID returns a copy of ctx carrying the operationId id.
func WithOperationID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, operationIDKey{}, id)
}

// OperationIDFrom returns the operationId stored by NewOperationMatcher.
// ok is false when the request matched no operation of the contract.
func OperationIDFrom(ctx context.Context) (id string, ok bool) {
	id, ok = ctx.Value(operationIDKey{}).(string)
	return id, ok
}
