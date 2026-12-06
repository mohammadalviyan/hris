package org

import (
	"context"
	"errors"

	"github.com/mohammadalviyan/hris/backend/internal/auth"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

// Handler serves the organization operations of the strict server. Embed
// it in the type passed to httpapi.NewStrictHandlerWithOptions.
type Handler struct {
	svc *Service
}

// NewHandler returns the organization handlers for svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

var errNoCaller = errors.New("org: handler reached without a tenant or subject")

// callerFrom collects what the /api/ chain put in the context: the tenant
// (tenant.Middleware), the subject (rbac.Authorize, present for every
// operation of this package because each needs a permission) and the
// client address (auth middleware).
func callerFrom(ctx context.Context) (Caller, error) {
	t, ok := tenant.FromContext(ctx)
	if !ok {
		return Caller{}, errNoCaller
	}
	sub, ok := rbac.SubjectFrom(ctx)
	if !ok {
		return Caller{}, errNoCaller
	}
	return Caller{Tenant: t, Subject: sub, IP: auth.RequestMetaFrom(ctx).IP}, nil
}

func (h *Handler) GetTenant(ctx context.Context, _ httpapi.GetTenantRequestObject) (httpapi.GetTenantResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.GetCompanyProfile(ctx, c)
	if err != nil {
		return nil, err
	}
	return httpapi.GetTenant200JSONResponse(out), nil
}

func (h *Handler) UpdateTenant(ctx context.Context, req httpapi.UpdateTenantRequestObject) (httpapi.UpdateTenantResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.UpdateCompanyProfile(ctx, c, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.UpdateTenant200JSONResponse(out), nil
}

func (h *Handler) ListEntities(ctx context.Context, _ httpapi.ListEntitiesRequestObject) (httpapi.ListEntitiesResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.svc.ListEntities(ctx, c)
	if err != nil {
		return nil, err
	}
	return httpapi.ListEntities200JSONResponse{Items: items}, nil
}

func (h *Handler) CreateEntity(ctx context.Context, req httpapi.CreateEntityRequestObject) (httpapi.CreateEntityResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.CreateEntity(ctx, c, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateEntity201JSONResponse(out), nil
}

func (h *Handler) GetEntity(ctx context.Context, req httpapi.GetEntityRequestObject) (httpapi.GetEntityResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.GetEntity(ctx, c, req.ID)
	if err != nil {
		return nil, err
	}
	return httpapi.GetEntity200JSONResponse(out), nil
}

func (h *Handler) UpdateEntity(ctx context.Context, req httpapi.UpdateEntityRequestObject) (httpapi.UpdateEntityResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.UpdateEntity(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.UpdateEntity200JSONResponse(out), nil
}

func (h *Handler) RevealEntity(ctx context.Context, req httpapi.RevealEntityRequestObject) (httpapi.RevealEntityResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	npwp, err := h.svc.RevealEntity(ctx, c, req.ID)
	if err != nil {
		return nil, err
	}
	noStore := "no-store"
	return httpapi.RevealEntity200JSONResponse{
		Body:    httpapi.EntityReveal{Npwp: npwp},
		Headers: httpapi.RevealEntity200ResponseHeaders{CacheControl: &noStore},
	}, nil
}

func (h *Handler) ListBranches(ctx context.Context, req httpapi.ListBranchesRequestObject) (httpapi.ListBranchesResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.svc.ListBranches(ctx, c, req.Params.EntityID)
	if err != nil {
		return nil, err
	}
	return httpapi.ListBranches200JSONResponse{Items: items}, nil
}

func (h *Handler) CreateBranch(ctx context.Context, req httpapi.CreateBranchRequestObject) (httpapi.CreateBranchResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.CreateBranch(ctx, c, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateBranch201JSONResponse(out), nil
}

func (h *Handler) GetBranch(ctx context.Context, req httpapi.GetBranchRequestObject) (httpapi.GetBranchResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.GetBranch(ctx, c, req.ID)
	if err != nil {
		return nil, err
	}
	return httpapi.GetBranch200JSONResponse(out), nil
}

func (h *Handler) UpdateBranch(ctx context.Context, req httpapi.UpdateBranchRequestObject) (httpapi.UpdateBranchResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.UpdateBranch(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.UpdateBranch200JSONResponse(out), nil
}

func (h *Handler) DeleteBranch(ctx context.Context, req httpapi.DeleteBranchRequestObject) (httpapi.DeleteBranchResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteBranch(ctx, c, req.ID); err != nil {
		return nil, err
	}
	return httpapi.DeleteBranch204Response{}, nil
}

func (h *Handler) ListDepartments(ctx context.Context, _ httpapi.ListDepartmentsRequestObject) (httpapi.ListDepartmentsResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.svc.ListDepartments(ctx, c)
	if err != nil {
		return nil, err
	}
	return httpapi.ListDepartments200JSONResponse{Items: items}, nil
}

func (h *Handler) CreateDepartment(ctx context.Context, req httpapi.CreateDepartmentRequestObject) (httpapi.CreateDepartmentResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.CreateDepartment(ctx, c, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateDepartment201JSONResponse(out), nil
}

func (h *Handler) UpdateDepartment(ctx context.Context, req httpapi.UpdateDepartmentRequestObject) (httpapi.UpdateDepartmentResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.UpdateDepartment(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.UpdateDepartment200JSONResponse(out), nil
}

func (h *Handler) DeleteDepartment(ctx context.Context, req httpapi.DeleteDepartmentRequestObject) (httpapi.DeleteDepartmentResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteDepartment(ctx, c, req.ID); err != nil {
		return nil, err
	}
	return httpapi.DeleteDepartment204Response{}, nil
}

func (h *Handler) ListPositions(ctx context.Context, _ httpapi.ListPositionsRequestObject) (httpapi.ListPositionsResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.svc.ListPositions(ctx, c)
	if err != nil {
		return nil, err
	}
	return httpapi.ListPositions200JSONResponse{Items: items}, nil
}

func (h *Handler) CreatePosition(ctx context.Context, req httpapi.CreatePositionRequestObject) (httpapi.CreatePositionResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.CreatePosition(ctx, c, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.CreatePosition201JSONResponse(out), nil
}

func (h *Handler) UpdatePosition(ctx context.Context, req httpapi.UpdatePositionRequestObject) (httpapi.UpdatePositionResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.UpdatePosition(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.UpdatePosition200JSONResponse(out), nil
}

func (h *Handler) DeletePosition(ctx context.Context, req httpapi.DeletePositionRequestObject) (httpapi.DeletePositionResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeletePosition(ctx, c, req.ID); err != nil {
		return nil, err
	}
	return httpapi.DeletePosition204Response{}, nil
}

func (h *Handler) ListGrades(ctx context.Context, _ httpapi.ListGradesRequestObject) (httpapi.ListGradesResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.svc.ListGrades(ctx, c)
	if err != nil {
		return nil, err
	}
	return httpapi.ListGrades200JSONResponse{Items: items}, nil
}

func (h *Handler) CreateGrade(ctx context.Context, req httpapi.CreateGradeRequestObject) (httpapi.CreateGradeResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.CreateGrade(ctx, c, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateGrade201JSONResponse(out), nil
}

func (h *Handler) UpdateGrade(ctx context.Context, req httpapi.UpdateGradeRequestObject) (httpapi.UpdateGradeResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.UpdateGrade(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.UpdateGrade200JSONResponse(out), nil
}

func (h *Handler) DeleteGrade(ctx context.Context, req httpapi.DeleteGradeRequestObject) (httpapi.DeleteGradeResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteGrade(ctx, c, req.ID); err != nil {
		return nil, err
	}
	return httpapi.DeleteGrade204Response{}, nil
}

func (h *Handler) ListMinWageRegions(ctx context.Context, _ httpapi.ListMinWageRegionsRequestObject) (httpapi.ListMinWageRegionsResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.svc.ListMinWageRegions(ctx, c)
	if err != nil {
		return nil, err
	}
	return httpapi.ListMinWageRegions200JSONResponse{Items: items}, nil
}

func (h *Handler) GetOrgChart(ctx context.Context, req httpapi.GetOrgChartRequestObject) (httpapi.GetOrgChartResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.svc.OrgChart(ctx, c, req.Params.EntityID, req.Params.BranchID)
	if err != nil {
		return nil, err
	}
	return httpapi.GetOrgChart200JSONResponse{Items: items}, nil
}
