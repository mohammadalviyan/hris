package employee

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/employee/employeedb"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// Contract warnings of docs/06-modules.md: a PKWT (or probation) ending in
// 30 days or less, and PKWT adding up to more than 5 years (PP 35/2021).
const (
	contractEndingSoonDays = 30
	pkwtMaxYears           = 5
)

// contractInput is a contract to validate and insert.
type contractInput struct {
	Type              string
	StartDate         time.Time
	EndDate           *time.Time
	ExtensionOfID     *uuid.UUID
	DocumentObjectKey *string
}

func (in contractInput) validate(prefix string) []httpapi.FieldError {
	var errs []httpapi.FieldError
	if in.Type == string(httpapi.ContractTypePkwtt) {
		if in.EndDate != nil {
			errs = append(errs, fieldError(prefix+"end_date", httpapi.FieldCodeInvalid, "Kontrak PKWTT tidak punya tanggal berakhir."))
		}
		return errs
	}
	if in.EndDate == nil {
		errs = append(errs, fieldError(prefix+"end_date", httpapi.FieldCodeRequired, "Wajib diisi untuk PKWT dan probation."))
	} else if in.EndDate.Before(in.StartDate) {
		errs = append(errs, fieldError(prefix+"end_date", httpapi.FieldCodeInvalid, "Tanggal berakhir tidak boleh sebelum tanggal mulai."))
	}
	return errs
}

func (s *Service) insertContract(ctx context.Context, t *txn, c Caller, employeeID uuid.UUID, in contractInput) (uuid.UUID, error) {
	id, err := t.q.InsertContract(ctx, employeedb.InsertContractParams{
		TenantID: c.Tenant.ID, EmployeeID: employeeID, Type: in.Type, StartDate: in.StartDate, EndDate: in.EndDate,
		ExtensionOfID: in.ExtensionOfID, DocumentObjectKey: in.DocumentObjectKey, CreatedBy: c.createdBy(),
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("employee: insert contract: %w", err)
	}
	return id, nil
}

func contractOut(ct employeedb.ListContractsRow, today time.Time) httpapi.EmployeeContract {
	out := httpapi.EmployeeContract{
		ID: ct.ID, Type: httpapi.ContractType(ct.Type), StartDate: apiDate(ct.StartDate), EndDate: apiDatePtr(ct.EndDate),
		ExtensionOfID: ct.ExtensionOfID, HasDocument: ct.DocumentObjectKey != nil, IsCurrent: ct.IsCurrent,
		CreatedAt: ct.CreatedAt,
	}
	if ct.EndDate != nil && !ct.EndDate.Before(today) {
		n := int32(daysBetween(today, *ct.EndDate)) //nolint:gosec // G115: days fit
		out.DaysRemaining = &n
	}
	return out
}

// contractWarnings derives the contract warnings from all contracts of an
// employee (newest start first, as ListContracts returns them).
func contractWarnings(contracts []employeedb.ListContractsRow, today time.Time) []httpapi.EmployeeWarning {
	out := []httpapi.EmployeeWarning{}
	var current *employeedb.ListContractsRow
	followed := false
	for i := range contracts {
		ct := &contracts[i]
		if ct.IsCurrent {
			current = ct
		}
	}
	if current != nil {
		for _, ct := range contracts {
			if ct.StartDate.After(current.StartDate) {
				followed = true // an extension or a new contract is already in place
			}
		}
	}
	if current != nil && !followed && current.Type != string(httpapi.ContractTypePkwtt) && current.EndDate != nil {
		days := daysBetween(today, *current.EndDate)
		if days >= 0 && days <= contractEndingSoonDays {
			label := "Kontrak PKWT"
			if current.Type == string(httpapi.ContractTypeProbation) {
				label = "Masa percobaan"
			}
			n := int32(days) //nolint:gosec // G115: at most 30
			id := current.ID
			out = append(out, httpapi.EmployeeWarning{
				Code: httpapi.EmployeeWarningCodeContractEndingSoon, ContractID: &id, DaysRemaining: &n,
				Message: fmt.Sprintf("%s berakhir %s (%s).", label, formatDate(*current.EndDate), daysLabel(days)),
			})
		}
	}
	if total := pkwtTotal(contracts); total > pkwtMaxDays(contracts) {
		out = append(out, httpapi.EmployeeWarning{
			Code: httpapi.EmployeeWarningCodePkwtTotalExceeded,
			Message: fmt.Sprintf("Total PKWT %s, melebihi batas %d tahun termasuk perpanjangan (PP 35/2021).",
				durationLabel(total), pkwtMaxYears),
		})
	}
	return out
}

func daysLabel(days int) string {
	if days == 0 {
		return "hari ini"
	}
	return fmt.Sprintf("%d hari lagi", days)
}

// pkwtTotal is the number of days covered by PKWT contracts, overlaps
// counted once, both ends inclusive.
func pkwtTotal(contracts []employeedb.ListContractsRow) int {
	type span struct{ from, to time.Time }
	var spans []span
	for _, ct := range contracts {
		if ct.Type == string(httpapi.ContractTypePkwt) && ct.EndDate != nil {
			spans = append(spans, span{ct.StartDate, *ct.EndDate})
		}
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].from.Before(spans[j].from) })
	total := 0
	var cur *span
	for i := range spans {
		sp := spans[i]
		switch {
		case cur == nil:
			cur = &sp
		case !sp.from.After(cur.to.AddDate(0, 0, 1)):
			if sp.to.After(cur.to) {
				cur.to = sp.to
			}
		default:
			total += daysBetween(cur.from, cur.to) + 1
			cur = &sp
		}
	}
	if cur != nil {
		total += daysBetween(cur.from, cur.to) + 1
	}
	return total
}

