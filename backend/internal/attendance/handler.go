package attendance

import (
	"context"
	"errors"

	"github.com/mohammadalviyan/hris/backend/internal/auth"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

// Handler serves the attendance operations of the strict server. Embed it
// in the type passed to httpapi.NewStrictHandlerWithOptions.
type Handler struct {
	svc *Service
}

// NewHandler returns the attendance handlers for svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

var errNoCaller = errors.New("attendance: handler reached without a tenant or subject")

// callerFrom collects what the /api/ chain put in the context: the tenant,
// the subject (rbac.Authorize loads it for every operation of this
// package: they need a permission, or rbac.SignedInSubject) and the client
// address.
func callerFrom(ctx context.Context) (Caller, error) {
	t, ok := tenant.FromContext(ctx)
	if !ok {
		return Caller{}, errNoCaller
	}
	sub, ok := rbac.SubjectFrom(ctx)
	if !ok {
		return Caller{}, errNoCaller
	}
	meta := auth.RequestMetaFrom(ctx)
	return Caller{Tenant: t, Subject: sub, IP: meta.IP, UserAgent: meta.UserAgent}, nil
}

func (h *Handler) ListWorkSchedules(ctx context.Context, _ httpapi.ListWorkSchedulesRequestObject) (httpapi.ListWorkSchedulesResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.svc.ListWorkSchedules(ctx, c)
	if err != nil {
		return nil, err
	}
	return httpapi.ListWorkSchedules200JSONResponse{Items: items}, nil
}

func (h *Handler) CreateWorkSchedule(ctx context.Context, req httpapi.CreateWorkScheduleRequestObject) (httpapi.CreateWorkScheduleResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.CreateWorkSchedule(ctx, c, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateWorkSchedule201JSONResponse(out), nil
}

func (h *Handler) UpdateWorkSchedule(ctx context.Context, req httpapi.UpdateWorkScheduleRequestObject) (httpapi.UpdateWorkScheduleResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.UpdateWorkSchedule(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.UpdateWorkSchedule200JSONResponse(out), nil
}

func (h *Handler) DeleteWorkSchedule(ctx context.Context, req httpapi.DeleteWorkScheduleRequestObject) (httpapi.DeleteWorkScheduleResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	err = h.svc.DeleteWorkSchedule(ctx, c, req.ID)
	if err != nil {
		return nil, err
	}
	return httpapi.DeleteWorkSchedule204Response{}, nil
}

func (h *Handler) ListAttendancePolicies(ctx context.Context, req httpapi.ListAttendancePoliciesRequestObject) (httpapi.ListAttendancePoliciesResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.svc.ListAttendancePolicies(ctx, c, req.Params.EntityID)
	if err != nil {
		return nil, err
	}
	return httpapi.ListAttendancePolicies200JSONResponse{Items: items}, nil
}

func (h *Handler) GetBranchAttendancePolicy(ctx context.Context, req httpapi.GetBranchAttendancePolicyRequestObject) (httpapi.GetBranchAttendancePolicyResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.GetBranchAttendancePolicy(ctx, c, req.ID)
	if err != nil {
		return nil, err
	}
	return httpapi.GetBranchAttendancePolicy200JSONResponse(out), nil
}

func (h *Handler) SetBranchAttendancePolicy(ctx context.Context, req httpapi.SetBranchAttendancePolicyRequestObject) (httpapi.SetBranchAttendancePolicyResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.SetBranchAttendancePolicy(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.SetBranchAttendancePolicy200JSONResponse(out), nil
}

func (h *Handler) ListHolidays(ctx context.Context, req httpapi.ListHolidaysRequestObject) (httpapi.ListHolidaysResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.ListHolidays(ctx, c, req.Params.Year, req.Params.EntityID)
	if err != nil {
		return nil, err
	}
	return httpapi.ListHolidays200JSONResponse(out), nil
}

func (h *Handler) ListCompanyHolidays(ctx context.Context, req httpapi.ListCompanyHolidaysRequestObject) (httpapi.ListCompanyHolidaysResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.svc.ListCompanyHolidays(ctx, c, req.Params.Year)
	if err != nil {
		return nil, err
	}
	return httpapi.ListCompanyHolidays200JSONResponse{Items: items}, nil
}

func (h *Handler) CreateCompanyHoliday(ctx context.Context, req httpapi.CreateCompanyHolidayRequestObject) (httpapi.CreateCompanyHolidayResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.CreateCompanyHoliday(ctx, c, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateCompanyHoliday201JSONResponse(out), nil
}

func (h *Handler) DeleteCompanyHoliday(ctx context.Context, req httpapi.DeleteCompanyHolidayRequestObject) (httpapi.DeleteCompanyHolidayResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	err = h.svc.DeleteCompanyHoliday(ctx, c, req.ID)
	if err != nil {
		return nil, err
	}
	return httpapi.DeleteCompanyHoliday204Response{}, nil
}
