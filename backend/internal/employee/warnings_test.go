package employee

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

// withMinWage gives minWageRegion an amount in rule_min_wages for the
// test (a platform table, written through the owner role).
func (f *fixture) withMinWage() {
	f.t.Helper()
	ctx := f.ctx()
	if _, err := f.owner.Exec(ctx, `INSERT INTO rule_min_wages (region_code, amount, effective_from)
		VALUES ($1, $2, $3) ON CONFLICT (region_code, effective_from) DO UPDATE SET amount = excluded.amount`,
		minWageRegion, minWageAmount, minWageEffective); err != nil {
		f.t.Fatalf("seed rule_min_wages: %v", err)
	}
	f.t.Cleanup(func() {
		_, _ = f.owner.Exec(ctx, "DELETE FROM rule_min_wages WHERE region_code = $1 AND effective_from = $2",
			minWageRegion, minWageEffective)
	})
}

func TestContractWarnings(t *testing.T) {
	f := newFixture(t)
	sa := f.superAdmin()
	start := today().AddDate(0, -2, 0)
	end := today().AddDate(0, 0, 10)
	e := f.newEmployee(person{name: "Lina", join: start.Format("2006-01-02"), contract: httpapi.EmployeeInitialContract{
		Type: httpapi.ContractTypePkwt, StartDate: dateOf(start), EndDate: ptr(dateOf(end)),
	}})
	w := hasWarning(e.Warnings, httpapi.EmployeeWarningCodeContractEndingSoon)
	if w == nil || w.DaysRemaining == nil || *w.DaysRemaining != 10 || w.ContractID == nil || !strings.Contains(w.Message, "10 hari") {
		t.Fatalf("ending soon warning = %+v in %+v", w, e.Warnings)
	}
	if e.CurrentContract == nil || e.CurrentContract.DaysRemaining == nil || *e.CurrentContract.DaysRemaining != 10 {
		t.Errorf("current contract = %+v", e.CurrentContract)
	}

	// An extension in place clears the warning.
	res, err := f.svc.CreateContract(f.ctx(), sa, e.ID, httpapi.EmployeeContractCreate{
		Type: httpapi.ContractTypePkwt, StartDate: dateOf(end.AddDate(0, 0, 1)), EndDate: ptr(dateOf(end.AddDate(1, 0, 0))),
		ExtensionOfID: w.ContractID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if hasWarning(res.Warnings, httpapi.EmployeeWarningCodeContractEndingSoon) != nil {
		t.Errorf("warning after extension: %+v", res.Warnings)
	}
	if f.auditCount(ActionContractCreate, res.Contract.ID) != 1 {
		t.Error("contract create not audited")
	}

	_, err = f.svc.CreateContract(f.ctx(), sa, e.ID, httpapi.EmployeeContractCreate{
		Type: httpapi.ContractTypePkwtt, StartDate: dateOf(today()), EndDate: ptr(dateOf(end)),
	})
	wantField(t, err, "end_date", httpapi.FieldCodeInvalid)

	// PKWT adding up to more than 5 years warns but saves.
	long := f.newEmployee(person{name: "Made", join: "2019-01-02", contract: httpapi.EmployeeInitialContract{
		Type: httpapi.ContractTypePkwt, StartDate: date("2019-01-02"), EndDate: ptr(date("2021-12-31")),
	}})
	res, err = f.svc.CreateContract(f.ctx(), sa, long.ID, httpapi.EmployeeContractCreate{
		Type: httpapi.ContractTypePkwt, StartDate: date("2022-01-01"), EndDate: ptr(date("2024-12-31")),
	})
	if err != nil {
		t.Fatal(err)
	}
	if w := hasWarning(res.Warnings, httpapi.EmployeeWarningCodePkwtTotalExceeded); w == nil || !strings.Contains(w.Message, "5 tahun") {
		t.Errorf("pkwt total warning missing: %+v", res.Warnings)
	}
	list, err := f.svc.ListContracts(f.ctx(), sa, long.ID)
	if err != nil || len(list.Items) != 2 || hasWarning(list.Warnings, httpapi.EmployeeWarningCodePkwtTotalExceeded) == nil {
		t.Errorf("contracts = %+v, %v", list, err)
	}
	// Exactly 5 years is within the limit.
	ok := f.newEmployee(person{name: "Nina", join: "2020-01-01", contract: httpapi.EmployeeInitialContract{
		Type: httpapi.ContractTypePkwt, StartDate: date("2020-01-01"), EndDate: ptr(date("2024-12-31")),
	}})
	if hasWarning(ok.Warnings, httpapi.EmployeeWarningCodePkwtTotalExceeded) != nil {
		t.Errorf("warning at exactly 5 years: %+v", ok.Warnings)
	}
}

func TestMinWage(t *testing.T) {
	f := newFixture(t)
	f.withMinWage()
	sa := f.superAdmin()
	e := f.newEmployee(person{name: "Oki", branch: f.branch1, entity: f.entity1})

	_, err := f.svc.CreateSalary(f.ctx(), sa, e.ID, httpapi.SalaryAssignmentCreate{EffectiveFrom: date("2024-01-02"), BaseSalary: 2_500_000})
	wantField(t, err, "below_min_wage_reason", FieldCodeBelowMinWage)
	he := asError(t, err, http.StatusUnprocessableEntity)
	check, ok := he.Extensions["min_wage"].(httpapi.MinWageCheck)
	if !ok || check.Status != httpapi.MinWageCheckStatusBelow || check.Amount == nil || *check.Amount != minWageAmount {
		t.Errorf("min_wage extension = %+v", he.Extensions)
	}

	res, err := f.svc.CreateSalary(f.ctx(), sa, e.ID, httpapi.SalaryAssignmentCreate{
		EffectiveFrom: date("2024-01-02"), BaseSalary: 2_500_000, BelowMinWageReason: ptr("Magang paruh waktu"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if hasWarning(res.Warnings, httpapi.EmployeeWarningCodeBelowMinWage) == nil || res.Assignment.BelowMinWageReason == nil ||
		res.MinWage.Status != httpapi.MinWageCheckStatusBelow {
		t.Errorf("below with reason = %+v", res)
	}
	if !strings.Contains(f.auditJSON(ActionSalaryCreate, res.Assignment.ID), `"below_min_wage": true`) {
		t.Errorf("salary audit = %s", f.auditJSON(ActionSalaryCreate, res.Assignment.ID))
	}

	res, err = f.svc.CreateSalary(f.ctx(), sa, e.ID, httpapi.SalaryAssignmentCreate{
		EffectiveFrom: date("2025-01-01"), BaseSalary: 3_500_000, BelowMinWageReason: ptr("tidak perlu"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) != 0 || res.MinWage.Status != httpapi.MinWageCheckStatusOk || res.Assignment.BelowMinWageReason != nil {
		t.Errorf("above minimum = %+v", res)
	}
	sal, _ := f.svc.GetSalary(f.ctx(), sa, e.ID)
	if sal.MinWage.Status != httpapi.MinWageCheckStatusOk || sal.MinWage.RegionName == nil {
		t.Errorf("salary min wage = %+v", sal.MinWage)
	}

	// No amount for the region (open question #23): skipped, with why.
	n := f.newEmployee(person{name: "Putu", branch: f.branchNoAmount, entity: f.entity1})
	res, err = f.svc.CreateSalary(f.ctx(), sa, n.ID, httpapi.SalaryAssignmentCreate{EffectiveFrom: date("2024-01-02"), BaseSalary: 1_000_000})
	if err != nil {
		t.Fatal(err)
	}
	if w := hasWarning(res.Warnings, httpapi.EmployeeWarningCodeMinWageUnavailable); w == nil || res.MinWage.Status != httpapi.MinWageCheckStatusUnavailable ||
		!strings.Contains(w.Message, "belum tersedia") {
		t.Errorf("no amount = %+v", res)
	}
	// Branch without a region.
	r := f.newEmployee(person{name: "Rudi"})
	res, err = f.svc.CreateSalary(f.ctx(), sa, r.ID, httpapi.SalaryAssignmentCreate{EffectiveFrom: date("2024-01-02"), BaseSalary: 1_000_000})
	if err != nil || res.MinWage.Status != httpapi.MinWageCheckStatusNoRegion || hasWarning(res.Warnings, httpapi.EmployeeWarningCodeMinWageUnavailable) == nil {
		t.Errorf("no region = %+v, %v", res, err)
	}
}

func TestUploadsAndDocuments(t *testing.T) {
	f := newFixture(t)
	e := f.newEmployee(person{name: "Sinta"})
	hr := f.hrAdmin()

	ticket, err := f.svc.CreateUpload(f.ctx(), hr, e.ID, httpapi.UploadRequest{
		Purpose: httpapi.UploadPurposeDocument, FileName: "KTP Sinta.pdf",
		ContentType: httpapi.UploadRequestContentTypeApplicationPdf, SizeBytes: 2048,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ticket.Method != httpapi.UploadTicketMethodPUT || !strings.HasPrefix(ticket.ObjectKey, "tenants/"+f.ten.ID.String()+"/employees/"+e.ID.String()+"/document/") {
		t.Errorf("ticket = %+v", ticket)
	}
	create := httpapi.EmployeeDocumentCreate{ObjectKey: ticket.ObjectKey, Type: httpapi.DocumentTypeKtp}
	_, err = f.svc.CreateDocument(f.ctx(), hr, e.ID, create)
	wantField(t, err, "object_key", httpapi.FieldCodeInvalid) // not uploaded yet
	f.store.put(ticket.ObjectKey, 999)
	_, err = f.svc.CreateDocument(f.ctx(), hr, e.ID, create)
	wantField(t, err, "object_key", httpapi.FieldCodeInvalid) // wrong size
	f.store.put(ticket.ObjectKey, 2048)
	doc, err := f.svc.CreateDocument(f.ctx(), hr, e.ID, create)
	if err != nil {
		t.Fatal(err)
	}
	if doc.FileName != "KTP Sinta.pdf" || doc.SizeBytes != 2048 {
		t.Errorf("document = %+v", doc)
	}
	_, err = f.svc.CreateDocument(f.ctx(), hr, e.ID, create)
	wantField(t, err, "object_key", httpapi.FieldCodeInvalid) // used once
	other := f.newEmployee(person{name: "Tono"})
	_, err = f.svc.CreateDocument(f.ctx(), hr, other.ID, create)
	wantField(t, err, "object_key", httpapi.FieldCodeInvalid) // another employee's key

	dl, err := f.svc.DownloadDocument(f.ctx(), hr, e.ID, doc.ID)
	if err != nil || !strings.Contains(dl.URL, ticket.ObjectKey) {
		t.Errorf("download = %+v, %v", dl, err)
	}
	if f.auditCount(ActionDocumentDownload, doc.ID) != 1 || f.auditCount(ActionDocumentCreate, doc.ID) != 1 {
		t.Error("document create or download not audited")
	}
	// Payroll Admin and Atasan never see personal documents.
	_, err = f.svc.ListDocuments(f.ctx(), f.payrollAdmin(), e.ID)
	wantError(t, err, http.StatusNotFound)
	if err := f.svc.DeleteDocument(f.ctx(), hr, e.ID, doc.ID); err != nil {
		t.Fatal(err)
	}
	docs, _ := f.svc.ListDocuments(f.ctx(), hr, e.ID)
	if len(docs) != 0 {
		t.Errorf("documents after delete = %+v", docs)
	}

	// Photo: images only, then attached by PATCH.
	_, err = f.svc.CreateUpload(f.ctx(), hr, e.ID, httpapi.UploadRequest{
		Purpose: httpapi.UploadPurposePhoto, FileName: "foto.pdf", ContentType: httpapi.UploadRequestContentTypeApplicationPdf, SizeBytes: 10,
	})
	wantField(t, err, "content_type", httpapi.FieldCodeInvalid)
	photo, err := f.svc.CreateUpload(f.ctx(), hr, e.ID, httpapi.UploadRequest{
		Purpose: httpapi.UploadPurposePhoto, FileName: "foto.jpg", ContentType: httpapi.UploadRequestContentTypeImageJpeg, SizeBytes: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.store.put(photo.ObjectKey, 10)
	upd, err := f.svc.UpdateEmployee(f.ctx(), hr, e.ID, httpapi.EmployeeUpdate{PhotoObjectKey: nullableOf(photo.ObjectKey)})
	if err != nil || upd.PhotoURL == nil {
		t.Errorf("photo = %v, %v", upd.PhotoURL, err)
	}

	// Contract document, downloaded through the contract.
	cdoc, err := f.svc.CreateUpload(f.ctx(), hr, e.ID, httpapi.UploadRequest{
		Purpose: httpapi.UploadPurposeContract, FileName: "kontrak.pdf", ContentType: httpapi.UploadRequestContentTypeApplicationPdf, SizeBytes: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.store.put(cdoc.ObjectKey, 100)
	res, err := f.svc.CreateContract(f.ctx(), hr, e.ID, httpapi.EmployeeContractCreate{
		Type: httpapi.ContractTypePkwtt, StartDate: date("2025-01-01"), DocumentObjectKey: &cdoc.ObjectKey,
	})
	if err != nil || !res.Contract.HasDocument {
		t.Fatalf("contract with document = %+v, %v", res.Contract, err)
	}
	if _, err := f.svc.DownloadContractDocument(f.ctx(), hr, e.ID, res.Contract.ID); err != nil {
		t.Fatal(err)
	}
	if f.auditCount(ActionContractDownload, res.Contract.ID) != 1 {
		t.Error("contract download not audited")
	}

	// Without object storage file operations answer 503.
	bare := NewService(f.app, f.keys)
	_, err = bare.CreateUpload(f.ctx(), hr, e.ID, httpapi.UploadRequest{
		Purpose: httpapi.UploadPurposeDocument, FileName: "a.pdf", ContentType: httpapi.UploadRequestContentTypeApplicationPdf, SizeBytes: 1,
	})
	wantError(t, err, http.StatusServiceUnavailable)
}

// stubFace answers FaceMissing from a set of employees without a face.
type stubFace struct {
	missing  map[uuid.UUID]bool
	branchOf map[uuid.UUID]*uuid.UUID
}

func (s *stubFace) FaceMissing(_ context.Context, _ pgx.Tx, employeeID uuid.UUID, branchID *uuid.UUID) (bool, error) {
	s.branchOf[employeeID] = branchID
	return s.missing[employeeID], nil
}

// TestFaceNotEnrolledWarning: the K02 header warns about an active
// employee without a face template, from a yes/no of the attendance module.
func TestFaceNotEnrolledWarning(t *testing.T) {
	f := newFixture(t)
	sa := f.superAdmin()
	e := f.newEmployee(person{name: "Wati"})
	face := &stubFace{missing: map[uuid.UUID]bool{e.ID: true}, branchOf: map[uuid.UUID]*uuid.UUID{}}
	f.svc.face = face

	got, err := f.svc.GetEmployee(f.ctx(), sa, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	w := hasWarning(got.Warnings, httpapi.EmployeeWarningCodeFaceNotEnrolled)
	if w == nil || w.Message != "Karyawan belum bisa clock-in dengan verifikasi wajah." {
		t.Fatalf("warnings = %+v, want face_not_enrolled", got.Warnings)
	}
	if b := face.branchOf[e.ID]; got.CurrentJob == nil || b == nil || *b != got.CurrentJob.Branch.ID {
		t.Errorf("asked with branch %v, want the current job's branch", b)
	}

	face.missing[e.ID] = false
	got, err = f.svc.GetEmployee(f.ctx(), sa, e.ID)
	if err != nil || hasWarning(got.Warnings, httpapi.EmployeeWarningCodeFaceNotEnrolled) != nil {
		t.Errorf("enrolled employee warnings = %+v, %v", got.Warnings, err)
	}
}