// pkwtMaxDays is 5 calendar years from the first PKWT start.
func pkwtMaxDays(contracts []employeedb.ListContractsRow) int {
	var first *time.Time
	for _, ct := range contracts {
		if ct.Type == string(httpapi.ContractTypePkwt) && (first == nil || ct.StartDate.Before(*first)) {
			d := ct.StartDate
			first = &d
		}
	}
	if first == nil {
		return 0
	}
	return daysBetween(*first, first.AddDate(pkwtMaxYears, 0, 0))
}

func durationLabel(days int) string {
	years, rest := days/365, days%365
	months := rest / 30
	switch {
	case years > 0 && months > 0:
		return fmt.Sprintf("%d tahun %d bulan", years, months)
	case years > 0:
		return fmt.Sprintf("%d tahun", years)
	default:
		return fmt.Sprintf("%d bulan", months)
	}
}

// ListContracts returns all contracts, newest first, with the warnings.
func (s *Service) ListContracts(ctx context.Context, c Caller, id uuid.UUID) (httpapi.EmployeeContractList, error) {
	out := httpapi.EmployeeContractList{Items: []httpapi.EmployeeContract{}, Warnings: []httpapi.EmployeeWarning{}}
	err := s.inTx(ctx, c, func(t *txn) error {
		pl, err := s.reach(ctx, t, c, rbac.EmployeesView, id)
		if err != nil {
			return err
		}
		contracts, err := t.q.ListContracts(ctx, id)
		if err != nil {
			return fmt.Errorf("employee: contracts: %w", err)
		}
		for _, ct := range contracts {
			out.Items = append(out.Items, contractOut(ct, t.today))
		}
		if pl.Status == string(httpapi.EmployeeStatusActive) {
			out.Warnings = contractWarnings(contracts, t.today)
		}
		return nil
	})
	return out, err
}

type contractSnapshot struct {
	Type          string     `json:"type"`
	StartDate     string     `json:"start_date"`
	EndDate       *string    `json:"end_date,omitempty"`
	ExtensionOfID *uuid.UUID `json:"extension_of_id,omitempty"`
	HasDocument   bool       `json:"has_document"`
}

