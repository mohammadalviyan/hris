package attendance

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

func (h *Handler) GetBiometricConsentText(context.Context, httpapi.GetBiometricConsentTextRequestObject) (httpapi.GetBiometricConsentTextResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) GrantConsent(context.Context, httpapi.GrantConsentRequestObject) (httpapi.GrantConsentResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) RevokeBiometricConsent(context.Context, httpapi.RevokeBiometricConsentRequestObject) (httpapi.RevokeBiometricConsentResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) CreateFaceEnrollment(context.Context, httpapi.CreateFaceEnrollmentRequestObject) (httpapi.CreateFaceEnrollmentResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) GetFaceEnrollmentStatus(context.Context, httpapi.GetFaceEnrollmentStatusRequestObject) (httpapi.GetFaceEnrollmentStatusResponseObject, error) {
	return nil, errNotImplemented
}
