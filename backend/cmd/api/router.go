package main

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/mohammadalviyan/hris/backend/internal/attendance"
	"github.com/mohammadalviyan/hris/backend/internal/auth"
	"github.com/mohammadalviyan/hris/backend/internal/employee"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/org"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

// newRouter builds the HTTP handler: global middleware, the /api/ chain,
// and the routes generated from backend/api/openapi.yaml.
//
// Order matters. Global middleware runs for every request, /healthz
// included:
//
//	request id → access log → panic recovery → OpenAPI validation → route
//
// Requests under /api/ also pass the /api/ chain between recovery and
// validation:
//
//	tenant resolution → operation match → session → CSRF → authorization
//
// Tenant resolution reads the Host header against baseDomain (the hostname
// of TENANT_BASE_URL, "localhost" in development) and answers 404 for an
// unknown subdomain before any other /api/ work. /healthz needs no tenant.
// The operation match stores the operationId of the request; the session
// and authorization middleware look up its rule in internal/rbac. Both deny
// by default: every /api/ operation needs a complete session unless its
// rule says otherwise, and an operation outside the caller's roles (or
// without a rule) gets 403 before its request is validated.
func newRouter(log *slog.Logger, tenants tenant.Lookup, baseDomain string, authHandler *auth.Handler, orgHandler *org.Handler, employeeHandler *employee.Handler, attendanceHandler *attendance.Handler) (http.Handler, error) {
	ew := httpapi.NewErrorWriter(log)

	spec, err := httpapi.GetSpec()
	if err != nil {
		return nil, fmt.Errorf("load embedded openapi spec: %w", err)
	}
	validate, err := httpapi.NewRequestValidator(spec, ew)
	if err != nil {
		return nil, err
	}
	csrf := httpapi.NewCSRF(ew)
	matchOperation, err := httpapi.NewOperationMatcher(spec)
	if err != nil {
		return nil, err
	}

	r := chi.NewRouter()
	r.NotFound(ew.NotFound)
	r.MethodNotAllowed(ew.MethodNotAllowed)
	r.Use(
		httpapi.RequestID,
		httpapi.AccessLog(log),
		httpapi.Recoverer(ew),
		httpapi.ForPathPrefix("/api/",
			tenant.Middleware(tenants, baseDomain,
				tenant.WithLogger(log),
				tenant.WithErrorWriter(tenantErrorWriter(ew)),
			),
			matchOperation,
			authHandler.Middleware(ew),
			csrf.Handler,
			rbac.Authorize(ew, authHandler.LoadSubject),
		),
		validate,
	)

	strict := httpapi.NewStrictHandlerWithOptions(server{Handler: authHandler, orgHandler: orgHandler, employeeHandler: employeeHandler, attendanceHandler: attendanceHandler}, nil, httpapi.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  ew.WriteRequestError,
		ResponseErrorHandlerFunc: ew.WriteError,
	})
	httpapi.HandlerWithOptions(strict, httpapi.ChiServerOptions{
		BaseRouter:       r,
		ErrorHandlerFunc: ew.WriteRequestError,
	})
	return r, nil
}

// server implements httpapi.StrictServerInterface by combining the
// handlers of each module.
type server struct {
	httpapi.Server
	*auth.Handler
	*orgHandler
	*employeeHandler
	*attendanceHandler
}

// orgHandler gives org.Handler its own embedded field name next to
// auth.Handler.
type orgHandler = org.Handler

// employeeHandler does the same for employee.Handler.
type employeeHandler = employee.Handler

// attendanceHandler does the same for attendance.Handler.
type attendanceHandler = attendance.Handler

// errTenantLookup is the cause logged when the tenant lookup fails; the
// tenant middleware logs the underlying database error itself.
var errTenantLookup = errors.New("tenant lookup failed")

// tenantErrorWriter renders tenant resolution failures through the API's
// shared ErrorWriter, so they carry the request id like every other problem.
func tenantErrorWriter(ew *httpapi.ErrorWriter) tenant.ErrorWriter {
	return func(w http.ResponseWriter, r *http.Request, status int) {
		if status == http.StatusNotFound {
			ew.WriteError(w, r, &httpapi.Error{
				Status: http.StatusNotFound,
				Type:   httpapi.ProblemTypeNotFound,
				Title:  "Perusahaan tidak ditemukan",
				Detail: "Alamat ini tidak terdaftar sebagai perusahaan di HRIS. Periksa kembali alamat yang Anda buka.",
			})
			return
		}
		ew.WriteError(w, r, errTenantLookup)
	}
}
