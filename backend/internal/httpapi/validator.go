package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"net/mail"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/gorillamux"
)

// MaxRequestBodyBytes caps request bodies. File uploads go straight to
// object storage through presigned URLs and do not pass through here; an
// operation that takes a file in its body (the CSV import) sets its own
// cap with the extension x-max-body-bytes.
const MaxRequestBodyBytes = 1 << 20

// maxBodyExtension is the operation extension that raises the body cap.
const maxBodyExtension = "x-max-body-bytes"

// maxBodyBytes is the body cap of an operation.
func maxBodyBytes(op *openapi3.Operation) int64 {
	if op != nil {
		switch v := op.Extensions[maxBodyExtension].(type) {
		case float64:
			return int64(v)
		case int:
			return int64(v)
		case int64:
			return v
		}
	}
	return MaxRequestBodyBytes
}

// NewRequestValidator returns middleware that validates each request
// against spec before the handler runs: parameters, the body and its
// content type. All field errors of a request are reported together as one
// 422 problem. Requests that match no operation pass through, so the router
// answers 404 or 405.
//
// Authentication is not checked here: the session middleware (HRIS-004)
// does that. The validated body is kept on the request, and the generated
// strict handlers bind that value instead of decoding the body again.
func NewRequestValidator(spec *openapi3.T, ew *ErrorWriter) (func(http.Handler) http.Handler, error) {
	router, err := gorillamux.NewRouter(spec)
	if err != nil {
		return nil, fmt.Errorf("build openapi router: %w", err)
	}
	opts := &openapi3filter.Options{
		MultiError:         true,
		KeepValidatedValue: true,
		AuthenticationFunc: openapi3filter.NoopAuthenticationFunc,
		SchemaValidationOptions: []openapi3.SchemaValidationOption{
			openapi3.EnableFormatValidation(),
			openapi3.WithStringFormatValidators(stringFormats),
		},
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			route, pathParams, err := router.FindRoute(r)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			if r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes(route.Operation))
			}
			input := &openapi3filter.RequestValidationInput{
				Request:    r,
				PathParams: pathParams,
				Route:      route,
				Options:    opts,
			}
			if err := openapi3filter.ValidateRequest(r.Context(), input); err != nil {
				ew.WriteRequestError(w, r, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}, nil
}

// stringFormats are the string formats the contract uses beyond the ones
// kin-openapi checks by default (date, date-time, byte).
var stringFormats = map[string]openapi3.StringFormatValidator{
	"email": openapi3.NewCallbackValidator(validateEmail),
	"uuid":  openapi3.NewRegexpFormatValidator(openapi3.FormatOfStringForUUIDOfRFC9562),
}

var errInvalidEmail = errors.New("not a plain email address")

// validateEmail accepts a bare address (no display name, no angle brackets).
func validateEmail(s string) error {
	addr, err := mail.ParseAddress(s)
	if err != nil {
		return fmt.Errorf("parse email: %w", err)
	}
	if addr.Address != s {
		return errInvalidEmail
	}
	return nil
}
