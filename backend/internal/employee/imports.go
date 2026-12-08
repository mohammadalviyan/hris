package employee

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/employee/employeedb"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
)

// K04 CSV import (HRIS-012). An upload is parsed at once; only its rows
// are kept, each sealed with fieldcrypt, for 24 hours. The import is
// private to its owner (queries filter owner_user_id = app_user_id()):
// another user's import is 404, Super Admin included.
//
// Commit runs in the background of the API process under a lease
// (employee_imports.commit_lease_until), renewed while it works. A commit
// call that finds the lease expired (the process died) starts a new run.
// Each row is created in its own transaction that also marks the row
// created, and runs lock the row first, so no employee is created twice.
// TODO(HRIS-012): move the run to a River job once the worker runs River.
const (
	ActionImportCommit = "employee_import.commit"
	auditEntityImport  = "employee_import"

	// maxActiveImports is the number of imports one user may have that
	// are neither committed nor expired.
	maxActiveImports   = 5
	defaultImportLease = 2 * time.Minute
)

var errImportNotFound = httpapi.NewNotFoundError("Impor tidak ditemukan.")

// importCellsField is the fieldcrypt field of a row: the import and the
// line are part of it, so sealed cells copied elsewhere fail to open.
func importCellsField(id uuid.UUID, line int32) string {
	return fmt.Sprintf("employee_import_rows.cells:%s:%d", id, line)
}

// ImportTemplate returns the template columns for the caller.
func (s *Service) ImportTemplate(c Caller) httpapi.EmployeeImportTemplate { return importTemplate(c) }

// CreateImport parses an upload, stores its rows sealed and validates them
// when the guessed mapping covers every required field.
func (s *Service) CreateImport(ctx context.Context, c Caller, fileName string, data []byte) (httpapi.EmployeeImport, error) {
	var out httpapi.EmployeeImport
	file, err := parseImportCSV(data)
	if err != nil {
		return out, err
	}
	mapping := guessMapping(c, file.headers)
	headersJSON, err := json.Marshal(file.headers)
	if err != nil {
		return out, fmt.Errorf("employee: encode headers: %w", err)
	}
	mappingJSON, err := json.Marshal(mapping)
	if err != nil {
		return out, fmt.Errorf("employee: encode mapping: %w", err)
	}
	id := uuid.New()
	err = s.inTx(ctx, c, func(t *txn) error {
		if err := t.q.DeleteExpiredImports(ctx); err != nil {
			return fmt.Errorf("employee: delete expired imports: %w", err)
		}
		if err := t.q.LockImportOwner(ctx); err != nil {
			return fmt.Errorf("employee: lock imports: %w", err)
		}
		n, err := t.q.CountActiveImports(ctx)
		if err != nil {
			return fmt.Errorf("employee: count imports: %w", err)
		}
		if n >= maxActiveImports {
			return httpapi.NewConflictError(fmt.Sprintf(
				"Anda sudah punya %d impor yang belum selesai. Selesaikan atau hapus salah satunya dulu.", maxActiveImports))
		}
		if _, err := t.q.InsertImport(ctx, employeedb.InsertImportParams{
			ID: id, TenantID: c.Tenant.ID, FileName: cleanFileName(fileName), Delimiter: string(file.delimiter),
			Headers: headersJSON, Mapping: mappingJSON,
		}); err != nil {
			return fmt.Errorf("employee: insert import: %w", err)
		}
		rows := make([]stagedRow, len(file.rows))
		params := employeedb.InsertImportRowsParams{TenantID: c.Tenant.ID, ImportID: id}
		for i, r := range file.rows {
			line := int32(r.line) //nolint:gosec // G115: at most a few thousand lines (2 MiB, 2,000 rows)
			plain, err := json.Marshal(r.cells)
			if err != nil {
				return fmt.Errorf("employee: encode row: %w", err)
			}
			sealed, err := t.cipher.Seal(importCellsField(id, line), plain)
			if err != nil {
				return fmt.Errorf("employee: seal row: %w", err)
			}
			params.Lines = append(params.Lines, line)
			params.Cells = append(params.Cells, sealed)
			rows[i] = stagedRow{line: line, cells: r.cells}
		}
		if err := t.q.InsertImportRows(ctx, params); err != nil {
			return fmt.Errorf("employee: insert import rows: %w", err)
		}
		if err := s.applyMapping(ctx, t, c, id, mappingJSON, mapping, rows); err != nil {
			return err
		}
		out, err = s.loadImport(ctx, t, id)
		return err
	})
	return out, err
}

