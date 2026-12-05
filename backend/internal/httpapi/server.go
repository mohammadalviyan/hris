package httpapi

import "context"

// Server implements StrictServerInterface. Each module adds its handlers by
// embedding its own handler type here as /api/v1 endpoints are added.
type Server struct{}

var _ StrictServerInterface = Server{}

// GetHealthz is the liveness probe: it answers while the process can serve
// HTTP and does not touch the database.
func (Server) GetHealthz(context.Context, GetHealthzRequestObject) (GetHealthzResponseObject, error) {
	noStore := "no-store"
	return GetHealthz200JSONResponse{
		Body:    Health{Status: HealthStatusOk},
		Headers: GetHealthz200ResponseHeaders{CacheControl: &noStore},
	}, nil
}
