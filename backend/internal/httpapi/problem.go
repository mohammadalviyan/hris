package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"strconv"
	"time"
)

// ProblemContentType is the media type of every error response (RFC 9457).
const ProblemContentType = "application/problem+json"

// Problem types. Clients switch on these; they never change meaning.
// The list is mirrored in docs/04-api.md.
const (
	ProblemTypeBadRequest       = "urn:hris:problem:bad-request"
	ProblemTypeValidation       = "urn:hris:problem:validation"
	ProblemTypeUnauthorized     = "urn:hris:problem:unauthorized"
	ProblemTypeForbidden        = "urn:hris:problem:forbidden"
	ProblemTypeCSRF             = "urn:hris:problem:csrf"
	ProblemTypeNotFound         = "urn:hris:problem:not-found"
	ProblemTypeMethodNotAllowed = "urn:hris:problem:method-not-allowed"
	ProblemTypeConflict         = "urn:hris:problem:conflict"
	ProblemTypeInvalidLogin     = "urn:hris:problem:invalid-credentials"
	ProblemTypeMFARequired      = "urn:hris:problem:mfa-required"
	ProblemTypeAccountLocked    = "urn:hris:problem:account-locked"
	ProblemTypeTooLarge         = "urn:hris:problem:payload-too-large"
	ProblemTypeTooManyRequests  = "urn:hris:problem:too-many-requests"
	ProblemTypeInternal         = "urn:hris:problem:internal"
)

// Error is an error with a known HTTP meaning. Handlers and services return
// it (wrapped or not); ErrorWriter renders it as problem+json. Any other
// error becomes a generic 500.
type Error struct {
	Status int
	Type   string
	Title  string
	Detail string
	// Fields lists per-field errors; only validation errors carry them.
	Fields []FieldError
	// Extensions are extra members of the problem object (RFC 9457 section
	// 3.2), e.g. locked_until. They never override the standard members.
	Extensions map[string]any
	// Header holds response headers to set with the problem, e.g.
	// Retry-After on a 429.
	Header http.Header
	// Err is the cause. It is logged for 5xx responses and never sent.
	Err error
}

func (e *Error) Error() string {
	msg := fmt.Sprintf("%d %s", e.Status, e.Type)
	if e.Detail != "" {
		msg += ": " + e.Detail
	}
	if e.Err != nil {
		msg += ": " + e.Err.Error()
	}
	return msg
}

func (e *Error) Unwrap() error { return e.Err }

// NewValidationError reports invalid input, one FieldError per field. All
// field errors of a request should be returned together.
func NewValidationError(fields ...FieldError) *Error {
	return &Error{
		Status: http.StatusUnprocessableEntity,
		Type:   ProblemTypeValidation,
		Title:  "Data tidak valid",
		Detail: "Periksa kembali isian yang ditandai.",
		Fields: fields,
	}
}

// NewNotFoundError reports a resource that does not exist or that the
// caller may not know exists.
func NewNotFoundError(detail string) *Error {
	return &Error{Status: http.StatusNotFound, Type: ProblemTypeNotFound, Title: "Data tidak ditemukan", Detail: detail}
}

// NewConflictError reports a request that conflicts with the current state.
func NewConflictError(detail string) *Error {
	return &Error{Status: http.StatusConflict, Type: ProblemTypeConflict, Title: "Konflik dengan data saat ini", Detail: detail}
}

// NewForbiddenError reports a caller who may not perform the action.
func NewForbiddenError(detail string) *Error {
	return &Error{Status: http.StatusForbidden, Type: ProblemTypeForbidden, Title: "Akses ditolak", Detail: detail}
}

// NewUnauthorizedError reports a missing or expired session.
func NewUnauthorizedError(detail string) *Error {
	return &Error{Status: http.StatusUnauthorized, Type: ProblemTypeUnauthorized, Title: "Belum masuk", Detail: detail}
}

// NewInvalidCredentialsError reports a failed login without saying whether
// the email or the password was wrong.
func NewInvalidCredentialsError() *Error {
	return &Error{
		Status: http.StatusUnauthorized,
		Type:   ProblemTypeInvalidLogin,
		Title:  "Email atau password salah",
		Detail: "Periksa kembali email dan password Anda.",
	}
}

// NewMFARequiredError reports a session that still waits for its second
// factor.
func NewMFARequiredError() *Error {
	return &Error{
		Status: http.StatusUnauthorized,
		Type:   ProblemTypeMFARequired,
		Title:  "Verifikasi dua langkah belum selesai",
		Detail: "Selesaikan verifikasi dua langkah, atau masuk ulang.",
	}
}

// NewAccountLockedError reports an account locked after repeated failed
// logins; until is when it unlocks by itself.
func NewAccountLockedError(until time.Time) *Error {
	return &Error{
		Status: http.StatusLocked,
		Type:   ProblemTypeAccountLocked,
		Title:  "Akun terkunci sementara",
		Detail: "Terlalu banyak percobaan masuk yang gagal. Akun terbuka otomatis pada waktu yang tertera, " +
			"atau atur ulang password lewat Lupa password untuk membukanya sekarang.",
		Extensions: map[string]any{"locked_until": until.UTC().Format(time.RFC3339)},
	}
}

// NewTooManyRequestsError reports a rate limit; retryAfter becomes the
// Retry-After header in whole seconds (at least 1).
func NewTooManyRequestsError(detail string, retryAfter time.Duration) *Error {
	secs := max(1, int64(math.Ceil(retryAfter.Seconds())))
	return &Error{
		Status: http.StatusTooManyRequests,
		Type:   ProblemTypeTooManyRequests,
		Title:  "Terlalu banyak percobaan",
		Detail: detail,
		Header: http.Header{"Retry-After": []string{strconv.FormatInt(secs, 10)}},
	}
}

