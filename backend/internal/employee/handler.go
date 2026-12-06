package employee

import (
	"context"
	"errors"
	"net/http"

	"github.com/mohammadalviyan/hris/backend/internal/auth"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

// Handler serves the employee operations of the strict server. Embed it in
// the type passed to httpapi.NewStrictHandlerWithOptions.
type Handler struct {
	svc *Service
}

// NewHandler returns the employee handlers for svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

var errNoCaller = errors.New("employee: handler reached without a tenant or subject")

// callerFrom collects what the /api/ chain put in the context: the tenant,
// the subject (every operation here needs a permission) and the client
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
	return Caller{Tenant: t, Subject: sub, IP: auth.RequestMetaFrom(ctx).IP}, nil
}

func noStore() *string {
	v := "no-store"
	return &v
}

func (h *Handler) ListEmployees(ctx context.Context, req httpapi.ListEmployeesRequestObject) (httpapi.ListEmployeesResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.ListEmployees(ctx, c, req.Params)
	if err != nil {
		return nil, err
	}
	return httpapi.ListEmployees200JSONResponse(out), nil
}

func (h *Handler) CreateEmployee(ctx context.Context, req httpapi.CreateEmployeeRequestObject) (httpapi.CreateEmployeeResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.CreateEmployee(ctx, c, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateEmployee201JSONResponse(out), nil
}

func (h *Handler) GetEmployee(ctx context.Context, req httpapi.GetEmployeeRequestObject) (httpapi.GetEmployeeResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.GetEmployee(ctx, c, req.ID)
	if err != nil {
		return nil, err
	}
	return httpapi.GetEmployee200JSONResponse(out), nil
}

func (h *Handler) UpdateEmployee(ctx context.Context, req httpapi.UpdateEmployeeRequestObject) (httpapi.UpdateEmployeeResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.UpdateEmployee(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.UpdateEmployee200JSONResponse(out), nil
}

func (h *Handler) RevealEmployee(ctx context.Context, req httpapi.RevealEmployeeRequestObject) (httpapi.RevealEmployeeResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.Reveal(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.RevealEmployee200JSONResponse{
		Body: out, Headers: httpapi.RevealEmployee200ResponseHeaders{CacheControl: noStore()},
	}, nil
}

func (h *Handler) ListEmployeeJobs(ctx context.Context, req httpapi.ListEmployeeJobsRequestObject) (httpapi.ListEmployeeJobsResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.svc.ListJobs(ctx, c, req.ID)
	if err != nil {
		return nil, err
	}
	return httpapi.ListEmployeeJobs200JSONResponse{Items: items}, nil
}

func (h *Handler) CreateEmployeeJob(ctx context.Context, req httpapi.CreateEmployeeJobRequestObject) (httpapi.CreateEmployeeJobResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.CreateJob(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateEmployeeJob201JSONResponse(out), nil
}

func (h *Handler) ListEmployeeContracts(ctx context.Context, req httpapi.ListEmployeeContractsRequestObject) (httpapi.ListEmployeeContractsResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.ListContracts(ctx, c, req.ID)
	if err != nil {
		return nil, err
	}
	return httpapi.ListEmployeeContracts200JSONResponse(out), nil
}

func (h *Handler) CreateEmployeeContract(ctx context.Context, req httpapi.CreateEmployeeContractRequestObject) (httpapi.CreateEmployeeContractResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.CreateContract(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateEmployeeContract201JSONResponse(out), nil
}

func (h *Handler) DownloadEmployeeContractDocument(ctx context.Context, req httpapi.DownloadEmployeeContractDocumentRequestObject) (httpapi.DownloadEmployeeContractDocumentResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.DownloadContractDocument(ctx, c, req.ID, req.ContractID)
	if err != nil {
		return nil, err
	}
	return httpapi.DownloadEmployeeContractDocument200JSONResponse{
		Body: out, Headers: httpapi.DownloadEmployeeContractDocument200ResponseHeaders{CacheControl: noStore()},
	}, nil
}

func (h *Handler) GetEmployeeFamily(ctx context.Context, req httpapi.GetEmployeeFamilyRequestObject) (httpapi.GetEmployeeFamilyResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.svc.GetFamily(ctx, c, req.ID)
	if err != nil {
		return nil, err
	}
	return httpapi.GetEmployeeFamily200JSONResponse{Items: items}, nil
}

func (h *Handler) ReplaceEmployeeFamily(ctx context.Context, req httpapi.ReplaceEmployeeFamilyRequestObject) (httpapi.ReplaceEmployeeFamilyResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.svc.ReplaceFamily(ctx, c, req.ID, req.Body.Items)
	if err != nil {
		return nil, err
	}
	return httpapi.ReplaceEmployeeFamily200JSONResponse{Items: items}, nil
}

func (h *Handler) GetEmployeeTaxProfile(ctx context.Context, req httpapi.GetEmployeeTaxProfileRequestObject) (httpapi.GetEmployeeTaxProfileResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.GetTaxProfile(ctx, c, req.ID)
	if err != nil {
		return nil, err
	}
	return httpapi.GetEmployeeTaxProfile200JSONResponse(out), nil
}

func (h *Handler) SetEmployeeTaxProfile(ctx context.Context, req httpapi.SetEmployeeTaxProfileRequestObject) (httpapi.SetEmployeeTaxProfileResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.SetTaxProfile(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.SetEmployeeTaxProfile200JSONResponse(out), nil
}

func (h *Handler) GetEmployeeBpjs(ctx context.Context, req httpapi.GetEmployeeBpjsRequestObject) (httpapi.GetEmployeeBpjsResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.GetBpjs(ctx, c, req.ID)
	if err != nil {
		return nil, err
	}
	return httpapi.GetEmployeeBpjs200JSONResponse(out), nil
}

func (h *Handler) SetEmployeeBpjs(ctx context.Context, req httpapi.SetEmployeeBpjsRequestObject) (httpapi.SetEmployeeBpjsResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.SetBpjs(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.SetEmployeeBpjs200JSONResponse(out), nil
}

func (h *Handler) ListEmployeeBankAccounts(ctx context.Context, req httpapi.ListEmployeeBankAccountsRequestObject) (httpapi.ListEmployeeBankAccountsResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.svc.ListBankAccounts(ctx, c, req.ID)
	if err != nil {
		return nil, err
	}
	return httpapi.ListEmployeeBankAccounts200JSONResponse{Items: items}, nil
}

func (h *Handler) CreateEmployeeBankAccount(ctx context.Context, req httpapi.CreateEmployeeBankAccountRequestObject) (httpapi.CreateEmployeeBankAccountResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.CreateBankAccount(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateEmployeeBankAccount201JSONResponse(out), nil
}

func (h *Handler) UpdateEmployeeBankAccount(ctx context.Context, req httpapi.UpdateEmployeeBankAccountRequestObject) (httpapi.UpdateEmployeeBankAccountResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.UpdateBankAccount(ctx, c, req.ID, req.AccountID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.UpdateEmployeeBankAccount200JSONResponse(out), nil
}

func (h *Handler) DeleteEmployeeBankAccount(ctx context.Context, req httpapi.DeleteEmployeeBankAccountRequestObject) (httpapi.DeleteEmployeeBankAccountResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteBankAccount(ctx, c, req.ID, req.AccountID); err != nil {
		return nil, err
	}
	return httpapi.DeleteEmployeeBankAccount204Response{}, nil
}

func (h *Handler) CreateEmployeeUpload(ctx context.Context, req httpapi.CreateEmployeeUploadRequestObject) (httpapi.CreateEmployeeUploadResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.CreateUpload(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateEmployeeUpload201JSONResponse(out), nil
}

func (h *Handler) ListEmployeeDocuments(ctx context.Context, req httpapi.ListEmployeeDocumentsRequestObject) (httpapi.ListEmployeeDocumentsResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	items, err := h.svc.ListDocuments(ctx, c, req.ID)
	if err != nil {
		return nil, err
	}
	return httpapi.ListEmployeeDocuments200JSONResponse{Items: items}, nil
}

func (h *Handler) CreateEmployeeDocument(ctx context.Context, req httpapi.CreateEmployeeDocumentRequestObject) (httpapi.CreateEmployeeDocumentResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.CreateDocument(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateEmployeeDocument201JSONResponse(out), nil
}

func (h *Handler) DeleteEmployeeDocument(ctx context.Context, req httpapi.DeleteEmployeeDocumentRequestObject) (httpapi.DeleteEmployeeDocumentResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteDocument(ctx, c, req.ID, req.DocumentID); err != nil {
		return nil, err
	}
	return httpapi.DeleteEmployeeDocument204Response{}, nil
}

func (h *Handler) DownloadEmployeeDocument(ctx context.Context, req httpapi.DownloadEmployeeDocumentRequestObject) (httpapi.DownloadEmployeeDocumentResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.DownloadDocument(ctx, c, req.ID, req.DocumentID)
	if err != nil {
		return nil, err
	}
	return httpapi.DownloadEmployeeDocument200JSONResponse{
		Body: out, Headers: httpapi.DownloadEmployeeDocument200ResponseHeaders{CacheControl: noStore()},
	}, nil
}

func (h *Handler) GetEmployeeSalary(ctx context.Context, req httpapi.GetEmployeeSalaryRequestObject) (httpapi.GetEmployeeSalaryResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.GetSalary(ctx, c, req.ID)
	if err != nil {
		return nil, err
	}
	return httpapi.GetEmployeeSalary200JSONResponse(out), nil
}

func (h *Handler) CreateEmployeeSalary(ctx context.Context, req httpapi.CreateEmployeeSalaryRequestObject) (httpapi.CreateEmployeeSalaryResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.CreateSalary(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateEmployeeSalary201JSONResponse(out), nil
}

// errNotImplemented answers operations whose contract exists but whose
// implementation has not landed yet.
var errNotImplemented = &httpapi.Error{
	Status: http.StatusNotImplemented,
	Type:   httpapi.ProblemTypeInternal,
	Title:  "Belum tersedia",
	Detail: "Fitur ini belum tersedia.",
}

func (h *Handler) ListEmployeeHistory(context.Context, httpapi.ListEmployeeHistoryRequestObject) (httpapi.ListEmployeeHistoryResponseObject, error) {
	return nil, errNotImplemented
}
