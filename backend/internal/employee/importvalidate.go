package employee

import (
	"context"
	"fmt"
	"net/mail"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mohammadalviyan/hris/backend/internal/employee/employeedb"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// Cell error codes of the import beyond the shared ones (docs/04-api.md).
const (
	importCodeDuplicateInFile = "duplicate_in_file"
	importCodeNotFound        = "not_found"
	importCodeAmbiguous       = "ambiguous"
	importCodeOutOfScope      = "out_of_scope"
	importCodeNikMangled      = "nik_mangled"
	importCodeManagerInvalid  = "manager_invalid"
	importCodeSaveFailed      = "save_failed"
	// importRowField is the field of an error about the whole row.
	importRowField = "row"
)

// Row statuses (employee_import_rows.status).
const (
	rowPending = string(httpapi.EmployeeImportRowStatusPending)
	rowValid   = string(httpapi.EmployeeImportRowStatusValid)
	rowInvalid = string(httpapi.EmployeeImportRowStatusInvalid)
	rowCreated = string(httpapi.EmployeeImportRowStatusCreated)
	rowFailed  = string(httpapi.EmployeeImportRowStatusFailed)
)

// stagedRow is a row as stored: its line and its plaintext cells.
type stagedRow struct {
	line  int32
	cells []string
}

// importRecord is a valid row turned into the inputs of the shared create
// path: POST /employees plus the optional tax profile, bank account and
// salary.
type importRecord struct {
	line   int32
	create httpapi.EmployeeCreate
	tax    *httpapi.EmployeeTaxProfileSet
	bank   *httpapi.EmployeeBankAccountCreate
	salary *httpapi.SalaryAssignmentCreate
	// managerLine is the line of the row in the same file whose employee
	// is the manager (create.Job.ManagerEmployeeID is set at commit); 0
	// when the manager already exists or there is none.
	managerLine int32
}

// rowCheck is the validation result of one row.
type rowCheck struct {
	line   int32
	errs   []httpapi.FieldError
	record importRecord
}

func (r *rowCheck) add(field httpapi.EmployeeImportField, code, message string) {
	r.errs = append(r.errs, fieldError(string(field), code, message))
}

func (r *rowCheck) status() string {
	if len(r.errs) > 0 {
		return rowInvalid
	}
	return rowValid
}

// importValidator holds what a validation run looks rows up against:
// the organization by name and the employees by number, loaded once.
type importValidator struct {
	c        Caller
	today    time.Time
	entities map[string][]uuid.UUID
	branches map[uuid.UUID]map[string][]employeedb.ImportBranchesRow
	branchOf map[uuid.UUID]employeedb.ImportBranchesRow
	depts    map[string][]uuid.UUID
	posts    map[string][]employeedb.ImportPositionsRow
	grades   map[string][]uuid.UUID
	minWage  map[minWageKey]*int64
}

type minWageKey struct {
	branch uuid.UUID
	day    time.Time
}

// normalizeName compares names without case and repeated spaces.
func normalizeName(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func newImportValidator(ctx context.Context, t *txn, c Caller) (*importValidator, error) {
	v := &importValidator{
		c: c, today: t.today,
		entities: map[string][]uuid.UUID{}, branches: map[uuid.UUID]map[string][]employeedb.ImportBranchesRow{},
		branchOf: map[uuid.UUID]employeedb.ImportBranchesRow{}, depts: map[string][]uuid.UUID{},
		posts: map[string][]employeedb.ImportPositionsRow{}, grades: map[string][]uuid.UUID{},
		minWage: map[minWageKey]*int64{},
	}
	ents, err := t.q.ImportEntities(ctx)
	if err != nil {
		return nil, fmt.Errorf("employee: import entities: %w", err)
	}
	for _, e := range ents {
		k := normalizeName(e.LegalName)
		v.entities[k] = append(v.entities[k], e.ID)
	}
	brs, err := t.q.ImportBranches(ctx)
	if err != nil {
		return nil, fmt.Errorf("employee: import branches: %w", err)
	}
	for _, b := range brs {
		if v.branches[b.EntityID] == nil {
			v.branches[b.EntityID] = map[string][]employeedb.ImportBranchesRow{}
		}
		k := normalizeName(b.Name)
		v.branches[b.EntityID][k] = append(v.branches[b.EntityID][k], b)
		v.branchOf[b.ID] = b
	}
	deps, err := t.q.ImportDepartments(ctx)
	if err != nil {
		return nil, fmt.Errorf("employee: import departments: %w", err)
	}
	for _, d := range deps {
		k := normalizeName(d.Name)
		v.depts[k] = append(v.depts[k], d.ID)
	}
	pos, err := t.q.ImportPositions(ctx)
	if err != nil {
		return nil, fmt.Errorf("employee: import positions: %w", err)
	}
	for _, p := range pos {
		k := normalizeName(p.Name)
		v.posts[k] = append(v.posts[k], p)
	}
	grs, err := t.q.ImportGrades(ctx)
	if err != nil {
		return nil, fmt.Errorf("employee: import grades: %w", err)
	}
	for _, g := range grs {
		k := normalizeName(g.Name)
		v.grades[k] = append(v.grades[k], g.ID)
	}
	return v, nil
}

// validateImportRows checks rows against mapping with the rules of
// POST /employees, references by name, the caller's scope, uniqueness in
// the tenant and within rows, and in-file managers. Rows created by an
// earlier commit run must not be passed: their employees already exist.
func (s *Service) validateImportRows(ctx context.Context, t *txn, c Caller,
	mapping []*httpapi.EmployeeImportField, rows []stagedRow,
) ([]rowCheck, error) {
	v, err := newImportValidator(ctx, t, c)
	if err != nil {
		return nil, err
	}
	col := map[httpapi.EmployeeImportField]int{}
	for i, f := range mapping {
		if f != nil {
			col[*f] = i
		}
	}
	checks := make([]rowCheck, len(rows))
	for i, r := range rows {
		get := func(f httpapi.EmployeeImportField) string {
			if idx, ok := col[f]; ok && idx < len(r.cells) {
				return r.cells[idx]
			}
			return ""
		}
		checks[i] = v.parseRow(ctx, t, r.line, get)
		if err := v.checkSalary(ctx, t, &checks[i], get); err != nil {
			return nil, err
		}
	}
	if err := s.checkImportUniqueness(ctx, t, checks); err != nil {
		return nil, err
	}
	if err := checkImportManagers(ctx, t, checks, managerCells(rows, col)); err != nil {
		return nil, err
	}
	return checks, nil
}

// managerCells returns the manager number cell of each row, by index.
func managerCells(rows []stagedRow, col map[httpapi.EmployeeImportField]int) []string {
	out := make([]string, len(rows))
	idx, ok := col[httpapi.EmployeeImportFieldManagerEmployeeNumber]
	if !ok {
		return out
	}
	for i, r := range rows {
		if idx < len(r.cells) {
			out[i] = r.cells[idx]
		}
	}
	return out
}

var (
	employeeNumberRe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z./_\-]*$`)
	phoneRe          = regexp.MustCompile(`^\+?[0-9][0-9 \-]*$`)
	digitsRe         = regexp.MustCompile(`^[0-9]+$`)
	// scientificRe is a number Excel turned into scientific notation,
	// e.g. 3.17401E+15.
	scientificRe = regexp.MustCompile(`^[0-9]+([.,][0-9]+)?[eE][+-]?[0-9]+$`)
	ptkpRe       = regexp.MustCompile(`^(TK|K)/?([0-3])$`)
	rupiahDotsRe = regexp.MustCompile(`^[0-9]{1,3}([.,][0-9]{3})+$`)
	rupiahZeroRe = regexp.MustCompile(`^([0-9]+)[.,]00?$`)
)

var importDateLayouts = []string{"2006-1-2", "2/1/2006", "2-1-2006"}

func parseImportDate(s string) (time.Time, bool) {
	for _, l := range importDateLayouts {
		if d, err := time.Parse(l, s); err == nil && d.Year() >= 1900 {
			return d, true
		}
	}
	return time.Time{}, false
}

var (
	genderValues = map[string]httpapi.Gender{
		"l": httpapi.GenderMale, "p": httpapi.GenderFemale, "laki-laki": httpapi.GenderMale, "laki laki": httpapi.GenderMale,
		"lakilaki": httpapi.GenderMale, "pria": httpapi.GenderMale, "perempuan": httpapi.GenderFemale,
		"wanita": httpapi.GenderFemale, "male": httpapi.GenderMale, "female": httpapi.GenderFemale,
	}
	religionValues = map[string]httpapi.Religion{
		"islam": httpapi.ReligionIslam, "kristen": httpapi.ReligionProtestant, "protestan": httpapi.ReligionProtestant,
		"kristen protestan": httpapi.ReligionProtestant, "protestant": httpapi.ReligionProtestant,
		"katolik": httpapi.ReligionCatholic, "katholik": httpapi.ReligionCatholic, "kristen katolik": httpapi.ReligionCatholic,
		"catholic": httpapi.ReligionCatholic, "hindu": httpapi.ReligionHindu, "buddha": httpapi.ReligionBuddhist,
		"budha": httpapi.ReligionBuddhist, "buddhist": httpapi.ReligionBuddhist, "konghucu": httpapi.ReligionConfucian,
		"khonghucu": httpapi.ReligionConfucian, "confucian": httpapi.ReligionConfucian, "lainnya": httpapi.ReligionOther,
		"other": httpapi.ReligionOther,
	}
	maritalValues = map[string]httpapi.MaritalStatus{
		"belum kawin": httpapi.MaritalStatusSingle, "belum menikah": httpapi.MaritalStatusSingle, "lajang": httpapi.MaritalStatusSingle,
		"single": httpapi.MaritalStatusSingle, "kawin": httpapi.MaritalStatusMarried, "menikah": httpapi.MaritalStatusMarried,
		"married": httpapi.MaritalStatusMarried, "cerai hidup": httpapi.MaritalStatusDivorced, "cerai": httpapi.MaritalStatusDivorced,
		"divorced": httpapi.MaritalStatusDivorced, "cerai mati": httpapi.MaritalStatusWidowed, "duda": httpapi.MaritalStatusWidowed,
		"janda": httpapi.MaritalStatusWidowed, "widowed": httpapi.MaritalStatusWidowed,
	}
	workPatternValues = map[string]httpapi.WorkPattern{
		"5": httpapi.WorkPatternN5Day, "5 hari": httpapi.WorkPatternN5Day, "5_day": httpapi.WorkPatternN5Day, "5day": httpapi.WorkPatternN5Day,
		"6": httpapi.WorkPatternN6Day, "6 hari": httpapi.WorkPatternN6Day, "6_day": httpapi.WorkPatternN6Day, "6day": httpapi.WorkPatternN6Day,
	}
	contractValues = map[string]httpapi.ContractType{
		"pkwtt": httpapi.ContractTypePkwtt, "tetap": httpapi.ContractTypePkwtt, "karyawan tetap": httpapi.ContractTypePkwtt,
		"pkwt": httpapi.ContractTypePkwt, "kontrak": httpapi.ContractTypePkwt, "probation": httpapi.ContractTypeProbation,
		"percobaan": httpapi.ContractTypeProbation, "masa percobaan": httpapi.ContractTypeProbation,
	}
)

const (
	msgRequired  = "Wajib diisi."
	msgDate      = "Tanggal tidak dikenali. Pakai YYYY-MM-DD atau DD/MM/YYYY."
	msgExcelHint = " Bila file dibuka di Excel, format kolom ini sebagai Teks lalu ketik ulang nilainya."
)

func tooLong(max int) string { return fmt.Sprintf("Maksimal %d karakter.", max) }

// parseRow checks the cells of one row on their own and builds the
// record. References are resolved against v; uniqueness and managers come
// later over all rows.
func (v *importValidator) parseRow(_ context.Context, _ *txn, line int32, get func(httpapi.EmployeeImportField) string) rowCheck {
	r := rowCheck{line: line}
	in := &r.record.create
	r.record.line = line

	text := func(f httpapi.EmployeeImportField, max int, req bool) *string {
		s := get(f)
		if s == "" {
			if req {
				r.add(f, httpapi.FieldCodeRequired, msgRequired)
			}
			return nil
		}
		if utf8.RuneCountInString(s) > max {
			r.add(f, httpapi.FieldCodeTooLong, tooLong(max))
			return nil
		}
		return &s
	}
	date := func(f httpapi.EmployeeImportField, req bool) *time.Time {
		s := get(f)
		if s == "" {
			if req {
				r.add(f, httpapi.FieldCodeRequired, msgRequired)
			}
			return nil
		}
		d, ok := parseImportDate(s)
		if !ok {
			r.add(f, httpapi.FieldCodeInvalidFormat, msgDate)
			return nil
		}
		return &d
	}
	enum := func(f httpapi.EmployeeImportField, req bool, ok func(string) bool, msg string) {
		s := normalizeName(get(f))
		if s == "" {
			if req {
				r.add(f, httpapi.FieldCodeRequired, msgRequired)
			}
			return
		}
		if !ok(s) {
			r.add(f, httpapi.FieldCodeInvalidEnum, msg)
		}
	}

	if s := get(httpapi.EmployeeImportFieldEmployeeNumber); s != "" {
		switch {
		case len(s) > 30:
			r.add(httpapi.EmployeeImportFieldEmployeeNumber, httpapi.FieldCodeTooLong, tooLong(30))
		case !employeeNumberRe.MatchString(s):
			r.add(httpapi.EmployeeImportFieldEmployeeNumber, httpapi.FieldCodeInvalidFormat,
				"Hanya huruf, angka, titik, garis miring, tanda hubung, dan garis bawah.")
		default:
			n := s
			in.EmployeeNumber = &n
		}
	}
	if s := text(httpapi.EmployeeImportFieldFullName, 200, true); s != nil {
		in.FullName = *s
	}
	in.Nik = v.nik(&r, get(httpapi.EmployeeImportFieldNik))
	in.BirthPlace = text(httpapi.EmployeeImportFieldBirthPlace, 100, false)
	if d := date(httpapi.EmployeeImportFieldBirthDate, false); d != nil {
		if d.After(v.today) {
			r.add(httpapi.EmployeeImportFieldBirthDate, httpapi.FieldCodeInvalid, "Tanggal lahir tidak boleh di masa depan.")
		}
		in.BirthDate = &openapi_types.Date{Time: *d}
	}
	enum(httpapi.EmployeeImportFieldGender, false, func(s string) bool {
		g, ok := genderValues[s]
		if ok {
			in.Gender = &g
		}
		return ok
	}, "Isi L atau P.")
	enum(httpapi.EmployeeImportFieldReligion, false, func(s string) bool {
		g, ok := religionValues[s]
		if ok {
			in.Religion = &g
		}
		return ok
	}, "Isi Islam, Kristen, Katolik, Hindu, Buddha, Konghucu, atau Lainnya.")
	enum(httpapi.EmployeeImportFieldMaritalStatus, false, func(s string) bool {
		g, ok := maritalValues[s]
		if ok {
			in.MaritalStatus = &g
		}
		return ok
	}, "Isi Belum kawin, Kawin, Cerai hidup, atau Cerai mati.")
	if s := text(httpapi.EmployeeImportFieldEmail, 254, true); s != nil {
		addr, err := mail.ParseAddress(*s)
		if err != nil || addr.Address != *s {
			r.add(httpapi.EmployeeImportFieldEmail, httpapi.FieldCodeInvalidFormat, "Alamat email tidak valid.")
		} else {
			in.Email = openapi_types.Email(normalizeEmail(*s))
		}
	}
	if s := get(httpapi.EmployeeImportFieldPhone); s != "" {
		n := utf8.RuneCountInString(s)
		if n < 6 || n > 20 || !phoneRe.MatchString(s) {
			r.add(httpapi.EmployeeImportFieldPhone, httpapi.FieldCodeInvalidFormat,
				"Nomor HP berisi angka (boleh diawali +), 6–20 karakter.")
		} else {
			in.Phone = &s
		}
	}
	in.Address = text(httpapi.EmployeeImportFieldAddress, 500, false)
	join := date(httpapi.EmployeeImportFieldJoinDate, true)
	if join != nil {
		in.JoinDate = openapi_types.Date{Time: *join}
	}

	v.placement(&r, get)

	enum(httpapi.EmployeeImportFieldWorkPattern, true, func(s string) bool {
		g, ok := workPatternValues[s]
		if ok {
			in.Job.WorkPattern = g
		}
		return ok
	}, "Isi 5 atau 6.")

	// Contract: start defaults to the join date.
	var ctype httpapi.ContractType
	enum(httpapi.EmployeeImportFieldContractType, true, func(s string) bool {
		g, ok := contractValues[s]
		ctype = g
		return ok
	}, "Isi PKWTT, PKWT, atau Probation.")
	start := date(httpapi.EmployeeImportFieldContractStartDate, false)
	end := date(httpapi.EmployeeImportFieldContractEndDate, false)
	if start == nil && get(httpapi.EmployeeImportFieldContractStartDate) == "" {
		start = join
	}
	if ctype != "" && start != nil {
		in.Contract = httpapi.EmployeeInitialContract{Type: ctype, StartDate: openapi_types.Date{Time: *start}}
		if end != nil {
			in.Contract.EndDate = &openapi_types.Date{Time: *end}
		}
		endBad := end == nil && get(httpapi.EmployeeImportFieldContractEndDate) != ""
		if !endBad {
			ci := contractInput{Type: string(ctype), StartDate: *start, EndDate: end}
			r.errs = append(r.errs, ci.validate("contract_")...)
		}
		if join != nil && start.Before(*join) {
			r.add(httpapi.EmployeeImportFieldContractStartDate, httpapi.FieldCodeInvalid,
				"Kontrak tidak boleh mulai sebelum tanggal masuk.")
		}
	}

	v.taxAndBank(&r, get, join)
	return r
}

// nik checks a NIK cell and returns it as 16 digits ("" when invalid).
func (v *importValidator) nik(r *rowCheck, s string) string {
	f := httpapi.EmployeeImportFieldNik
	s = strings.ReplaceAll(s, " ", "")
	switch {
	case s == "":
		r.add(f, httpapi.FieldCodeRequired, msgRequired)
	case scientificRe.MatchString(s):
		r.add(f, importCodeNikMangled, "NIK berubah menjadi notasi ilmiah oleh Excel."+msgExcelHint)
	case digitsRe.MatchString(s) && len(s) < 16:
		r.add(f, importCodeNikMangled, fmt.Sprintf("NIK hanya %d digit, seharusnya 16; digit mungkin hilang.", len(s))+msgExcelHint)
	case !digitsRe.MatchString(s) || len(s) != 16:
		r.add(f, httpapi.FieldCodeInvalidFormat, "NIK harus 16 digit angka.")
	default:
		return s
	}
	return ""
}

// placement resolves entity, branch, department, position, grade by name
// and checks the caller's scope.
func (v *importValidator) placement(r *rowCheck, get func(httpapi.EmployeeImportField) string) {
	job := &r.record.create.Job
	fe, fb := httpapi.EmployeeImportFieldEntity, httpapi.EmployeeImportFieldBranch
	fd, fp, fg := httpapi.EmployeeImportFieldDepartment, httpapi.EmployeeImportFieldPosition, httpapi.EmployeeImportFieldGrade

	entityOK := false
	if s := get(fe); s == "" {
		r.add(fe, httpapi.FieldCodeRequired, msgRequired)
	} else {
		switch ids := v.entities[normalizeName(s)]; len(ids) {
		case 0:
			r.add(fe, importCodeNotFound, "Entitas tidak ditemukan. Tulis nama legal seperti di Pengaturan.")
		case 1:
			job.EntityID, entityOK = ids[0], true
		default:
			r.add(fe, importCodeAmbiguous, "Ada beberapa entitas dengan nama ini.")
		}
	}
	branchOK := false
	switch s := get(fb); {
	case s == "":
		r.add(fb, httpapi.FieldCodeRequired, msgRequired)
	case entityOK:
		switch bs := v.branches[job.EntityID][normalizeName(s)]; len(bs) {
		case 0:
			r.add(fb, importCodeNotFound, "Cabang tidak ditemukan di entitas ini.")
		case 1:
			job.BranchID, branchOK = bs[0].ID, true
		default:
			r.add(fb, importCodeAmbiguous, "Ada beberapa cabang dengan nama ini di entitas ini.")
		}
	}
	if s := get(fd); s != "" {
		switch ids := v.depts[normalizeName(s)]; len(ids) {
		case 0:
			r.add(fd, importCodeNotFound, "Departemen tidak ditemukan.")
		case 1:
			id := ids[0]
			job.DepartmentID = &id
		default:
			r.add(fd, importCodeAmbiguous, "Ada beberapa departemen dengan nama ini (di induk yang berbeda).")
		}
	}
	deptBad := get(fd) != "" && job.DepartmentID == nil
	if s := get(fp); s != "" && !deptBad {
		all := v.posts[normalizeName(s)]
		var exact, free []uuid.UUID
		for _, p := range all {
			switch {
			case p.DepartmentID == nil:
				free = append(free, p.ID)
			case job.DepartmentID != nil && *p.DepartmentID == *job.DepartmentID:
				exact = append(exact, p.ID)
			}
		}
		pick := exact
		if len(pick) == 0 {
			pick = free
		}
		switch {
		case len(all) == 0:
			r.add(fp, importCodeNotFound, "Jabatan tidak ditemukan.")
		case len(pick) == 0:
			r.add(fp, httpapi.FieldCodeInvalid, "Jabatan ini milik departemen lain.")
		case len(pick) > 1:
			r.add(fp, importCodeAmbiguous, "Ada beberapa jabatan dengan nama ini.")
		default:
			id := pick[0]
			job.PositionID = &id
		}
	}
	if s := get(fg); s != "" {
		switch ids := v.grades[normalizeName(s)]; len(ids) {
		case 0:
			r.add(fg, importCodeNotFound, "Grade tidak ditemukan.")
		case 1:
			id := ids[0]
			job.GradeID = &id
		default:
			r.add(fg, importCodeAmbiguous, "Ada beberapa grade dengan nama ini.")
		}
	}
	if entityOK && branchOK {
		row := rbac.Row{EntityID: job.EntityID, BranchID: job.BranchID, DepartmentID: deref(job.DepartmentID)}
		if !v.c.Subject.Filter(rbac.EmployeesManage).Allows(row) {
			msg := "Di luar lingkup data Anda."
			r.add(fe, importCodeOutOfScope, msg)
			r.add(fb, importCodeOutOfScope, msg)
			if job.DepartmentID != nil {
				r.add(fd, importCodeOutOfScope, msg)
			}
		}
	}
}

// taxAndBank checks NPWP with PTKP status and the bank account trio.
func (v *importValidator) taxAndBank(r *rowCheck, get func(httpapi.EmployeeImportField) string, join *time.Time) {
	fn, fs := httpapi.EmployeeImportFieldNpwp, httpapi.EmployeeImportFieldPtkpStatus
	var npwp *httpapi.Npwp
	npwpBad := false
	if s := get(fn); s != "" {
		d := strings.NewReplacer(".", "", "-", "", " ", "").Replace(s)
		switch {
		case scientificRe.MatchString(d):
			r.add(fn, httpapi.FieldCodeInvalidFormat, "NPWP berubah menjadi notasi ilmiah oleh Excel."+msgExcelHint)
			npwpBad = true
		case digitsRe.MatchString(d) && len(d) == 15:
			n := "0" + d
			npwp = &n
		case digitsRe.MatchString(d) && len(d) == 16:
			n := d
			npwp = &n
		default:
			r.add(fn, httpapi.FieldCodeInvalidFormat, "NPWP harus 16 digit (atau 15 digit format lama).")
			npwpBad = true
		}
	}
	var ptkp httpapi.PtkpStatus
	if s := strings.ToUpper(strings.ReplaceAll(get(fs), " ", "")); s == "" {
		if npwp != nil || npwpBad {
			r.add(fs, httpapi.FieldCodeRequired, "Wajib diisi bila NPWP diisi.")
		}
	} else {
		m := ptkpRe.FindStringSubmatch(s)
		if m == nil {
			r.add(fs, httpapi.FieldCodeInvalidEnum, "Isi TK/0–TK/3 atau K/0–K/3.")
		} else {
			ptkp = httpapi.PtkpStatus(m[1] + "/" + m[2])
		}
	}
	if ptkp != "" && join != nil {
		r.record.tax = &httpapi.EmployeeTaxProfileSet{
			EffectiveFrom: openapi_types.Date{Time: *join}, Npwp: npwp, PtkpStatus: ptkp,
		}
	}

	fc, fa, fh := httpapi.EmployeeImportFieldBankCode, httpapi.EmployeeImportFieldBankAccountNumber, httpapi.EmployeeImportFieldBankAccountName
	code, acct, holder := get(fc), get(fa), get(fh)
	if code == "" && acct == "" && holder == "" {
		return
	}
	bank := httpapi.EmployeeBankAccountCreate{}
	ok := true
	for _, c := range []struct {
		f httpapi.EmployeeImportField
		v string
	}{{fc, code}, {fa, acct}, {fh, holder}} {
		if c.v == "" {
			r.add(c.f, httpapi.FieldCodeRequired, "Kode bank, nomor rekening, dan nama pemilik diisi ketiganya.")
			ok = false
		}
	}
	if code != "" {
		// Excel drops leading zeros: 14 is BCA's 014.
		if digitsRe.MatchString(code) && len(code) <= 3 {
			bank.BankCode = strings.Repeat("0", 3-len(code)) + code
		} else {
			r.add(fc, httpapi.FieldCodeInvalidFormat, "Kode bank 3 digit angka.")
			ok = false
		}
	}
	if acct != "" {
		d := strings.NewReplacer(" ", "", "-", "", ".", "").Replace(acct)
		switch {
		case scientificRe.MatchString(acct):
			r.add(fa, httpapi.FieldCodeInvalidFormat, "Nomor rekening berubah menjadi notasi ilmiah oleh Excel."+msgExcelHint)
			ok = false
		case !digitsRe.MatchString(d) || len(d) < 5 || len(d) > 20:
			r.add(fa, httpapi.FieldCodeInvalidFormat, "Nomor rekening 5–20 digit angka.")
			ok = false
		default:
			bank.AccountNumber = d
		}
	}
	if holder != "" {
		if utf8.RuneCountInString(holder) > 200 {
			r.add(fh, httpapi.FieldCodeTooLong, tooLong(200))
			ok = false
		}
		bank.AccountName = holder
	}
	if ok {
		r.record.bank = &bank
	}
}

// parseRupiah reads a whole-rupiah amount: 12500000, 12.500.000,
// 12,500,000, Rp 12.500.000 or 12500000,00.
func parseRupiah(s string) (int64, bool) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(s), "rp."), "rp"))
	s = strings.ReplaceAll(s, " ", "")
	switch {
	case digitsRe.MatchString(s):
	case rupiahDotsRe.MatchString(s):
		s = strings.NewReplacer(".", "", ",", "").Replace(s)
	case rupiahZeroRe.MatchString(s):
		s = rupiahZeroRe.FindStringSubmatch(s)[1]
	default:
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}

const maxBaseSalary = 10_000_000_000

// checkSalary reads the salary columns: only for holders of
// employees.salary.manage, at least the branch minimum wage unless a
// reason is given.
func (v *importValidator) checkSalary(ctx context.Context, t *txn, r *rowCheck, get func(httpapi.EmployeeImportField) string) error {
	fs, fr := httpapi.EmployeeImportFieldBaseSalary, httpapi.EmployeeImportFieldBelowMinWageReason
	raw, reason := get(fs), get(fr)
	if raw == "" && reason == "" {
		return nil
	}
	if !v.c.Subject.Can(rbac.EmployeeSalaryManage) {
		r.add(fs, httpapi.FieldCodeUnknownField, "Gaji hanya diisi oleh Super Admin atau Payroll Admin.")
		return nil
	}
	if utf8.RuneCountInString(reason) > 500 {
		r.add(fr, httpapi.FieldCodeTooLong, tooLong(500))
		return nil
	}
	if raw == "" {
		return nil
	}
	n, ok := parseRupiah(raw)
	if !ok {
		r.add(fs, httpapi.FieldCodeInvalidFormat, "Isi rupiah penuh tanpa desimal, mis. 12500000.")
		return nil
	}
	if n < 1 || n > maxBaseSalary {
		r.add(fs, httpapi.FieldCodeInvalid, "Gaji pokok harus lebih dari 0 dan paling banyak Rp10.000.000.000.")
		return nil
	}
	job := r.record.create.Job
	join := r.record.create.JoinDate.Time
	if job.BranchID == uuid.Nil || join.IsZero() {
		return nil // the branch or join date cell already has an error
	}
	key := minWageKey{branch: job.BranchID, day: join}
	amount, seen := v.minWage[key]
	if !seen {
		if region := v.branchOf[job.BranchID].MinWageRegionCode; region != nil {
			w, err := t.q.MinWageOn(ctx, employeedb.MinWageOnParams{RegionCode: *region, Day: join})
			switch {
			case err == nil:
				amount = &w.Amount
			case !isNoRows(err):
				return fmt.Errorf("employee: min wage: %w", err)
			}
		}
		v.minWage[key] = amount
	}
	if amount != nil && n < *amount && reason == "" {
		r.add(fs, FieldCodeBelowMinWage, fmt.Sprintf(
			"Gaji pokok di bawah upah minimum cabang %s. Isi kolom alasan untuk tetap menyimpan.", formatRupiah(*amount)))
		return nil
	}
	sal := &httpapi.SalaryAssignmentCreate{EffectiveFrom: openapi_types.Date{Time: join}, BaseSalary: n}
	if reason != "" {
		sal.BelowMinWageReason = &reason
	}
	r.record.salary = sal
	return nil
}

// checkImportUniqueness flags values used by another employee of the
// tenant (duplicate) or by another row of the file (duplicate_in_file).
func (s *Service) checkImportUniqueness(ctx context.Context, t *txn, checks []rowCheck) error {
	type key struct {
		field httpapi.EmployeeImportField
		value string
	}
	lines := map[key][]int{}
	var numbers, emails []string
	var niks, npwps [][]byte
	nikIdx, npwpIdx := map[string][]int{}, map[string][]int{}
	for i := range checks {
		in := checks[i].record.create
		if in.EmployeeNumber != nil {
			n := strings.ToLower(*in.EmployeeNumber)
			lines[key{httpapi.EmployeeImportFieldEmployeeNumber, n}] = append(lines[key{httpapi.EmployeeImportFieldEmployeeNumber, n}], i)
			numbers = append(numbers, n)
		}
		if in.Email != "" {
			e := string(in.Email)
			lines[key{httpapi.EmployeeImportFieldEmail, e}] = append(lines[key{httpapi.EmployeeImportFieldEmail, e}], i)
			emails = append(emails, e)
		}
		if in.Nik != "" {
			n := in.Nik
			lines[key{httpapi.EmployeeImportFieldNik, n}] = append(lines[key{httpapi.EmployeeImportFieldNik, n}], i)
			b := t.cipher.BlindIndex(fieldNIK, []byte(n))
			if _, ok := nikIdx[string(b)]; !ok {
				niks = append(niks, b)
			}
			nikIdx[string(b)] = append(nikIdx[string(b)], i)
		}
		if tax := checks[i].record.tax; tax != nil && tax.Npwp != nil {
			n := *tax.Npwp
			lines[key{httpapi.EmployeeImportFieldNpwp, n}] = append(lines[key{httpapi.EmployeeImportFieldNpwp, n}], i)
			b := t.cipher.BlindIndex(fieldNPWP, []byte(n))
			if _, ok := npwpIdx[string(b)]; !ok {
				npwps = append(npwps, b)
			}
			npwpIdx[string(b)] = append(npwpIdx[string(b)], i)
		}
	}

	keys := make([]key, 0, len(lines))
	for k := range lines {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(a, b int) bool { return lines[keys[a]][0] < lines[keys[b]][0] })
	for _, k := range keys {
		idx := lines[k]
		if len(idx) < 2 {
			continue
		}
		for _, i := range idx {
			var others []string
			for _, j := range idx {
				if j != i {
					others = append(others, strconv.Itoa(int(checks[j].line)))
				}
			}
			checks[i].add(k.field, importCodeDuplicateInFile, "Sama dengan baris "+strings.Join(others, ", ")+".")
		}
	}

	if len(numbers) > 0 {
		rows, err := t.q.EmployeesByNumbers(ctx, numbers)
		if err != nil {
			return fmt.Errorf("employee: numbers taken: %w", err)
		}
		for _, r := range rows {
			for _, i := range lines[key{httpapi.EmployeeImportFieldEmployeeNumber, r.Number}] {
				checks[i].add(httpapi.EmployeeImportFieldEmployeeNumber, httpapi.FieldCodeDuplicate, "Nomor karyawan sudah dipakai.")
			}
		}
	}
	if len(emails) > 0 {
		taken, err := t.q.EmailsTaken(ctx, emails)
		if err != nil {
			return fmt.Errorf("employee: emails taken: %w", err)
		}
		for _, e := range taken {
			for _, i := range lines[key{httpapi.EmployeeImportFieldEmail, e}] {
				checks[i].add(httpapi.EmployeeImportFieldEmail, httpapi.FieldCodeDuplicate, "Email sudah dipakai karyawan lain.")
			}
		}
	}
	if len(niks) > 0 {
		taken, err := t.q.NiksTaken(ctx, niks)
		if err != nil {
			return fmt.Errorf("employee: niks taken: %w", err)
		}
		for _, b := range taken {
			for _, i := range nikIdx[string(b)] {
				checks[i].add(httpapi.EmployeeImportFieldNik, httpapi.FieldCodeDuplicate, "NIK sudah terdaftar pada karyawan lain.")
			}
		}
	}
	if len(npwps) > 0 {
		taken, err := t.q.NpwpsTaken(ctx, npwps)
		if err != nil {
			return fmt.Errorf("employee: npwps taken: %w", err)
		}
		for _, b := range taken {
			for _, i := range npwpIdx[string(b)] {
				checks[i].add(httpapi.EmployeeImportFieldNpwp, httpapi.FieldCodeDuplicate, "NPWP sudah dipakai karyawan lain.")
			}
		}
	}
	return nil
}

// checkImportManagers resolves manager numbers: an active employee that
// already exists, or another row of the file with that employee number.
// A row whose in-file manager is invalid (or part of a reporting loop) is
// invalid too, repeated until nothing changes.
func checkImportManagers(ctx context.Context, t *txn, checks []rowCheck, managerCells []string) error {
	fm := httpapi.EmployeeImportFieldManagerEmployeeNumber
	byNumber := map[string]int{}
	for i := range checks {
		if n := checks[i].record.create.EmployeeNumber; n != nil {
			byNumber[strings.ToLower(*n)] = i
		}
	}
	var want []string
	for _, m := range managerCells {
		if m != "" {
			want = append(want, strings.ToLower(m))
		}
	}
	if len(want) == 0 {
		return nil
	}
	existing := map[string]employeedb.EmployeesByNumbersRow{}
	rows, err := t.q.EmployeesByNumbers(ctx, want)
	if err != nil {
		return fmt.Errorf("employee: managers: %w", err)
	}
	for _, r := range rows {
		existing[r.Number] = r
	}
	// parent[i] is the row index of i's in-file manager, -1 for none.
	parent := make([]int, len(checks))
	for i := range checks {
		parent[i] = -1
		m := strings.ToLower(managerCells[i])
		if m == "" {
			continue
		}
		own := checks[i].record.create.EmployeeNumber
		switch e, ok := existing[m]; {
		case own != nil && strings.ToLower(*own) == m:
			checks[i].add(fm, httpapi.FieldCodeInvalid, "Karyawan tidak bisa menjadi atasan dirinya sendiri.")
		case ok && e.Status != string(httpapi.EmployeeStatusActive):
			checks[i].add(fm, httpapi.FieldCodeInvalid, "Atasan harus karyawan aktif.")
		case ok:
			id := e.ID
			checks[i].record.create.Job.ManagerEmployeeID = &id
		default:
			j, inFile := byNumber[m]
			if !inFile {
				checks[i].add(fm, importCodeNotFound, "Atasan tidak ditemukan: bukan karyawan yang ada dan bukan baris lain di file ini.")
				continue
			}
			parent[i] = j
			checks[i].record.managerLine = checks[j].line
		}
	}
	// Reporting loops within the file.
	for i := range checks {
		seen := map[int]bool{}
		for j := parent[i]; j >= 0; j = parent[j] {
			if j == i {
				checks[i].add(fm, httpapi.FieldCodeInvalid, "Rantai atasan di file ini berputar.")
				break
			}
			if seen[j] {
				break
			}
			seen[j] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for i := range checks {
			j := parent[i]
			if j < 0 || len(checks[j].errs) == 0 || len(checks[i].errs) > 0 {
				continue
			}
			checks[i].add(fm, importCodeManagerInvalid,
				fmt.Sprintf("Baris atasan (baris %d) tidak valid, jadi baris ini juga tidak bisa disimpan.", checks[j].line))
			changed = true
		}
	}
	return nil
}

// commitOrder sorts valid records so an in-file manager comes before the
// rows reporting to it, otherwise in file order.
func commitOrder(recs []importRecord) []importRecord {
	byLine := map[int32]int{}
	for i, r := range recs {
		byLine[r.line] = i
	}
	depth := func(i int) int {
		d := 0
		for seen := map[int]bool{}; ; {
			l := recs[i].managerLine
			j, ok := byLine[l]
			if l == 0 || !ok || seen[j] {
				return d
			}
			seen[j] = true
			i, d = j, d+1
		}
	}
	out := slices.Clone(recs)
	depths := map[int32]int{}
	for i, r := range recs {
		depths[r.line] = depth(i)
	}
	sort.SliceStable(out, func(a, b int) bool {
		if depths[out[a].line] != depths[out[b].line] {
			return depths[out[a].line] < depths[out[b].line]
		}
		return out[a].line < out[b].line
	})
	return out
}