// CreateContract adds a contract or an extension. It is saved even when
// PKWT passes 5 years; the result carries the warning.
func (s *Service) CreateContract(ctx context.Context, c Caller, id uuid.UUID, body httpapi.EmployeeContractCreate) (httpapi.EmployeeContractResult, error) {
	out := httpapi.EmployeeContractResult{Warnings: []httpapi.EmployeeWarning{}}
	in := contractInput{
		Type: string(body.Type), StartDate: day(body.StartDate), EndDate: dayPtr(body.EndDate),
		ExtensionOfID: body.ExtensionOfID, DocumentObjectKey: body.DocumentObjectKey,
	}
	err := s.inTx(ctx, c, func(t *txn) error {
		pl, err := s.reach(ctx, t, c, rbac.EmployeesManage, id)
		if err != nil {
			return err
		}
		errs := in.validate("")
		if in.StartDate.Before(pl.JoinDate) {
			errs = append(errs, fieldError("start_date", httpapi.FieldCodeInvalid,
				"Kontrak tidak boleh mulai sebelum tanggal masuk ("+formatDate(pl.JoinDate)+")."))
		}
		if in.ExtensionOfID != nil {
			prev, err := t.q.GetContract(ctx, employeedb.GetContractParams{ID: *in.ExtensionOfID, EmployeeID: id})
			switch {
			case isNoRows(err):
				errs = append(errs, fieldError("extension_of_id", httpapi.FieldCodeInvalid, "Kontrak yang diperpanjang tidak ditemukan."))
			case err != nil:
				return fmt.Errorf("employee: extended contract: %w", err)
			case prev.Type == string(httpapi.ContractTypePkwtt):
				errs = append(errs, fieldError("extension_of_id", httpapi.FieldCodeInvalid, "Kontrak PKWTT tidak diperpanjang."))
			case !in.StartDate.After(prev.StartDate):
				errs = append(errs, fieldError("start_date", httpapi.FieldCodeInvalid,
					"Perpanjangan harus mulai setelah kontrak yang diperpanjang ("+formatDate(prev.StartDate)+")."))
			}
		}
		if in.DocumentObjectKey != nil {
			if _, ferr, err := s.claimUpload(ctx, t, id, httpapi.UploadPurposeContract, *in.DocumentObjectKey, "document_object_key"); err != nil {
				return err
			} else if ferr != nil {
				errs = append(errs, *ferr)
			}
		}
		if len(errs) > 0 {
			return invalid(errs...)
		}
		contractID, err := s.insertContract(ctx, t, c, id, in)
		if err != nil {
			return err
		}
		var end *string
		if in.EndDate != nil {
			end = strPtr(in.EndDate.Format(time.DateOnly))
		}
		if err := writeAudit(ctx, t, c, id, audit.Entry{
			Action: ActionContractCreate, EntityType: auditEntityContract, EntityID: contractID,
			After: contractSnapshot{
				Type: in.Type, StartDate: in.StartDate.Format(time.DateOnly), EndDate: end,
				ExtensionOfID: in.ExtensionOfID, HasDocument: in.DocumentObjectKey != nil,
			},
		}); err != nil {
			return err
		}
		contracts, err := t.q.ListContracts(ctx, id)
		if err != nil {
			return fmt.Errorf("employee: contracts: %w", err)
		}
		for _, ct := range contracts {
			if ct.ID == contractID {
				out.Contract = contractOut(ct, t.today)
			}
		}
		if pl.Status == string(httpapi.EmployeeStatusActive) {
			out.Warnings = contractWarnings(contracts, t.today)
		}
		return nil
	})
	return out, err
}

// DownloadContractDocument signs a download URL for the contract document,
// a personal document (employees.documents.view), and audits it.
func (s *Service) DownloadContractDocument(ctx context.Context, c Caller, id, contractID uuid.UUID) (httpapi.DownloadTicket, error) {
	var out httpapi.DownloadTicket
	err := s.inTx(ctx, c, func(t *txn) error {
		if _, err := s.reach(ctx, t, c, rbac.EmployeeDocumentsView, id); err != nil {
			return err
		}
		ct, err := t.q.GetContract(ctx, employeedb.GetContractParams{ID: contractID, EmployeeID: id})
		if isNoRows(err) || (err == nil && ct.DocumentObjectKey == nil) {
			return httpapi.NewNotFoundError("Dokumen kontrak tidak ditemukan.")
		}
		if err != nil {
			return fmt.Errorf("employee: contract: %w", err)
		}
		if s.store == nil {
			return errNoStorage
		}
		name := fmt.Sprintf("Kontrak %s %s%s", strings.ToUpper(ct.Type), ct.StartDate.Format(time.DateOnly), path.Ext(*ct.DocumentObjectKey))
		u, exp, err := s.store.PresignGet(*ct.DocumentObjectKey, name, downloadTTL)
		if err != nil {
			return fmt.Errorf("employee: presign contract: %w", err)
		}
		out = httpapi.DownloadTicket{URL: u, ExpiresAt: exp}
		return writeAudit(ctx, t, c, id, audit.Entry{
			Action: ActionContractDownload, EntityType: auditEntityContract, EntityID: contractID,
			After: map[string]any{"employee_id": id},
		})
	})
	return out, err
}
