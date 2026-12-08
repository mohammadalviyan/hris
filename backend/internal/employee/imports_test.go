package employee

import (
	"bytes"
	"errors"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// importHeader is the header of most test files (template headers).
var importHeader = []string{
	"Nama lengkap", "NIK", "Email", "Tanggal masuk", "Entitas", "Cabang", "Pola kerja", "Status kerja",
	"Tanggal akhir kontrak", "Nomor karyawan", "Nomor karyawan atasan",
}

// importRow is one row of importHeader with sensible defaults.
type importRow struct {
	name, nik, email, join, entity, branch, pattern, ctype, end, number, manager string
}

func (r importRow) cells() []string {
	def := func(v, d string) string {
		if v == "" {
			return d
		}
		if v == "-" {
			return ""
		}
		return v
	}
	return []string{
		r.name, def(r.nik, randomNIK()), def(r.email, strings.ToLower(strings.ReplaceAll(r.name, " ", "."))+"."+uuid.NewString()[:6]+"@impor.id"),
		def(r.join, "02/01/2025"), def(r.entity, "PT Satu"), def(r.branch, "Tanpa wilayah"), def(r.pattern, "5"),
		def(r.ctype, "PKWTT"), r.end, r.number, r.manager,
	}
}

// csvFile builds a CSV with a UTF-8 BOM.
func buildCSV(sep string, header []string, rows ...[]string) []byte {
	var b bytes.Buffer
	b.Write(utf8BOM)
	b.WriteString(strings.Join(header, sep) + "\r\n")
	for _, r := range rows {
		b.WriteString(strings.Join(r, sep) + "\r\n")
	}
	return b.Bytes()
}

func rowsOf(rs ...importRow) [][]string {
	out := make([][]string, len(rs))
	for i, r := range rs {
		out[i] = r.cells()
	}
	return out
}

func (f *fixture) upload(c Caller, data []byte) httpapi.EmployeeImport {
	f.t.Helper()
	out, err := f.svc.CreateImport(f.ctx(), c, "karyawan.csv", data)
	if err != nil {
		f.t.Fatalf("create import: %v", err)
	}
	return out
}

func (f *fixture) importAdmin() Caller { return f.draftCaller([]rbac.Grantee{rbac.SuperAdmin}) }

func importRowAt(t *testing.T, imp httpapi.EmployeeImport, line int32) httpapi.EmployeeImportRow {
	t.Helper()
	for _, r := range imp.Rows {
		if r.Line == line {
			return r
		}
	}
	t.Fatalf("no row at line %d in %+v", line, imp.Rows)
	return httpapi.EmployeeImportRow{}
}

func wantCell(t *testing.T, r httpapi.EmployeeImportRow, field httpapi.EmployeeImportField, code string) {
	t.Helper()
	for _, e := range r.Errors {
		if e.Field == string(field) && e.Code == code {
			if e.Message == "" {
				t.Errorf("line %d %s/%s has no message", r.Line, field, code)
			}
			return
		}
	}
	t.Errorf("line %d: no %s error on %s in %+v", r.Line, code, field, r.Errors)
}

// commitAndWait commits and waits for the background run.
func (f *fixture) commitAndWait(c Caller, id uuid.UUID) httpapi.EmployeeImport {
	f.t.Helper()
	if _, _, err := f.svc.CommitImport(f.ctx(), c, id); err != nil {
		f.t.Fatalf("commit: %v", err)
	}
	f.svc.Wait()
	out, err := f.svc.GetImport(f.ctx(), c, id)
	if err != nil {
		f.t.Fatalf("get import: %v", err)
	}
	return out
}

func TestImportTemplate(t *testing.T) {
	f := newFixture(t)
	has := func(tpl httpapi.EmployeeImportTemplate, field httpapi.EmployeeImportField) bool {
		return slices.ContainsFunc(tpl.Columns, func(c httpapi.EmployeeImportTemplateColumn) bool { return c.Field == field })
	}
	hr := f.svc.ImportTemplate(f.hrAdmin())
	if has(hr, httpapi.EmployeeImportFieldBaseSalary) || has(hr, httpapi.EmployeeImportFieldBelowMinWageReason) {
		t.Error("HR admin template lists salary columns")
	}
	sa := f.svc.ImportTemplate(f.superAdmin())
	if !has(sa, httpapi.EmployeeImportFieldBaseSalary) {
		t.Error("super admin template misses base_salary")
	}
	if sa.MaxRows != 2000 || sa.MaxBytes != 2<<20 || len(sa.Columns) != len(importFields) {
		t.Errorf("template = %d rows, %d bytes, %d columns", sa.MaxRows, sa.MaxBytes, len(sa.Columns))
	}
	for _, c := range sa.Columns {
		if c.Header == "" || c.Format == "" || c.Example == "" {
			t.Errorf("column %s incomplete: %+v", c.Field, c)
		}
	}
}

func TestImportUploadValidatesRows(t *testing.T) {
	f := newFixture(t)
	sa := f.importAdmin()
	taken := f.newEmployee(person{name: "Sudah Ada"})
	dupNIK := randomNIK()
	nik := randomNIK()
	header := append(slices.Clone(importHeader), "NPWP", "Status PTKP", "Kode bank", "Nomor rekening", "Nama pemilik rekening")
	extra := func(r importRow, more ...string) []string { return append(r.cells(), more...) }
	none := []string{"", "", "", "", ""}
	data := buildCSV(";", header,
		extra(importRow{name: "Ani Valid", nik: nik, join: "2025-01-05", number: "IMP-1"},
			"01.234.567.8-901.000", "k/1", "14", "1234 5678 90", "Ani Valid"), // line 2
		extra(importRow{name: "Budi Excel", nik: "3.17401E+15"}, none...),        // 3
		extra(importRow{name: "Citra Kembar", nik: dupNIK}, none...),             // 4
		extra(importRow{name: "Dodi Kembar", nik: dupNIK}, none...),              // 5
		extra(importRow{name: "Eka Email", email: string(taken.Email)}, none...), // 6
		extra(importRow{name: "Fani Cabang", branch: "Tidak ada"}, none...),      // 7
		extra(importRow{name: "Gita Kontrak", ctype: "kontrak"}, none...),        // 8
		[]string{"", "", ""}, // 9: blank, skipped
		extra(importRow{name: "Hadi Tanggal", join: "31-31-2025", nik: "123"}, "123", "", "", "", "x"), // 10
	)
	imp := f.upload(sa, data)

	if imp.Status != httpapi.EmployeeImportStatusValidated || imp.Delimiter != ";" || len(imp.MissingFields) != 0 {
		t.Fatalf("import = %s delimiter %q missing %v", imp.Status, imp.Delimiter, imp.MissingFields)
	}
	if imp.Counts.Total != 8 || imp.Counts.Valid != 1 || imp.Counts.Invalid != 7 {
		t.Fatalf("counts = %+v", imp.Counts)
	}
	for _, c := range imp.Columns {
		if c.Field == nil {
			t.Errorf("column %q not auto-mapped", c.Header)
		}
	}
	ok := importRowAt(t, imp, 2)
	if ok.Status != httpapi.EmployeeImportRowStatusValid || len(ok.Errors) != 0 {
		t.Fatalf("line 2 = %s %+v", ok.Status, ok.Errors)
	}
	v := ok.Values
	if got := *v["nik"]; got == nik || !strings.Contains(got, "****") || !strings.HasSuffix(got, nik[12:]) {
		t.Errorf("nik value = %q, want masked", got)
	}
	if got := *v["npwp"]; strings.Contains(got, "234567") || !strings.Contains(got, "*") {
		t.Errorf("npwp value = %q, want masked", got)
	}
	if got := *v["bank_account_number"]; strings.Contains(got, "1234 5678") {
		t.Errorf("account value = %q, want masked", got)
	}
	if *v["full_name"] != "Ani Valid" || v["tanggal_akhir_kontrak"] != nil {
		t.Errorf("values = %+v", v)
	}
	if v["contract_end_date"] != nil {
		t.Errorf("empty cell = %v, want null", *v["contract_end_date"])
	}

	wantCell(t, importRowAt(t, imp, 3), httpapi.EmployeeImportFieldNik, importCodeNikMangled)
	wantCell(t, importRowAt(t, imp, 4), httpapi.EmployeeImportFieldNik, importCodeDuplicateInFile)
	wantCell(t, importRowAt(t, imp, 5), httpapi.EmployeeImportFieldNik, importCodeDuplicateInFile)
	wantCell(t, importRowAt(t, imp, 6), httpapi.EmployeeImportFieldEmail, httpapi.FieldCodeDuplicate)
	wantCell(t, importRowAt(t, imp, 7), httpapi.EmployeeImportFieldBranch, importCodeNotFound)
	wantCell(t, importRowAt(t, imp, 8), httpapi.EmployeeImportFieldContractEndDate, httpapi.FieldCodeRequired)
	last := importRowAt(t, imp, 10)
	wantCell(t, last, httpapi.EmployeeImportFieldJoinDate, httpapi.FieldCodeInvalidFormat)
	wantCell(t, last, httpapi.EmployeeImportFieldNik, importCodeNikMangled)
	wantCell(t, last, httpapi.EmployeeImportFieldNpwp, httpapi.FieldCodeInvalidFormat)
	wantCell(t, last, httpapi.EmployeeImportFieldPtkpStatus, httpapi.FieldCodeRequired)
	wantCell(t, last, httpapi.EmployeeImportFieldBankCode, httpapi.FieldCodeRequired)

	// Nothing sealed leaks into the stored errors or columns.
	f.tx(func(tx pgx.Tx) error {
		var errs, headers string
		if err := tx.QueryRow(f.ctx(), `SELECT string_agg(errors::text, ' ') FROM employee_import_rows WHERE import_id = $1`,
			imp.ID).Scan(&errs); err != nil {
			return err
		}
		if err := tx.QueryRow(f.ctx(), `SELECT headers::text FROM employee_imports WHERE id = $1`, imp.ID).Scan(&headers); err != nil {
			return err
		}
		if strings.Contains(errs, dupNIK) || strings.Contains(errs, nik) || strings.Contains(headers, nik) {
			t.Error("a NIK is stored in plaintext")
		}
		var cells []byte
		if err := tx.QueryRow(f.ctx(), `SELECT cells FROM employee_import_rows WHERE import_id = $1 AND line = 2`,
			imp.ID).Scan(&cells); err != nil {
			return err
		}
		if bytes.Contains(cells, []byte(nik)) || bytes.Contains(cells, []byte("Ani Valid")) {
			t.Error("row cells are stored in plaintext")
		}
		return nil
	})
}

func TestImportScopeAndSalary(t *testing.T) {
	f := newFixture(t)
	f.withMinWage()
	hr := f.draftCaller([]rbac.Grantee{rbac.HRAdmin}, entityScope(f.entity1))
	header := append(slices.Clone(importHeader), "Gaji pokok", "Alasan di bawah upah minimum")
	rows := [][]string{
		append(importRow{name: "Satu Dalam"}.cells(), "", ""),
		append(importRow{name: "Dua Luar", entity: "PT Dua", branch: "Cabang dua"}.cells(), "", ""),
	}
	imp := f.upload(hr, buildCSV(",", header, rows...))
	for _, c := range imp.Columns {
		if c.Header == "Gaji pokok" && c.Field != nil {
			t.Errorf("HR admin: salary column mapped to %s", *c.Field)
		}
	}
	if s := importRowAt(t, imp, 2).Status; s != httpapi.EmployeeImportRowStatusValid {
		t.Errorf("row in scope = %s %+v", s, importRowAt(t, imp, 2).Errors)
	}
	out := importRowAt(t, imp, 3)
	wantCell(t, out, httpapi.EmployeeImportFieldEntity, importCodeOutOfScope)
	wantCell(t, out, httpapi.EmployeeImportFieldBranch, importCodeOutOfScope)

	// Mapping the salary column by hand is refused up front.
	cols := make([]httpapi.EmployeeImportMappingColumn, len(imp.Columns))
	for i, c := range imp.Columns {
		cols[i] = httpapi.EmployeeImportMappingColumn{Index: c.Index, Field: c.Field}
	}
	cols[len(importHeader)].Field = ptr(httpapi.EmployeeImportFieldBaseSalary)
	_, err := f.svc.SetImportMapping(f.ctx(), hr, imp.ID, httpapi.EmployeeImportMapping{Columns: cols})
	wantField(t, err, "columns.11.field", httpapi.FieldCodeUnknownField)

	// Super Admin: salary below the minimum wage needs a reason.
	sa := f.importAdmin()
	gor := func(name, salary, reason string) []string {
		return append(importRow{name: name, branch: "Gorontalo"}.cells(), salary, reason)
	}
	imp = f.upload(sa, buildCSV(",", header,
		gor("Gaji Cukup", "Rp 3.500.000", ""),
		gor("Gaji Kurang", "1000000", ""),
		gor("Gaji Alasan", "1000000", "Paruh waktu"),
		gor("Gaji Rusak", "satu juta", ""),
	))
	if s := importRowAt(t, imp, 2); s.Status != httpapi.EmployeeImportRowStatusValid || s.Values["base_salary"] != nil {
		t.Errorf("enough salary = %s %+v, value %v", s.Status, s.Errors, s.Values["base_salary"])
	}
	wantCell(t, importRowAt(t, imp, 3), httpapi.EmployeeImportFieldBaseSalary, FieldCodeBelowMinWage)
	if s := importRowAt(t, imp, 4).Status; s != httpapi.EmployeeImportRowStatusValid {
		t.Errorf("salary with reason = %s", s)
	}
	wantCell(t, importRowAt(t, imp, 5), httpapi.EmployeeImportFieldBaseSalary, httpapi.FieldCodeInvalidFormat)

	done := f.commitAndWait(sa, imp.ID)
	if done.Counts.Created != 2 {
		t.Fatalf("created = %+v", done.Counts)
	}
	id := *importRowAt(t, done, 2).EmployeeID
	sal, err := f.svc.GetSalary(f.ctx(), f.superAdmin(), id)
	if err != nil || sal.Current == nil || sal.Current.BaseSalary != 3_500_000 {
		t.Fatalf("salary = %+v, %v", sal.Current, err)
	}
}

func TestImportIsPrivate(t *testing.T) {
	f := newFixture(t)
	owner := f.importAdmin()
	imp := f.upload(owner, buildCSV(",", importHeader, importRow{name: "Rahasia"}.cells()))
	for name, c := range map[string]Caller{
		"other super admin": f.importAdmin(),
		"HR admin":          f.draftCaller([]rbac.Grantee{rbac.HRAdmin}),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := f.svc.GetImport(f.ctx(), c, imp.ID)
			wantError(t, err, http.StatusNotFound)
			_, _, err = f.svc.CommitImport(f.ctx(), c, imp.ID)
			wantError(t, err, http.StatusNotFound)
			_, err = f.svc.SetImportMapping(f.ctx(), c, imp.ID, httpapi.EmployeeImportMapping{})
			wantError(t, err, http.StatusNotFound)
			wantError(t, f.svc.DeleteImport(f.ctx(), c, imp.ID), http.StatusNotFound)
		})
	}
	// Expired imports are gone for the owner too.
	f.tx(func(tx pgx.Tx) error { return nil })
	if err := platform.InTenantTx(f.ctx(), f.owner, f.ten.Session(uuid.Nil), pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, err := tx.Exec(f.ctx(), "UPDATE employee_imports SET expires_at = now() - interval '1 second' WHERE id = $1", imp.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	_, err := f.svc.GetImport(f.ctx(), owner, imp.ID)
	wantError(t, err, http.StatusNotFound)
}

func TestImportMapping(t *testing.T) {
	f := newFixture(t)
	sa := f.importAdmin()
	header := slices.Clone(importHeader)
	header[2] = "Surel"
	imp := f.upload(sa, buildCSV(",", header, importRow{name: "Peta"}.cells()))
	if imp.Status != httpapi.EmployeeImportStatusNeedsMapping || !slices.Equal(imp.MissingFields,
		[]httpapi.EmployeeImportField{httpapi.EmployeeImportFieldEmail}) {
		t.Fatalf("status %s missing %v", imp.Status, imp.MissingFields)
	}
	if imp.Rows[0].Status != httpapi.EmployeeImportRowStatusPending || imp.Counts.Pending != 1 {
		t.Fatalf("row = %s", imp.Rows[0].Status)
	}
	_, _, err := f.svc.CommitImport(f.ctx(), sa, imp.ID)
	wantError(t, err, http.StatusConflict)

	cols := make([]httpapi.EmployeeImportMappingColumn, len(imp.Columns))
	for i, c := range imp.Columns {
		cols[i] = httpapi.EmployeeImportMappingColumn{Index: c.Index, Field: c.Field}
	}
	bad := append(slices.Clone(cols), httpapi.EmployeeImportMappingColumn{Index: 99})
	_, err = f.svc.SetImportMapping(f.ctx(), sa, imp.ID, httpapi.EmployeeImportMapping{Columns: bad})
	wantField(t, err, "columns.11.index", httpapi.FieldCodeInvalid)
	dup := slices.Clone(cols)
	dup[2].Field = ptr(httpapi.EmployeeImportFieldFullName)
	_, err = f.svc.SetImportMapping(f.ctx(), sa, imp.ID, httpapi.EmployeeImportMapping{Columns: dup})
	wantField(t, err, "columns.2.field", httpapi.FieldCodeDuplicate)

	cols[2].Field = ptr(httpapi.EmployeeImportFieldEmail)
	imp, err = f.svc.SetImportMapping(f.ctx(), sa, imp.ID, httpapi.EmployeeImportMapping{Columns: cols})
	if err != nil {
		t.Fatal(err)
	}
	if imp.Status != httpapi.EmployeeImportStatusValidated || imp.Counts.Valid != 1 {
		t.Fatalf("after mapping: %s %+v %+v", imp.Status, imp.Counts, imp.Rows[0].Errors)
	}
}

func TestImportCommit(t *testing.T) {
	f := newFixture(t)
	sa := f.importAdmin()
	header := append(slices.Clone(importHeader), "NPWP", "Status PTKP", "Kode bank", "Nomor rekening", "Nama pemilik rekening")
	none := []string{"", "", "", "", ""}
	data := buildCSV(",", header,
		// The staff row comes first; its manager is the next row.
		append(importRow{name: "Staf Impor", manager: "MGR-1", ctype: "PKWT", end: "31/12/2025"}.cells(), none...),                       // 2
		append(importRow{name: "Atasan Impor", number: "MGR-1"}.cells(), "0012345678901000", "K/0", "014", "1234567890", "Atasan Impor"), // 3
		append(importRow{name: "Salah Baris", email: "bukan-email"}.cells(), none...),                                                    // 4
		append(importRow{name: "Bawahan Salah", manager: "TIDAK-ADA"}.cells(), none...),                                                  // 5
	)
	imp := f.upload(sa, data)
	if imp.Counts.Valid != 2 || imp.Counts.Invalid != 2 {
		t.Fatalf("counts = %+v %+v", imp.Counts, imp.Rows)
	}
	started, done, err := f.svc.CommitImport(f.ctx(), sa, imp.ID)
	if err != nil || done || started.Status != httpapi.EmployeeImportStatusCommitting {
		t.Fatalf("commit = %s done %v err %v", started.Status, done, err)
	}
	f.svc.Wait()
	out, err := f.svc.GetImport(f.ctx(), sa, imp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != httpapi.EmployeeImportStatusCommitted || out.CommittedAt == nil ||
		out.Counts.Created != 2 || out.Counts.Invalid != 2 || out.Counts.Failed != 0 {
		t.Fatalf("after commit: %s %+v", out.Status, out.Counts)
	}
	staff, boss := importRowAt(t, out, 2), importRowAt(t, out, 3)
	if staff.EmployeeID == nil || boss.EmployeeID == nil || importRowAt(t, out, 4).EmployeeID != nil {
		t.Fatal("created rows lack employee_id")
	}
	d, err := f.svc.GetEmployee(f.ctx(), f.superAdmin(), *staff.EmployeeID)
	if err != nil {
		t.Fatal(err)
	}
	if d.CurrentJob == nil || d.CurrentJob.Manager == nil || d.CurrentJob.Manager.ID != *boss.EmployeeID {
		t.Errorf("staff manager = %+v, want %s", d.CurrentJob, boss.EmployeeID)
	}
	if d.CurrentContract == nil || d.CurrentContract.Type != httpapi.ContractTypePkwt {
		t.Errorf("staff contract = %+v", d.CurrentContract)
	}
	accts, err := f.svc.ListBankAccounts(f.ctx(), f.superAdmin(), *boss.EmployeeID)
	if err != nil || len(accts) != 1 || accts[0].BankCode != "014" {
		t.Errorf("bank accounts = %+v, %v", accts, err)
	}
	tax, err := f.svc.GetTaxProfile(f.ctx(), f.superAdmin(), *boss.EmployeeID)
	if err != nil || tax.Current == nil || tax.Current.PtkpStatus != httpapi.PtkpStatusK0 || tax.Current.NpwpMasked == nil {
		t.Errorf("tax profile = %+v, %v", tax.Current, err)
	}
	if n := f.auditCount(ActionCreate, *staff.EmployeeID); n != 1 {
		t.Errorf("employee.create audits = %d", n)
	}
	if n := f.auditCount(ActionImportCommit, imp.ID); n != 1 {
		t.Errorf("import audits = %d", n)
	}
	if a := f.auditJSON(ActionImportCommit, imp.ID); !strings.Contains(a, `"created": 2`) || strings.Contains(a, "Staf Impor") {
		t.Errorf("import audit = %s", a)
	}

	// Idempotent: a second commit returns the same result and creates
	// nothing.
	again, done, err := f.svc.CommitImport(f.ctx(), sa, imp.ID)
	f.svc.Wait()
	if err != nil || !done || again.Counts != out.Counts {
		t.Fatalf("second commit: done %v counts %+v err %v", done, again.Counts, err)
	}
	if n := f.auditCount(ActionImportCommit, imp.ID); n != 1 {
		t.Errorf("import audits after second commit = %d", n)
	}
	_, err = f.svc.SetImportMapping(f.ctx(), sa, imp.ID, httpapi.EmployeeImportMapping{})
	wantError(t, err, http.StatusConflict)

	// Deleting the import keeps the employees.
	if err := f.svc.DeleteImport(f.ctx(), sa, imp.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.GetEmployee(f.ctx(), f.superAdmin(), *staff.EmployeeID); err != nil {
		t.Errorf("employee after import delete: %v", err)
	}
}

func TestImportRevalidatesAtCommit(t *testing.T) {
	f := newFixture(t)
	sa := f.importAdmin()
	nik := randomNIK()
	imp := f.upload(sa, buildCSV(",", importHeader,
		importRow{name: "Akan Bentrok", nik: nik}.cells(),
		importRow{name: "Tetap Aman"}.cells(),
	))
	if imp.Counts.Valid != 2 {
		t.Fatalf("counts = %+v", imp.Counts)
	}
	// Someone saves the same NIK between validation and commit.
	in := f.employeeInput(person{name: "Penyela"})
	in.Nik = nik
	if _, err := f.svc.CreateEmployee(f.ctx(), f.superAdmin(), in); err != nil {
		t.Fatal(err)
	}
	out := f.commitAndWait(sa, imp.ID)
	if out.Counts.Created != 1 || out.Counts.Failed != 1 {
		t.Fatalf("counts = %+v", out.Counts)
	}
	failed := importRowAt(t, out, 2)
	if failed.Status != httpapi.EmployeeImportRowStatusFailed {
		t.Fatalf("line 2 = %s", failed.Status)
	}
	wantCell(t, failed, httpapi.EmployeeImportFieldNik, httpapi.FieldCodeDuplicate)
}

// TestImportCommitResumes stops a commit run after one row, as if the API
// process died, and checks that a later commit call resumes it once the
// lease expired, without creating any employee twice.
func TestImportCommitResumes(t *testing.T) {
	f := newFixture(t)
	sa := f.importAdmin()
	rows := []importRow{{name: "Lanjut Satu"}, {name: "Lanjut Dua"}, {name: "Lanjut Tiga"}}
	imp := f.upload(sa, buildCSV(",", importHeader, rowsOf(rows...)...))

	f.svc.log = slog.New(slog.DiscardHandler)
	var calls atomic.Int32
	f.svc.beforeImportRow = func(int32) error {
		if calls.Add(1) > 1 {
			return errors.New("process died")
		}
		return nil
	}
	half := f.commitAndWait(sa, imp.ID)
	if half.Status != httpapi.EmployeeImportStatusCommitting || half.Counts.Created != 1 || half.Counts.Valid != 2 {
		t.Fatalf("after crash: %s %+v", half.Status, half.Counts)
	}
	f.svc.beforeImportRow = nil

	// The lease is still live: a commit call starts nothing.
	live, done, err := f.svc.CommitImport(f.ctx(), sa, imp.ID)
	f.svc.Wait()
	if err != nil || done || live.Status != httpapi.EmployeeImportStatusCommitting {
		t.Fatalf("commit with live lease: %s done %v err %v", live.Status, done, err)
	}
	if g, _ := f.svc.GetImport(f.ctx(), sa, imp.ID); g.Counts.Created != 1 {
		t.Fatalf("a run started under a live lease: %+v", g.Counts)
	}

	// The lease expires; two runs take over at once (a commit call and a
	// stray run) and still create each employee once.
	if err := platform.InTenantTx(f.ctx(), f.owner, f.ten.Session(uuid.Nil), pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, err := tx.Exec(f.ctx(), "UPDATE employee_imports SET commit_lease_until = now() - interval '1 second' WHERE id = $1", imp.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.svc.CommitImport(f.ctx(), sa, imp.ID); err != nil {
		t.Fatal(err)
	}
	f.svc.bg.Go(func() { f.svc.runImportCommit(f.ctx(), sa, imp.ID) })
	f.svc.Wait()
	out, err := f.svc.GetImport(f.ctx(), sa, imp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != httpapi.EmployeeImportStatusCommitted || out.Counts.Created != 3 {
		t.Fatalf("after resume: %s %+v", out.Status, out.Counts)
	}
	ids := map[uuid.UUID]bool{}
	for _, r := range out.Rows {
		ids[*r.EmployeeID] = true
	}
	var n int
	f.tx(func(tx pgx.Tx) error {
		return tx.QueryRow(f.ctx(), "SELECT count(*) FROM employees WHERE full_name LIKE 'Lanjut %'").Scan(&n)
	})
	if len(ids) != 3 || n != 3 {
		t.Errorf("employees = %d (distinct ids %d), want 3", n, len(ids))
	}
	if n := f.auditCount(ActionImportCommit, imp.ID); n != 1 {
		t.Errorf("import audits = %d", n)
	}
}

func TestImportFileErrors(t *testing.T) {
	f := newFixture(t)
	sa := f.importAdmin()
	many := make([][]string, importMaxRows+1)
	for i := range many {
		many[i] = []string{"x"}
	}
	for name, tc := range map[string]struct {
		data []byte
		code string
	}{
		"empty":            {[]byte(""), httpapi.FieldCodeRequired},
		"header only":      {buildCSV(",", importHeader), httpapi.FieldCodeRequired},
		"not utf-8":        {[]byte("Nama\n\xff\xfe\n"), httpapi.FieldCodeInvalidFormat},
		"too many rows":    {buildCSV(",", []string{"Nama"}, many...), httpapi.FieldCodeTooLarge},
		"too large":        {bytes.Repeat([]byte("a"), importMaxBytes+1), httpapi.FieldCodeTooLarge},
		"duplicate header": {buildCSV(",", []string{"Nama", "nama"}, []string{"a", "b"}), httpapi.FieldCodeInvalidFormat},
		"extra cells":      {buildCSV(",", []string{"Nama"}, []string{"a", "b"}), httpapi.FieldCodeInvalidFormat},
		"broken quote":     {[]byte("Nama,NIK\n\"a,b\n"), httpapi.FieldCodeInvalidFormat},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := f.svc.CreateImport(f.ctx(), sa, "x.csv", tc.data)
			wantField(t, err, "file", tc.code)
		})
	}

	// Excel's sep= line and short rows are fine.
	imp := f.upload(sa, []byte("sep=;\r\nNama lengkap;NIK\r\nAni\r\n"))
	if imp.Delimiter != ";" || imp.Rows[0].Line != 3 {
		t.Errorf("sep line: delimiter %q line %d", imp.Delimiter, imp.Rows[0].Line)
	}

	// At most five active imports per user.
	c := f.importAdmin()
	var last httpapi.EmployeeImport
	for range maxActiveImports {
		last = f.upload(c, buildCSV(",", []string{"Nama"}, []string{"a"}))
	}
	_, err := f.svc.CreateImport(f.ctx(), c, "x.csv", buildCSV(",", []string{"Nama"}, []string{"a"}))
	wantError(t, err, http.StatusConflict)
	if err := f.svc.DeleteImport(f.ctx(), c, last.ID); err != nil {
		t.Fatal(err)
	}
	f.upload(c, buildCSV(",", []string{"Nama"}, []string{"a"}))
}

func TestImportParsers(t *testing.T) {
	for in, want := range map[string]int64{
		"12500000": 12_500_000, "12.500.000": 12_500_000, "12,500,000": 12_500_000, "Rp 12.500.000": 12_500_000,
		"Rp12500000": 12_500_000, "12500000,00": 12_500_000,
	} {
		if got, ok := parseRupiah(in); !ok || got != want {
			t.Errorf("parseRupiah(%q) = %d, %v", in, got, ok)
		}
	}
	for _, in := range []string{"12,5", "1.5 juta", "-100", "12.50.000"} {
		if _, ok := parseRupiah(in); ok {
			t.Errorf("parseRupiah(%q) accepted", in)
		}
	}
	for in, want := range map[string]string{"2025-01-31": "2025-01-31", "31/01/2025": "2025-01-31", "1/2/2025": "2025-02-01", "05-01-2025": "2025-01-05"} {
		d, ok := parseImportDate(in)
		if !ok || d.Format("2006-01-02") != want {
			t.Errorf("parseImportDate(%q) = %v, %v", in, d, ok)
		}
	}
	if _, ok := parseImportDate("2025/31/01"); ok {
		t.Error("parseImportDate accepted 2025/31/01")
	}
	if detectDelimiter(`"a;b",c,d`) != ',' || detectDelimiter("a;b;c") != ';' {
		t.Error("detectDelimiter")
	}
}

func TestImportHTTP(t *testing.T) {
	f := newFixture(t)
	sa := f.importAdmin()
	post := func(c Caller, data []byte) response {
		t.Helper()
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		fw, err := mw.CreateFormFile("file", "data karyawan.csv")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write(data)
		_ = mw.Close()
		req := httptest.NewRequestWithContext(f.ctx(), http.MethodPost, "/api/v1/employees/imports", &b)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		f.router(c).ServeHTTP(rec, req)
		return response{status: rec.Code, header: rec.Header(), body: rec.Body.String()}
	}
	res := post(sa, buildCSV(";", importHeader, importRow{name: "Lewat HTTP"}.cells()))
	if res.status != http.StatusCreated || res.header.Get("Cache-Control") != "no-store" ||
		!strings.Contains(res.body, `"file_name":"data karyawan.csv"`) || !strings.Contains(res.body, `"status":"validated"`) {
		t.Fatalf("upload: %d %s", res.status, res.body)
	}
	if res := post(sa, bytes.Repeat([]byte("a"), importMaxBytes+128<<10)); res.status != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized body: %d %s", res.status, res.body)
	}
	if res := post(sa, bytes.Repeat([]byte("a"), importMaxBytes+10)); res.status != http.StatusUnprocessableEntity ||
		!strings.Contains(res.body, `"too_large"`) {
		t.Errorf("file over 2 MiB: %d %s", res.status, res.body)
	}
	if res := post(f.payrollAdmin(), []byte("a")); res.status != http.StatusForbidden {
		t.Errorf("payroll admin upload: %d", res.status)
	}
	if res := f.do(f.hrAdmin(), http.MethodGet, "/api/v1/employees/imports/template", nil); res.status != http.StatusOK ||
		strings.Contains(res.body, "base_salary") {
		t.Errorf("template for HR: %d %s", res.status, res.body)
	}
	var id string
	if i := strings.Index(res.body, `"id":"`); i >= 0 {
		id = res.body[i+6 : i+42]
	}
	commit := f.do(sa, http.MethodPost, "/api/v1/employees/imports/"+id+"/commit", nil)
	f.svc.Wait()
	if commit.status != http.StatusAccepted {
		t.Fatalf("commit: %d %s", commit.status, commit.body)
	}
	if again := f.do(sa, http.MethodPost, "/api/v1/employees/imports/"+id+"/commit", nil); again.status != http.StatusOK ||
		!strings.Contains(again.body, `"status":"committed"`) {
		t.Errorf("second commit: %d %s", again.status, again.body)
	}
	if del := f.do(sa, http.MethodDelete, "/api/v1/employees/imports/"+id, nil); del.status != http.StatusNoContent {
		t.Errorf("delete: %d", del.status)
	}
}
