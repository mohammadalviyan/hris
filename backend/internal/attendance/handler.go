// Package attendance serves attendance settings (HRIS-014): work
// schedules, the attendance policy of each branch, and the holiday
// calendar (platform holidays merged with company holidays).
package attendance

import (
	"context"
	"net/http"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

// Handler serves the attendance operations of the strict server. Embed it
// in the type passed to httpapi.NewStrictHandlerWithOptions.
type Handler struct{}

// NewHandler returns the attendance handlers.
func NewHandler() *Handler { return &Handler{} }

// errNotImplemented answers operations whose contract exists but whose
// implementation has not landed yet.
var errNotImplemented = &httpapi.Error{
	Status: http.StatusNotImplemented,
	Type:   httpapi.ProblemTypeInternal,
	Title:  "Belum tersedia",
	Detail: "Fitur ini belum tersedia.",
}

func (h *Handler) ListWorkSchedules(context.Context, httpapi.ListWorkSchedulesRequestObject) (httpapi.ListWorkSchedulesResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) CreateWorkSchedule(context.Context, httpapi.CreateWorkScheduleRequestObject) (httpapi.CreateWorkScheduleResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) UpdateWorkSchedule(context.Context, httpapi.UpdateWorkScheduleRequestObject) (httpapi.UpdateWorkScheduleResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) DeleteWorkSchedule(context.Context, httpapi.DeleteWorkScheduleRequestObject) (httpapi.DeleteWorkScheduleResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) ListAttendancePolicies(context.Context, httpapi.ListAttendancePoliciesRequestObject) (httpapi.ListAttendancePoliciesResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) GetBranchAttendancePolicy(context.Context, httpapi.GetBranchAttendancePolicyRequestObject) (httpapi.GetBranchAttendancePolicyResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) SetBranchAttendancePolicy(context.Context, httpapi.SetBranchAttendancePolicyRequestObject) (httpapi.SetBranchAttendancePolicyResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) ListHolidays(context.Context, httpapi.ListHolidaysRequestObject) (httpapi.ListHolidaysResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) ListCompanyHolidays(context.Context, httpapi.ListCompanyHolidaysRequestObject) (httpapi.ListCompanyHolidaysResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) CreateCompanyHoliday(context.Context, httpapi.CreateCompanyHolidayRequestObject) (httpapi.CreateCompanyHolidayResponseObject, error) {
	return nil, errNotImplemented
}

func (h *Handler) DeleteCompanyHoliday(context.Context, httpapi.DeleteCompanyHolidayRequestObject) (httpapi.DeleteCompanyHolidayResponseObject, error) {
	return nil, errNotImplemented
}