// cleanFileName keeps the base name of an upload, at most 255 characters.
func cleanFileName(name string) string {
	name = strings.TrimSpace(path.Base(strings.ReplaceAll(name, `\`, "/")))
	if name == "" || name == "." || name == "/" {
		return "impor.csv"
	}
	for utf8.RuneCountInString(name) > 255 {
		_, size := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-size]
	}
	return name
}

// applyMapping stores mapping and validates every row when it covers the
// required fields (status validated); otherwise the rows go back to
// pending (status needs_mapping).
func (s *Service) applyMapping(ctx context.Context, t *txn, c Caller, id uuid.UUID, mappingJSON []byte,
	mapping []*httpapi.EmployeeImportField, rows []stagedRow,
) error {
	status := string(httpapi.EmployeeImportStatusValidated)
	params := employeedb.SetImportRowResultsParams{ImportID: id}
	if len(missingFields(mapping)) > 0 {
		status = string(httpapi.EmployeeImportStatusNeedsMapping)
		for _, r := range rows {
			params.Lines = append(params.Lines, r.line)
			params.Statuses = append(params.Statuses, rowPending)
			params.Errors = append(params.Errors, []byte("[]"))
		}
	} else {
		checks, err := s.validateImportRows(ctx, t, c, mapping, rows)
		if err != nil {
			return err
		}
		for _, ch := range checks {
			errs, err := json.Marshal(nonNilErrors(ch.errs))
			if err != nil {
				return fmt.Errorf("employee: encode row errors: %w", err)
			}
			params.Lines = append(params.Lines, ch.line)
			params.Statuses = append(params.Statuses, ch.status())
			params.Errors = append(params.Errors, errs)
		}
	}
	if err := t.q.SetImportRowResults(ctx, params); err != nil {
		return fmt.Errorf("employee: save row results: %w", err)
	}
	if err := t.q.SetImportMapping(ctx, employeedb.SetImportMappingParams{ID: id, Mapping: mappingJSON, Status: status}); err != nil {
		return fmt.Errorf("employee: save mapping: %w", err)
	}
	return nil
}

func nonNilErrors(errs []httpapi.FieldError) []httpapi.FieldError {
	if errs == nil {
		return []httpapi.FieldError{}
	}
	return errs
}

// GetImport returns one of the caller's imports with all its rows.
func (s *Service) GetImport(ctx context.Context, c Caller, id uuid.UUID) (httpapi.EmployeeImport, error) {
	var out httpapi.EmployeeImport
	err := s.inTx(ctx, c, func(t *txn) error {
		var err error
		out, err = s.loadImport(ctx, t, id)
		return err
	})
	return out, err
}

// SetImportMapping replaces the column mapping and validates again.
func (s *Service) SetImportMapping(ctx context.Context, c Caller, id uuid.UUID, in httpapi.EmployeeImportMapping) (httpapi.EmployeeImport, error) {
	var out httpapi.EmployeeImport
	err := s.inTx(ctx, c, func(t *txn) error {
		imp, err := t.q.GetImportForUpdate(ctx, id)
		if isNoRows(err) {
			return errImportNotFound
		}
		if err != nil {
			return fmt.Errorf("employee: get import: %w", err)
		}
		switch httpapi.EmployeeImportStatus(imp.Status) {
		case httpapi.EmployeeImportStatusNeedsMapping, httpapi.EmployeeImportStatusValidated:
		default:
			return httpapi.NewConflictError("Impor ini sudah di-commit; pemetaan kolom tidak bisa diubah lagi.")
		}
		var headers []string
		if err := json.Unmarshal(imp.Headers, &headers); err != nil {
			return fmt.Errorf("employee: decode headers: %w", err)
		}
		mapping, err := mappingFrom(c, in, len(headers))
		if err != nil {
			return err
		}
		mappingJSON, err := json.Marshal(mapping)
		if err != nil {
			return fmt.Errorf("employee: encode mapping: %w", err)
		}
		rows, err := t.q.ListImportRows(ctx, id)
		if err != nil {
			return fmt.Errorf("employee: import rows: %w", err)
		}
		staged, err := openImportRows(t, id, rows)
		if err != nil {
			return err
		}
		if err := s.applyMapping(ctx, t, c, id, mappingJSON, mapping, staged); err != nil {
			return err
		}
		out, err = s.loadImport(ctx, t, id)
		return err
	})
	return out, err
}

// mappingFrom checks a mapping body against n columns.
func mappingFrom(c Caller, in httpapi.EmployeeImportMapping, n int) ([]*httpapi.EmployeeImportField, error) {
	out := make([]*httpapi.EmployeeImportField, n)
	var errs []httpapi.FieldError
	seenIdx := map[int32]bool{}
	seenField := map[httpapi.EmployeeImportField]bool{}
	for i, col := range in.Columns {
		prefix := fmt.Sprintf("columns.%d.", i)
		if col.Index < 0 || int(col.Index) >= n {
			errs = append(errs, fieldError(prefix+"index", httpapi.FieldCodeInvalid, fmt.Sprintf("File hanya punya %d kolom.", n)))
			continue
		}
		if seenIdx[col.Index] {
			errs = append(errs, fieldError(prefix+"index", httpapi.FieldCodeInvalid, "Kolom ini dipetakan dua kali."))
			continue
		}
		seenIdx[col.Index] = true
		if col.Field == nil {
			continue
		}
		f := *col.Field
		switch {
		case !importFieldAllowed(c, f):
			errs = append(errs, fieldError(prefix+"field", httpapi.FieldCodeUnknownField,
				"Gaji hanya diisi oleh Super Admin atau Payroll Admin."))
		case seenField[f]:
			errs = append(errs, fieldError(prefix+"field", httpapi.FieldCodeDuplicate, "Field ini sudah dipetakan ke kolom lain."))
		default:
			seenField[f] = true
			out[col.Index] = &f
		}
	}
	if len(errs) > 0 {
		return nil, invalid(errs...)
	}
	return out, nil
}

// DeleteImport discards one of the caller's imports and its rows.
func (s *Service) DeleteImport(ctx context.Context, c Caller, id uuid.UUID) error {
	return s.inTx(ctx, c, func(t *txn) error {
		imp, err := t.q.GetImportForUpdate(ctx, id)
		if isNoRows(err) {
			return errImportNotFound
		}
		if err != nil {
			return fmt.Errorf("employee: get import: %w", err)
		}
		if imp.Status == string(httpapi.EmployeeImportStatusCommitting) {
			return httpapi.NewConflictError("Impor sedang di-commit. Tunggu sampai selesai.")
		}
		if err := t.q.DeleteImport(ctx, id); err != nil {
			return fmt.Errorf("employee: delete import: %w", err)
		}
		return nil
	})
}

// CommitImport starts (or resumes) the background commit of one of the
// caller's imports. done is true when the import was already committed
// (200); otherwise the commit is running (202).
func (s *Service) CommitImport(ctx context.Context, c Caller, id uuid.UUID) (out httpapi.EmployeeImport, done bool, err error) {
	start := false
	err = s.inTx(ctx, c, func(t *txn) error {
		imp, err := t.q.GetImportForUpdate(ctx, id)
		if isNoRows(err) {
			return errImportNotFound
		}
		if err != nil {
			return fmt.Errorf("employee: get import: %w", err)
		}
		now := s.now()
		switch httpapi.EmployeeImportStatus(imp.Status) {
		case httpapi.EmployeeImportStatusNeedsMapping:
			return httpapi.NewConflictError("Petakan semua kolom wajib sebelum menyimpan.")
		case httpapi.EmployeeImportStatusCommitted:
			done = true
		case httpapi.EmployeeImportStatusCommitting:
			start = imp.CommitLeaseUntil == nil || !imp.CommitLeaseUntil.After(now)
		case httpapi.EmployeeImportStatusValidated:
			rows, err := t.q.ListImportRows(ctx, id)
			if err != nil {
				return fmt.Errorf("employee: import rows: %w", err)
			}
			valid := false
			for _, r := range rows {
				valid = valid || r.Status == rowValid
			}
			if !valid {
				return httpapi.NewConflictError("Tidak ada baris valid untuk disimpan.")
			}
			start = true
		}
		if start {
			lease := now.Add(s.importLease)
			if err := t.q.StartImportCommit(ctx, employeedb.StartImportCommitParams{ID: id, LeaseUntil: &lease}); err != nil {
				return fmt.Errorf("employee: start commit: %w", err)
			}
		}
		out, err = s.loadImport(ctx, t, id)
		return err
	})
	if err != nil || !start {
		return out, done, err
	}
	// The run outlives the request; it keeps the request's values (tenant,
	// logger) but not its cancellation.
	bg := context.WithoutCancel(ctx)
	s.bg.Go(func() { s.runImportCommit(bg, c, id) })
	return out, false, nil
}

// Wait blocks until background import commits started by this service
// have stopped (graceful shutdown, tests).
func (s *Service) Wait() { s.bg.Wait() }

// runImportCommit re-validates the valid rows, creates an employee per row
// (managers in the file first) and marks the import committed. It stops
// early, leaving the lease to expire, when the database fails.
func (s *Service) runImportCommit(ctx context.Context, c Caller, id uuid.UUID) {
	log := s.log.With("import_id", id.String(), "tenant_id", c.Tenant.ID.String())
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go s.renewImportLease(ctx, cancel, c, id)

	records, err := s.prepareImportCommit(ctx, c, id)
	if err != nil {
		log.Error("import commit: prepare", "error", err)
		return
	}
	for _, rec := range commitOrder(records) {
		if ctx.Err() != nil {
			log.Error("import commit: lease lost")
			return
		}
		if s.beforeImportRow != nil {
			if err := s.beforeImportRow(rec.line); err != nil {
				log.Error("import commit: stopped", "error", err)
				return
			}
		}
		if err := s.commitImportRow(ctx, c, id, rec); err != nil {
			log.Error("import commit: row", "line", rec.line, "error", err)
			return
		}
	}
	if err := s.finishImportCommit(ctx, c, id); err != nil {
		log.Error("import commit: finish", "error", err)
	}
}

// renewImportLease extends the lease until ctx ends; when the import is no
// longer committing it cancels the run.
func (s *Service) renewImportLease(ctx context.Context, cancel context.CancelFunc, c Caller, id uuid.UUID) {
	tick := time.NewTicker(s.importLease / 3)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		lease := s.now().Add(s.importLease)
		var n int64
		err := s.inTx(ctx, c, func(t *txn) error {
			var err error
			n, err = t.q.RenewImportLease(ctx, employeedb.RenewImportLeaseParams{ID: id, LeaseUntil: &lease})
			return err
		})
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			s.log.Error("import commit: renew lease", "import_id", id.String(), "error", err)
			continue
		}
		if n == 0 {
			cancel()
			return
		}
	}
}

// prepareImportCommit re-validates the rows still valid: rows that no
// longer pass become failed with their errors; the rest are returned.
func (s *Service) prepareImportCommit(ctx context.Context, c Caller, id uuid.UUID) ([]importRecord, error) {
	var out []importRecord
	err := s.inTx(ctx, c, func(t *txn) error {
		imp, err := t.q.GetImport(ctx, id)
		if err != nil {
			return fmt.Errorf("employee: get import: %w", err)
		}
		if imp.Status != string(httpapi.EmployeeImportStatusCommitting) {
			return nil
		}
		var mapping []*httpapi.EmployeeImportField
		if err := json.Unmarshal(imp.Mapping, &mapping); err != nil {
			return fmt.Errorf("employee: decode mapping: %w", err)
		}
		rows, err := t.q.ListImportRows(ctx, id)
		if err != nil {
			return fmt.Errorf("employee: import rows: %w", err)
		}
		var valid []employeedb.EmployeeImportRow
		for _, r := range rows {
			if r.Status == rowValid {
				valid = append(valid, r)
			}
		}
		staged, err := openImportRows(t, id, valid)
		if err != nil {
			return err
		}
		checks, err := s.validateImportRows(ctx, t, c, mapping, staged)
		if err != nil {
			return err
		}
		for _, ch := range checks {
			if len(ch.errs) == 0 {
				out = append(out, ch.record)
				continue
			}
			errs, err := json.Marshal(ch.errs)
			if err != nil {
				return fmt.Errorf("employee: encode row errors: %w", err)
			}
			if err := t.q.MarkImportRowFailed(ctx, employeedb.MarkImportRowFailedParams{
				ImportID: id, Line: ch.line, Errors: errs,
			}); err != nil {
				return fmt.Errorf("employee: mark row failed: %w", err)
			}
		}
		return nil
	})
	return out, err
}

// rowFailure rolls back a row's transaction and carries its cell errors.
type rowFailure struct{ errs []httpapi.FieldError }

func (e *rowFailure) Error() string { return "employee: import row failed validation" }

// Field names of the shared create path mapped to import fields.
var (
	importCreateFields = map[string]httpapi.EmployeeImportField{
		"job.entity_id":           httpapi.EmployeeImportFieldEntity,
		"job.branch_id":           httpapi.EmployeeImportFieldBranch,
		"job.department_id":       httpapi.EmployeeImportFieldDepartment,
		"job.position_id":         httpapi.EmployeeImportFieldPosition,
		"job.grade_id":            httpapi.EmployeeImportFieldGrade,
		"job.manager_employee_id": httpapi.EmployeeImportFieldManagerEmployeeNumber,
		"job.work_pattern":        httpapi.EmployeeImportFieldWorkPattern,
		"contract.type":           httpapi.EmployeeImportFieldContractType,
		"contract.start_date":     httpapi.EmployeeImportFieldContractStartDate,
		"contract.end_date":       httpapi.EmployeeImportFieldContractEndDate,
	}
	importTaxFields = map[string]httpapi.EmployeeImportField{
		"npwp": httpapi.EmployeeImportFieldNpwp, "effective_from": httpapi.EmployeeImportFieldPtkpStatus,
		"ptkp_status": httpapi.EmployeeImportFieldPtkpStatus,
	}
	importBankFields = map[string]httpapi.EmployeeImportField{
		"bank_code":      httpapi.EmployeeImportFieldBankCode,
		"account_number": httpapi.EmployeeImportFieldBankAccountNumber,
		"account_name":   httpapi.EmployeeImportFieldBankAccountName,
	}
	importSalaryFields = map[string]httpapi.EmployeeImportField{
		"base_salary": httpapi.EmployeeImportFieldBaseSalary, "effective_from": httpapi.EmployeeImportFieldBaseSalary,
		"below_min_wage_reason": httpapi.EmployeeImportFieldBaseSalary,
	}
)

// asRowFailure turns a validation error of the shared path into a
// rowFailure with import field names; other errors pass through.
func asRowFailure(err error, names map[string]httpapi.EmployeeImportField) error {
	var he *httpapi.Error
	if !errors.As(err, &he) || len(he.Fields) == 0 {
		return err
	}
	out := make([]httpapi.FieldError, 0, len(he.Fields))
	for _, f := range he.Fields {
		name, ok := names[f.Field]
		switch {
		case ok:
			f.Field = string(name)
		case importFieldByKey[httpapi.EmployeeImportField(f.Field)].key != "":
		default:
			f.Field = importRowField
		}
		out = append(out, f)
	}
	return &rowFailure{errs: out}
}

// commitImportRow creates the employee of one row in its own transaction,
// marking the row created in the same transaction. A row that is no
// longer valid (created by an earlier run) is skipped.
func (s *Service) commitImportRow(ctx context.Context, c Caller, id uuid.UUID, rec importRecord) error {
	err := s.inTx(ctx, c, func(t *txn) error {
		row, err := t.q.LockImportRow(ctx, employeedb.LockImportRowParams{ImportID: id, Line: rec.line})
		if isNoRows(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("employee: lock import row: %w", err)
		}
		if row.Status != rowValid {
			return nil
		}
		in := rec.create
		if rec.managerLine > 0 {
			m, err := t.q.LockImportRow(ctx, employeedb.LockImportRowParams{ImportID: id, Line: rec.managerLine})
			if err != nil && !isNoRows(err) {
				return fmt.Errorf("employee: manager row: %w", err)
			}
			if err != nil || m.Status != rowCreated || m.EmployeeID == nil {
				return &rowFailure{errs: []httpapi.FieldError{fieldError(string(httpapi.EmployeeImportFieldManagerEmployeeNumber),
					importCodeManagerInvalid, fmt.Sprintf("Baris atasan (baris %d) gagal disimpan.", rec.managerLine))}}
			}
			in.Job.ManagerEmployeeID = m.EmployeeID
		}
		e, err := s.createEmployeeIn(ctx, t, c, in)
		if err != nil {
			return asRowFailure(err, importCreateFields)
		}
		if rec.tax != nil {
			if err := s.setTaxProfileIn(ctx, t, c, e.ID, e.JoinDate, *rec.tax); err != nil {
				return asRowFailure(err, importTaxFields)
			}
		}
		if rec.bank != nil {
			if _, err := s.createBankAccountIn(ctx, t, c, e.ID, *rec.bank); err != nil {
				return asRowFailure(err, importBankFields)
			}
		}
		if rec.salary != nil {
			if _, err := s.createSalaryIn(ctx, t, c, e.ID, e.JoinDate, *rec.salary); err != nil {
				return asRowFailure(err, importSalaryFields)
			}
		}
		eid := e.ID
		if err := t.q.MarkImportRowCreated(ctx, employeedb.MarkImportRowCreatedParams{
			ImportID: id, Line: rec.line, EmployeeID: &eid,
		}); err != nil {
			return fmt.Errorf("employee: mark row created: %w", err)
		}
		return nil
	})
	var rf *rowFailure
	if err == nil || ctx.Err() != nil {
		return err
	}
	if !errors.As(err, &rf) {
		s.log.Error("import commit: save row", "import_id", id.String(), "line", rec.line, "error", err)
		rf = &rowFailure{errs: []httpapi.FieldError{fieldError(importRowField, importCodeSaveFailed,
			"Baris ini gagal disimpan karena gangguan sistem. Impor ulang baris ini.")}}
	}
	errs, jerr := json.Marshal(rf.errs)
	if jerr != nil {
		return fmt.Errorf("employee: encode row errors: %w", jerr)
	}
	return s.inTx(ctx, c, func(t *txn) error {
		if err := t.q.MarkImportRowFailed(ctx, employeedb.MarkImportRowFailedParams{
			ImportID: id, Line: rec.line, Errors: errs,
		}); err != nil {
			return fmt.Errorf("employee: mark row failed: %w", err)
		}
		return nil
	})
}

// importAuditSnapshot is the audit view of a commit: counts only.
type importAuditSnapshot struct {
	FileName string `json:"file_name"`
	Rows     int32  `json:"rows"`
	Created  int32  `json:"created"`
	Failed   int32  `json:"failed"`
	Invalid  int32  `json:"invalid"`
}

// finishImportCommit marks the import committed and writes the one
// employee_import.commit audit entry; a second run finds it done.
func (s *Service) finishImportCommit(ctx context.Context, c Caller, id uuid.UUID) error {
	return s.inTx(ctx, c, func(t *txn) error {
		n, err := t.q.FinishImportCommit(ctx, id)
		if err != nil {
			return fmt.Errorf("employee: finish commit: %w", err)
		}
		if n == 0 {
			return nil
		}
		out, err := s.loadImportSummary(ctx, t, id)
		if err != nil {
			return err
		}
		e := audit.Entry{
			Action: ActionImportCommit, EntityType: auditEntityImport, EntityID: id, IP: c.IP,
			After: importAuditSnapshot{
				FileName: out.FileName, Rows: out.Counts.Total, Created: out.Counts.Created,
				Failed: out.Counts.Failed, Invalid: out.Counts.Invalid,
			},
		}
		_, err = audit.Write(ctx, t.tx, c.session(), e)
		return err
	})
}

// openImportRows opens the sealed cells of rows.
func openImportRows(t *txn, id uuid.UUID, rows []employeedb.EmployeeImportRow) ([]stagedRow, error) {
	out := make([]stagedRow, len(rows))
	for i, r := range rows {
		plain, err := t.cipher.Open(importCellsField(id, r.Line), r.Cells)
		if err != nil {
			return nil, fmt.Errorf("employee: open import row: %w", err)
		}
		var cells []string
		if err := json.Unmarshal(plain, &cells); err != nil {
			return nil, fmt.Errorf("employee: decode import row: %w", err)
		}
		out[i] = stagedRow{line: r.Line, cells: cells}
	}
	return out, nil
}

// loadImportSummary is loadImport without opening the rows.
func (s *Service) loadImportSummary(ctx context.Context, t *txn, id uuid.UUID) (httpapi.EmployeeImport, error) {
	return s.importOut(ctx, t, id, false)
}

// loadImport returns the import with every row, values masked.
func (s *Service) loadImport(ctx context.Context, t *txn, id uuid.UUID) (httpapi.EmployeeImport, error) {
	return s.importOut(ctx, t, id, true)
}

// maskedImportFields are shown masked; base_salary is never sent back.
var maskedImportFields = map[httpapi.EmployeeImportField]func(string) string{
	httpapi.EmployeeImportFieldNik:               maskID,
	httpapi.EmployeeImportFieldNpwp:              maskID,
	httpapi.EmployeeImportFieldBankAccountNumber: maskTail,
}

func (s *Service) importOut(ctx context.Context, t *txn, id uuid.UUID, withRows bool) (httpapi.EmployeeImport, error) {
	var out httpapi.EmployeeImport
	imp, err := t.q.GetImport(ctx, id)
	if isNoRows(err) {
		return out, errImportNotFound
	}
	if err != nil {
		return out, fmt.Errorf("employee: get import: %w", err)
	}
	var headers []string
	if err := json.Unmarshal(imp.Headers, &headers); err != nil {
		return out, fmt.Errorf("employee: decode headers: %w", err)
	}
	var mapping []*httpapi.EmployeeImportField
	if err := json.Unmarshal(imp.Mapping, &mapping); err != nil {
		return out, fmt.Errorf("employee: decode mapping: %w", err)
	}
	out = httpapi.EmployeeImport{
		ID: imp.ID, FileName: imp.FileName, Status: httpapi.EmployeeImportStatus(imp.Status),
		Delimiter: httpapi.EmployeeImportDelimiter(imp.Delimiter), Columns: make([]httpapi.EmployeeImportColumn, len(headers)),
		MissingFields: missingFields(mapping), Rows: []httpapi.EmployeeImportRow{},
		CreatedAt: imp.CreatedAt, ExpiresAt: imp.ExpiresAt, CommittedAt: imp.CommittedAt,
	}
	for i, h := range headers {
		col := httpapi.EmployeeImportColumn{Index: int32(i), Header: h} //nolint:gosec // G115: at most 60 columns
		if i < len(mapping) {
			col.Field = mapping[i]
		}
		out.Columns[i] = col
	}
	rows, err := t.q.ListImportRows(ctx, id)
	if err != nil {
		return out, fmt.Errorf("employee: import rows: %w", err)
	}
	for _, r := range rows {
		out.Counts.Total++
		switch r.Status {
		case rowPending:
			out.Counts.Pending++
		case rowValid:
			out.Counts.Valid++
		case rowInvalid:
			out.Counts.Invalid++
		case rowCreated:
			out.Counts.Created++
		case rowFailed:
			out.Counts.Failed++
		}
	}
	if !withRows {
		return out, nil
	}
	staged, err := openImportRows(t, id, rows)
	if err != nil {
		return out, err
	}
	for i, r := range rows {
		row := httpapi.EmployeeImportRow{
			Line: r.Line, Status: httpapi.EmployeeImportRowStatus(r.Status), Values: map[string]*string{},
			Errors: []httpapi.FieldError{}, EmployeeID: r.EmployeeID,
		}
		if err := json.Unmarshal(r.Errors, &row.Errors); err != nil {
			return out, fmt.Errorf("employee: decode row errors: %w", err)
		}
		for idx, f := range mapping {
			if f == nil || idx >= len(staged[i].cells) {
				continue
			}
			v := staged[i].cells[idx]
			switch {
			case v == "" || *f == httpapi.EmployeeImportFieldBaseSalary:
				row.Values[string(*f)] = nil
			case maskedImportFields[*f] != nil:
				row.Values[string(*f)] = strPtr(maskedImportFields[*f](v))
			default:
				row.Values[string(*f)] = strPtr(v)
			}
		}
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

// Handlers.

func (h *Handler) GetEmployeeImportTemplate(ctx context.Context, _ httpapi.GetEmployeeImportTemplateRequestObject) (httpapi.GetEmployeeImportTemplateResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	return httpapi.GetEmployeeImportTemplate200JSONResponse(h.svc.ImportTemplate(c)), nil
}

func (h *Handler) CreateEmployeeImport(ctx context.Context, req httpapi.CreateEmployeeImportRequestObject) (httpapi.CreateEmployeeImportResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	name, data, err := readImportFile(req.Body)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.CreateImport(ctx, c, name, data)
	if err != nil {
		return nil, err
	}
	return httpapi.CreateEmployeeImport201JSONResponse{
		Body: out, Headers: httpapi.CreateEmployeeImport201ResponseHeaders{CacheControl: noStore()},
	}, nil
}

// readImportFile reads the part `file` of the multipart body, at most one
// byte past the limit so parseImportCSV can tell the file is too large.
func readImportFile(mr *multipart.Reader) (string, []byte, error) {
	if mr == nil {
		return "", nil, fileError(httpapi.FieldCodeRequired, "Pilih file CSV.")
	}
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			return "", nil, fileError(httpapi.FieldCodeRequired, "Pilih file CSV.")
		}
		if err != nil {
			return "", nil, badRequest("Body multipart tidak bisa dibaca.", err)
		}
		if part.FormName() != "file" {
			_ = part.Close()
			continue
		}
		data, err := io.ReadAll(io.LimitReader(part, importMaxBytes+1))
		_ = part.Close()
		if err != nil {
			return "", nil, badRequest("File tidak bisa dibaca.", err)
		}
		return part.FileName(), data, nil
	}
}

func badRequest(detail string, err error) error {
	return &httpapi.Error{
		Status: http.StatusBadRequest, Type: httpapi.ProblemTypeBadRequest, Title: "Request tidak bisa dibaca",
		Detail: detail, Err: err,
	}
}

func (h *Handler) GetEmployeeImport(ctx context.Context, req httpapi.GetEmployeeImportRequestObject) (httpapi.GetEmployeeImportResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.GetImport(ctx, c, req.ID)
	if err != nil {
		return nil, err
	}
	return httpapi.GetEmployeeImport200JSONResponse{
		Body: out, Headers: httpapi.GetEmployeeImport200ResponseHeaders{CacheControl: noStore()},
	}, nil
}

func (h *Handler) DeleteEmployeeImport(ctx context.Context, req httpapi.DeleteEmployeeImportRequestObject) (httpapi.DeleteEmployeeImportResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteImport(ctx, c, req.ID); err != nil {
		return nil, err
	}
	return httpapi.DeleteEmployeeImport204Response{}, nil
}

func (h *Handler) SetEmployeeImportMapping(ctx context.Context, req httpapi.SetEmployeeImportMappingRequestObject) (httpapi.SetEmployeeImportMappingResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.svc.SetImportMapping(ctx, c, req.ID, *req.Body)
	if err != nil {
		return nil, err
	}
	return httpapi.SetEmployeeImportMapping200JSONResponse{
		Body: out, Headers: httpapi.SetEmployeeImportMapping200ResponseHeaders{CacheControl: noStore()},
	}, nil
}

func (h *Handler) CommitEmployeeImport(ctx context.Context, req httpapi.CommitEmployeeImportRequestObject) (httpapi.CommitEmployeeImportResponseObject, error) {
	c, err := callerFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, done, err := h.svc.CommitImport(ctx, c, req.ID)
	if err != nil {
		return nil, err
	}
	if done {
		return httpapi.CommitEmployeeImport200JSONResponse(out), nil
	}
	return httpapi.CommitEmployeeImport202JSONResponse(out), nil
}
