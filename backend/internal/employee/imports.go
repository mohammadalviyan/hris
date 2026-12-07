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

func (h *Handler) GetEmployeeImportTemplate(context.Context, httpapi.GetEmployeeImportTemplateRequestObject) (httpapi.GetEmployeeImportTemplateResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) CreateEmployeeImport(context.Context, httpapi.CreateEmployeeImportRequestObject) (httpapi.CreateEmployeeImportResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) GetEmployeeImport(context.Context, httpapi.GetEmployeeImportRequestObject) (httpapi.GetEmployeeImportResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) DeleteEmployeeImport(context.Context, httpapi.DeleteEmployeeImportRequestObject) (httpapi.DeleteEmployeeImportResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) SetEmployeeImportMapping(context.Context, httpapi.SetEmployeeImportMappingRequestObject) (httpapi.SetEmployeeImportMappingResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) CommitEmployeeImport(context.Context, httpapi.CommitEmployeeImportRequestObject) (httpapi.CommitEmployeeImportResponseObject, error) {
	return nil, errNotImplemented
}
