package employee

import (
	"context"
	"net/http"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

// errNotImplemented answers operations whose contract exists but whose
// implementation has not landed yet.
var errNotImplemented = &httpapi.Error{
	Status: http.StatusNotImplemented,
	Type:   httpapi.ProblemTypeInternal,
	Title:  "Belum tersedia",
	Detail: "Fitur ini belum tersedia.",
}

func (h *Handler) ListEmployeeDrafts(context.Context, httpapi.ListEmployeeDraftsRequestObject) (httpapi.ListEmployeeDraftsResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) CreateEmployeeDraft(context.Context, httpapi.CreateEmployeeDraftRequestObject) (httpapi.CreateEmployeeDraftResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) GetEmployeeDraft(context.Context, httpapi.GetEmployeeDraftRequestObject) (httpapi.GetEmployeeDraftResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) UpdateEmployeeDraft(context.Context, httpapi.UpdateEmployeeDraftRequestObject) (httpapi.UpdateEmployeeDraftResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) DeleteEmployeeDraft(context.Context, httpapi.DeleteEmployeeDraftRequestObject) (httpapi.DeleteEmployeeDraftResponseObject, error) {
	return nil, errNotImplemented
}
