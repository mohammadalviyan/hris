// Package employee is the employee module (HRIS-008).
package employee

import (
	"context"
	"net/http"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

// Handler implements the employee operations of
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

func (*Handler) ListEmployees(context.Context, httpapi.ListEmployeesRequestObject) (httpapi.ListEmployeesResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) CreateEmployee(context.Context, httpapi.CreateEmployeeRequestObject) (httpapi.CreateEmployeeResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) GetEmployee(context.Context, httpapi.GetEmployeeRequestObject) (httpapi.GetEmployeeResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) UpdateEmployee(context.Context, httpapi.UpdateEmployeeRequestObject) (httpapi.UpdateEmployeeResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) ListEmployeeBankAccounts(context.Context, httpapi.ListEmployeeBankAccountsRequestObject) (httpapi.ListEmployeeBankAccountsResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) CreateEmployeeBankAccount(context.Context, httpapi.CreateEmployeeBankAccountRequestObject) (httpapi.CreateEmployeeBankAccountResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) DeleteEmployeeBankAccount(context.Context, httpapi.DeleteEmployeeBankAccountRequestObject) (httpapi.DeleteEmployeeBankAccountResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) UpdateEmployeeBankAccount(context.Context, httpapi.UpdateEmployeeBankAccountRequestObject) (httpapi.UpdateEmployeeBankAccountResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) GetEmployeeBpjs(context.Context, httpapi.GetEmployeeBpjsRequestObject) (httpapi.GetEmployeeBpjsResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) SetEmployeeBpjs(context.Context, httpapi.SetEmployeeBpjsRequestObject) (httpapi.SetEmployeeBpjsResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) ListEmployeeContracts(context.Context, httpapi.ListEmployeeContractsRequestObject) (httpapi.ListEmployeeContractsResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) CreateEmployeeContract(context.Context, httpapi.CreateEmployeeContractRequestObject) (httpapi.CreateEmployeeContractResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) DownloadEmployeeContractDocument(context.Context, httpapi.DownloadEmployeeContractDocumentRequestObject) (httpapi.DownloadEmployeeContractDocumentResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) ListEmployeeDocuments(context.Context, httpapi.ListEmployeeDocumentsRequestObject) (httpapi.ListEmployeeDocumentsResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) CreateEmployeeDocument(context.Context, httpapi.CreateEmployeeDocumentRequestObject) (httpapi.CreateEmployeeDocumentResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) DeleteEmployeeDocument(context.Context, httpapi.DeleteEmployeeDocumentRequestObject) (httpapi.DeleteEmployeeDocumentResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) DownloadEmployeeDocument(context.Context, httpapi.DownloadEmployeeDocumentRequestObject) (httpapi.DownloadEmployeeDocumentResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) GetEmployeeFamily(context.Context, httpapi.GetEmployeeFamilyRequestObject) (httpapi.GetEmployeeFamilyResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) ReplaceEmployeeFamily(context.Context, httpapi.ReplaceEmployeeFamilyRequestObject) (httpapi.ReplaceEmployeeFamilyResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) ListEmployeeJobs(context.Context, httpapi.ListEmployeeJobsRequestObject) (httpapi.ListEmployeeJobsResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) CreateEmployeeJob(context.Context, httpapi.CreateEmployeeJobRequestObject) (httpapi.CreateEmployeeJobResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) RevealEmployee(context.Context, httpapi.RevealEmployeeRequestObject) (httpapi.RevealEmployeeResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) GetEmployeeSalary(context.Context, httpapi.GetEmployeeSalaryRequestObject) (httpapi.GetEmployeeSalaryResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) CreateEmployeeSalary(context.Context, httpapi.CreateEmployeeSalaryRequestObject) (httpapi.CreateEmployeeSalaryResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) GetEmployeeTaxProfile(context.Context, httpapi.GetEmployeeTaxProfileRequestObject) (httpapi.GetEmployeeTaxProfileResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) SetEmployeeTaxProfile(context.Context, httpapi.SetEmployeeTaxProfileRequestObject) (httpapi.SetEmployeeTaxProfileResponseObject, error) {
	return nil, errNotImplemented
}

func (*Handler) CreateEmployeeUpload(context.Context, httpapi.CreateEmployeeUploadRequestObject) (httpapi.CreateEmployeeUploadResponseObject, error) {
	return nil, errNotImplemented
}
