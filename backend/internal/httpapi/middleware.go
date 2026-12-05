package httpapi

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// RequestIDHeader carries the request id in both directions.
const RequestIDHeader = "X-Request-Id"

const maxRequestIDLen = 128

type requestIDKey struct{}

// RequestID gives every request an id: the incoming X-Request-Id when it is
// short and made of safe characters (set by a proxy), otherwise a new
// random one. The id is echoed in the response header, stored in the
// context, and appears in logs and problem responses.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(RequestIDHeader)
		if !validRequestID(id) {
			id = rand.Text()
		}
		w.Header().Set(RequestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
	})
}

// RequestIDFrom returns the request id stored by RequestID, or "".
func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

func validRequestID(id string) bool {
	if id == "" || len(id) > maxRequestIDLen {
		return false
	}
	for _, c := range id {
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.'
		if !ok {
			return false
		}
	}
	return true
}

// AccessLog logs one line per request: request id, method, path (without
// the query string, which may hold personal data), route, status, size and
// duration. /healthz is logged at debug level so probes do not flood the log.
func AccessLog(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			defer func(ctx context.Context) {
				level := slog.LevelInfo
				if r.URL.Path == "/healthz" {
					level = slog.LevelDebug
				}
				status := ww.Status()
				if status == 0 {
					status = http.StatusOK
				}
				var route string
				if rc := chi.RouteContext(ctx); rc != nil {
					route = rc.RoutePattern()
				}
				log.LogAttrs(ctx, level, "http request",
					slog.String("request_id", RequestIDFrom(ctx)),
					slog.String("method", r.Method),
					slog.String("path", r.URL.Path),
					slog.String("route", route),
					slog.Int("status", status),
					slog.Int("bytes", ww.BytesWritten()),
					slog.Duration("duration", time.Since(start)))
			}(r.Context())
			next.ServeHTTP(ww, r)
		})
	}
}

// Recoverer turns a panic into a logged 500 problem response, so one bad
// request does not take the connection down silently. http.ErrAbortHandler
// is re-panicked, as net/http expects.
func Recoverer(ew *ErrorWriter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			defer func(ctx context.Context) {
				rec := recover()
				if rec == nil {
					return
				}
				if rec == http.ErrAbortHandler { //nolint:errorlint,err113 // sentinel compared as net/http does.
					panic(rec)
				}
				err := &panicError{value: rec, stack: debug.Stack()}
				if ww.Status() != 0 {
					// Headers are already out; log only, nothing useful can be sent.
					ew.log.ErrorContext(ctx, "request failed after response started",
						slog.String("request_id", RequestIDFrom(ctx)),
						slog.String("method", r.Method),
						slog.String("path", r.URL.Path),
						slog.Any("error", err))
					return
				}
				// ErrorWriter logs the cause (value and stack) with the request id.
				ew.write(ww, r, newInternalError(err))
			}(r.Context())
			next.ServeHTTP(ww, r)
		})
	}
}

// panicError carries a recovered panic value and the stack where it
// happened into the log.
type panicError struct {
	value any
	stack []byte
}

func (e *panicError) Error() string {
	return fmt.Sprintf("panic: %v\n%s", e.value, e.stack)
}

// ForPathPrefix applies mws only to requests whose path starts with
// prefix. The API router uses it to keep tenant, session and CSRF handling
// on /api/ while /healthz stays reachable without a tenant.
func ForPathPrefix(prefix string, mws ...func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		scoped := chi.Chain(mws...).Handler(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, prefix) {
				scoped.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
