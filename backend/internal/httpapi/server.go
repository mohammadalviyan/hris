package httpapi

import "context"

// Server holds the handlers that belong to no module (/healthz). cmd/api
// embeds it together with each module's handler type (auth.Handler, ...)
// to implement StrictServerInterface.
type Server struct{}

// GetHealthz is the liveness probe: it answers while the process can serve
// HTTP and does not touch the database.
func (Server) GetHealthz(context.Context, GetHealthzRequestObject) (GetHealthzResponseObject, error) {
	noStore := "no-store"
	return GetHealthz200JSONResponse{
		Body:    Health{Status: HealthStatusOk},
		Headers: GetHealthz200ResponseHeaders{CacheControl: &noStore},
	}, nil
}
