package main

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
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
//	tenant resolution → (session, HRIS-004) → CSRF
func newRouter(log *slog.Logger) (http.Handler, error) {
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

	r := chi.NewRouter()
	r.NotFound(ew.NotFound)
	r.MethodNotAllowed(ew.MethodNotAllowed)
	r.Use(
		httpapi.RequestID,
		httpapi.AccessLog(log),
		httpapi.Recoverer(ew),
		httpapi.ForPathPrefix("/api/",
			// tenant resolution: HRIS-003 (Host → tenants.slug, unknown → 404)
			// session: HRIS-004 (hris_session → user, 401 problem)
			csrf.Handler,
		),
		validate,
	)

	strict := httpapi.NewStrictHandlerWithOptions(httpapi.Server{}, nil, httpapi.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  ew.WriteRequestError,
		ResponseErrorHandlerFunc: ew.WriteError,
	})
	httpapi.HandlerWithOptions(strict, httpapi.ChiServerOptions{
		BaseRouter:       r,
		ErrorHandlerFunc: ew.WriteRequestError,
	})
	return r, nil
}
