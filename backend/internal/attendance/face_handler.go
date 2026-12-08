package attendance

import (
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"

	"github.com/mohammadalviyan/hris/backend/internal/facematch"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

func noStore() *string {
	v := "no-store"
	return &v
}

func (h *Handler) GetBiometricConsentText(context.Context, httpapi.GetBiometricConsentTextRequestObject) (httpapi.GetBiometricConsentTextResponseObject, error) {
	out, err := h.svc.BiometricConsentText()
	if err != nil {
		return nil, err
	}
	return httpapi.GetBiometricConsentText200JSONResponse(out), nil
}

func (h *Handler) GrantConsent(ctx context.Context, req httpapi.GrantConsentRequestObject) (httpapi.GrantConsentResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, created, err := h.svc.GrantConsent(ctx, c, *req.Body)
	if err != nil {
		return nil, err
	}
	if created {
		return httpapi.GrantConsent201JSONResponse(out), nil
	}
	return httpapi.GrantConsent200JSONResponse(out), nil
}

func (h *Handler) RevokeBiometricConsent(ctx context.Context, _ httpapi.RevokeBiometricConsentRequestObject) (httpapi.RevokeBiometricConsentResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.RevokeBiometricConsent(ctx, c)
	if err != nil {
		return nil, err
	}
	return httpapi.RevokeBiometricConsent200JSONResponse(out), nil
}

func (h *Handler) CreateFaceEnrollment(ctx context.Context, req httpapi.CreateFaceEnrollmentRequestObject) (httpapi.CreateFaceEnrollmentResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	photos, err := readFacePhotos(req.Body)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.EnrollFace(ctx, c, photos)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateFaceEnrollment201JSONResponse(out), nil
}

func (h *Handler) GetFaceEnrollmentStatus(ctx context.Context, _ httpapi.GetFaceEnrollmentStatusRequestObject) (httpapi.GetFaceEnrollmentStatusResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.FaceEnrollmentStatus(ctx, c)
	if err != nil {
		return nil, err
	}
	return httpapi.GetFaceEnrollmentStatus200JSONResponse{
		Body: out, Headers: httpapi.GetFaceEnrollmentStatus200ResponseHeaders{CacheControl: noStore()},
	}, nil
}

// readFacePhotos reads the parts front, left and right into memory (never
// to disk), each at most one byte past facematch.MaxImageBytes so the
// provider can report too_large. Other parts are skipped; a repeated pose
// keeps the first.
func readFacePhotos(mr *multipart.Reader) (FacePhotos, error) {
	photos := FacePhotos{}
	if mr == nil {
		return photos, nil
	}
	poses := map[string]facematch.Pose{}
	for _, p := range facematch.Poses {
		poses[string(p)] = p
	}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			return photos, nil
		}
		if err != nil {
			return nil, badRequest("Body multipart tidak bisa dibaca.", err)
		}
		pose, ok := poses[part.FormName()]
		if !ok || photos[pose] != nil {
			_ = part.Close()
			continue
		}
		data, err := io.ReadAll(io.LimitReader(part, facematch.MaxImageBytes+1))
		_ = part.Close()
		if err != nil {
			return nil, badRequest("Foto tidak bisa dibaca.", err)
		}
		photos[pose] = data
	}
}

func badRequest(detail string, err error) error {
	return &httpapi.Error{
		Status: http.StatusBadRequest, Type: httpapi.ProblemTypeBadRequest, Title: "Request tidak bisa dibaca",
		Detail: detail, Err: err,
	}
}