func newBadRequestError(detail string, cause error) *Error {
	return &Error{Status: http.StatusBadRequest, Type: ProblemTypeBadRequest, Title: "Request tidak dapat dibaca", Detail: detail, Err: cause}
}

func newCSRFError() *Error {
	return &Error{
		Status: http.StatusForbidden,
		Type:   ProblemTypeCSRF,
		Title:  "Token keamanan tidak valid",
		Detail: "Muat ulang halaman lalu coba lagi.",
	}
}

func newInternalError(cause error) *Error {
	return &Error{
		Status: http.StatusInternalServerError,
		Type:   ProblemTypeInternal,
		Title:  "Terjadi kesalahan pada server",
		Detail: "Coba lagi beberapa saat lagi. Bila terus berulang, laporkan id request ini.",
		Err:    cause,
	}
}

// ErrorWriter turns errors into problem+json responses. It is the one place
// that maps errors to HTTP statuses: when a lower layer gets an error type
// of its own, add its case to classify, not to the handlers.
type ErrorWriter struct {
	log *slog.Logger
}

// NewErrorWriter returns an ErrorWriter that logs 5xx causes to log.
func NewErrorWriter(log *slog.Logger) *ErrorWriter {
	return &ErrorWriter{log: log}
}

// WriteError writes the problem for an error returned while handling a
// request. Unknown errors become 500 with a generic message; the cause is
// logged with the request id. Use it as the strict server's
// ResponseErrorHandlerFunc.
func (ew *ErrorWriter) WriteError(w http.ResponseWriter, r *http.Request, err error) {
	e := classify(err)
	if e == nil {
		e = newInternalError(err)
	}
	ew.write(w, r, e)
}

// WriteRequestError writes the problem for an error raised while reading or
// validating the request: unknown errors become 400, not 500. Use it as the
// strict server's RequestErrorHandlerFunc and the chi wrapper's
// ErrorHandlerFunc.
func (ew *ErrorWriter) WriteRequestError(w http.ResponseWriter, r *http.Request, err error) {
	e := classify(err)
	if e == nil {
		e = newBadRequestError("Format request tidak sesuai kontrak API.", err)
	}
	ew.write(w, r, e)
}

// NotFound is the router's handler for unknown paths.
func (ew *ErrorWriter) NotFound(w http.ResponseWriter, r *http.Request) {
	ew.write(w, r, &Error{
		Status: http.StatusNotFound,
		Type:   ProblemTypeNotFound,
		Title:  "Alamat tidak ditemukan",
		Detail: "Tidak ada endpoint di alamat ini.",
	})
}

// MethodNotAllowed is the router's handler for a known path with the wrong
// method.
func (ew *ErrorWriter) MethodNotAllowed(w http.ResponseWriter, r *http.Request) {
	ew.write(w, r, &Error{
		Status: http.StatusMethodNotAllowed,
		Type:   ProblemTypeMethodNotAllowed,
		Title:  "Method tidak didukung",
		Detail: fmt.Sprintf("Endpoint ini tidak menerima method %s.", r.Method),
	})
}

// classify maps err to its problem, or returns nil when err is unknown.
func classify(err error) *Error {
	if e, ok := errors.AsType[*Error](err); ok {
		return e
	}
	if e, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return &Error{
			Status: http.StatusRequestEntityTooLarge,
			Type:   ProblemTypeTooLarge,
			Title:  "Request terlalu besar",
			Detail: fmt.Sprintf("Ukuran body maksimal %d byte.", e.Limit),
			Err:    err,
		}
	}
	if e := classifyOpenAPIError(err); e != nil {
		return e
	}
	return classifyBindingError(err)
}

func (ew *ErrorWriter) write(w http.ResponseWriter, r *http.Request, e *Error) {
	ctx := r.Context()
	reqID := RequestIDFrom(ctx)
	if e.Status >= http.StatusInternalServerError {
		ew.log.ErrorContext(ctx, "request failed",
			slog.String("request_id", reqID),
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", e.Status),
			slog.Any("error", e.Err))
	}

	p := Problem{
		Type:   e.Type,
		Title:  e.Title,
		Status: int32(e.Status), //nolint:gosec // HTTP status codes fit in int32.
	}
	if e.Detail != "" {
		p.Detail = &e.Detail
	}
	if path := r.URL.Path; path != "" {
		p.Instance = &path
	}
	if reqID != "" {
		p.RequestID = &reqID
	}
	if len(e.Fields) > 0 {
		p.Errors = &e.Fields
	}

	body, err := marshalProblem(p, e.Extensions)
	if err != nil {
		// Problem holds only strings and ints and extensions are plain
		// values; this cannot fail.
		ew.log.ErrorContext(ctx, "encode problem", slog.String("request_id", reqID), slog.Any("error", err))
		return
	}
	h := w.Header()
	for k, v := range e.Header {
		h[k] = v
	}
	h.Set("Content-Type", ProblemContentType)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(e.Status)
	_, _ = w.Write(body)
}

// marshalProblem encodes p with the extension members added. Standard
// members win over an extension with the same name.
func marshalProblem(p Problem, ext map[string]any) ([]byte, error) {
	if len(ext) == 0 {
		return json.Marshal(p)
	}
	std, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(std, &members); err != nil {
		return nil, err
	}
	out := make(map[string]any, len(members)+len(ext))
	maps.Copy(out, ext)
	for k, v := range members {
		out[k] = v
	}
	return json.Marshal(out)
}
