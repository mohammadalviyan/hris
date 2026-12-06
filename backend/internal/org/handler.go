// Package org is the organization module (HRIS-007): tenant profile,
// entities, branches, departments, positions, grades, minimum-wage regions
// and the org chart.
package org

import (
	"context"
	"net/http"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

// Handler implements the organization operations of
// httpapi.StrictServerInterface.
type Handler struct{}

// errNotImplemented answers operations whose contract exists but whose
// implementation has not landed yet.
var errNotImplemented = &httpapi.Error{
	Status: http.StatusNotImplemented,
	Type:   httpapi.ProblemTypeInternal,
	Title:  "Belum tersedia",
	Detail: "Fitur ini belum tersedia.",
}

// GetTenant is not implemented yet.
func (Handler) GetTenant(context.Context, httpapi.GetTenantRequestObject) (httpapi.GetTenantResponseObject, error) {
	return nil, errNotImplemented
}

// UpdateTenant is not implemented yet.
func (Handler) UpdateTenant(context.Context, httpapi.UpdateTenantRequestObject) (httpapi.UpdateTenantResponseObject, error) {
	return nil, errNotImplemented
}

// ListEntities is not implemented yet.
func (Handler) ListEntities(context.Context, httpapi.ListEntitiesRequestObject) (httpapi.ListEntitiesResponseObject, error) {
	return nil, errNotImplemented
}

// CreateEntity is not implemented yet.
func (Handler) CreateEntity(context.Context, httpapi.CreateEntityRequestObject) (httpapi.CreateEntityResponseObject, error) {
	return nil, errNotImplemented
}

// GetEntity is not implemented yet.
func (Handler) GetEntity(context.Context, httpapi.GetEntityRequestObject) (httpapi.GetEntityResponseObject, error) {
	return nil, errNotImplemented
}

// UpdateEntity is not implemented yet.
func (Handler) UpdateEntity(context.Context, httpapi.UpdateEntityRequestObject) (httpapi.UpdateEntityResponseObject, error) {
	return nil, errNotImplemented
}

// RevealEntity is not implemented yet.
func (Handler) RevealEntity(context.Context, httpapi.RevealEntityRequestObject) (httpapi.RevealEntityResponseObject, error) {
	return nil, errNotImplemented
}

// ListBranches is not implemented yet.
func (Handler) ListBranches(context.Context, httpapi.ListBranchesRequestObject) (httpapi.ListBranchesResponseObject, error) {
	return nil, errNotImplemented
}

// CreateBranch is not implemented yet.
func (Handler) CreateBranch(context.Context, httpapi.CreateBranchRequestObject) (httpapi.CreateBranchResponseObject, error) {
	return nil, errNotImplemented
}

// GetBranch is not implemented yet.
func (Handler) GetBranch(context.Context, httpapi.GetBranchRequestObject) (httpapi.GetBranchResponseObject, error) {
	return nil, errNotImplemented
}

// UpdateBranch is not implemented yet.
func (Handler) UpdateBranch(context.Context, httpapi.UpdateBranchRequestObject) (httpapi.UpdateBranchResponseObject, error) {
	return nil, errNotImplemented
}

// DeleteBranch is not implemented yet.
func (Handler) DeleteBranch(context.Context, httpapi.DeleteBranchRequestObject) (httpapi.DeleteBranchResponseObject, error) {
	return nil, errNotImplemented
}

// ListDepartments is not implemented yet.
func (Handler) ListDepartments(context.Context, httpapi.ListDepartmentsRequestObject) (httpapi.ListDepartmentsResponseObject, error) {
	return nil, errNotImplemented
}

// CreateDepartment is not implemented yet.
func (Handler) CreateDepartment(context.Context, httpapi.CreateDepartmentRequestObject) (httpapi.CreateDepartmentResponseObject, error) {
	return nil, errNotImplemented
}

// UpdateDepartment is not implemented yet.
func (Handler) UpdateDepartment(context.Context, httpapi.UpdateDepartmentRequestObject) (httpapi.UpdateDepartmentResponseObject, error) {
	return nil, errNotImplemented
}

// DeleteDepartment is not implemented yet.
func (Handler) DeleteDepartment(context.Context, httpapi.DeleteDepartmentRequestObject) (httpapi.DeleteDepartmentResponseObject, error) {
	return nil, errNotImplemented
}

// ListPositions is not implemented yet.
func (Handler) ListPositions(context.Context, httpapi.ListPositionsRequestObject) (httpapi.ListPositionsResponseObject, error) {
	return nil, errNotImplemented
}

// CreatePosition is not implemented yet.
func (Handler) CreatePosition(context.Context, httpapi.CreatePositionRequestObject) (httpapi.CreatePositionResponseObject, error) {
	return nil, errNotImplemented
}

// UpdatePosition is not implemented yet.
func (Handler) UpdatePosition(context.Context, httpapi.UpdatePositionRequestObject) (httpapi.UpdatePositionResponseObject, error) {
	return nil, errNotImplemented
}

// DeletePosition is not implemented yet.
func (Handler) DeletePosition(context.Context, httpapi.DeletePositionRequestObject) (httpapi.DeletePositionResponseObject, error) {
	return nil, errNotImplemented
}

// ListGrades is not implemented yet.
func (Handler) ListGrades(context.Context, httpapi.ListGradesRequestObject) (httpapi.ListGradesResponseObject, error) {
	return nil, errNotImplemented
}

// CreateGrade is not implemented yet.
func (Handler) CreateGrade(context.Context, httpapi.CreateGradeRequestObject) (httpapi.CreateGradeResponseObject, error) {
	return nil, errNotImplemented
}

// UpdateGrade is not implemented yet.
func (Handler) UpdateGrade(context.Context, httpapi.UpdateGradeRequestObject) (httpapi.UpdateGradeResponseObject, error) {
	return nil, errNotImplemented
}

// DeleteGrade is not implemented yet.
func (Handler) DeleteGrade(context.Context, httpapi.DeleteGradeRequestObject) (httpapi.DeleteGradeResponseObject, error) {
	return nil, errNotImplemented
}

// ListMinWageRegions is not implemented yet.
func (Handler) ListMinWageRegions(context.Context, httpapi.ListMinWageRegionsRequestObject) (httpapi.ListMinWageRegionsResponseObject, error) {
	return nil, errNotImplemented
}

// GetOrgChart is not implemented yet.
func (Handler) GetOrgChart(context.Context, httpapi.GetOrgChartRequestObject) (httpapi.GetOrgChartResponseObject, error) {
	return nil, errNotImplemented
}
