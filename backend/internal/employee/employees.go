package employee

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/employee/employeedb"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// employeeSnapshot is the masked audit view of an employee.
type employeeSnapshot struct {
	EmployeeNumber string  `json:"employee_number"`
	FullName       string  `json:"full_name"`
	NikMasked      string  `json:"nik_masked"`
	Email          string  `json:"email"`
	BirthPlace     *string `json:"birth_place,omitempty"`
	BirthDate      *string `json:"birth_date,omitempty"`
	Gender         *string `json:"gender,omitempty"`
	Religion       *string `json:"religion,omitempty"`
	MaritalStatus  *string `json:"marital_status,omitempty"`
	Phone          *string `json:"phone,omitempty"`
	Address        *string `json:"address,omitempty"`
	HasPhoto       bool    `json:"has_photo"`
	JoinDate       string  `json:"join_date"`
	Status         string  `json:"status"`
	EndDate        *string `json:"end_date,omitempty"`
	EndReason      *string `json:"end_reason,omitempty"`
}

func snapshot(e employeedb.Employee, nik string) employeeSnapshot {
	ds := func(t *time.Time) *string {
		if t == nil {
			return nil
		}
		return strPtr(t.Format(time.DateOnly))
	}
	return employeeSnapshot{
		EmployeeNumber: e.EmployeeNumber, FullName: e.FullName, NikMasked: maskID(nik), Email: e.Email,
		BirthPlace: e.BirthPlace, BirthDate: ds(e.BirthDate), Gender: e.Gender, Religion: e.Religion,
		MaritalStatus: e.MaritalStatus, Phone: e.Phone, Address: e.Address, HasPhoto: e.PhotoObjectKey != nil,
		JoinDate: e.JoinDate.Format(time.DateOnly), Status: e.Status, EndDate: ds(e.EndDate), EndReason: e.EndReason,
	}
}

// normalizeEmail trims and lower-cases: emails are unique without case.
func normalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// jobInput is a job to validate and insert.
type jobInput struct {
	EffectiveFrom time.Time
	EntityID      uuid.UUID
	BranchID      uuid.UUID
	DepartmentID  *uuid.UUID
	PositionID    *uuid.UUID
	GradeID       *uuid.UUID
	ManagerID     *uuid.UUID
	WorkPattern   string
}

// validateJob checks the references of a job: the branch belongs to the
// entity, the position fits the department, the manager is another active
// employee and no reporting loop forms. Fields are reported under prefix
// ("job." for POST /employees, "" for POST /jobs). employeeID is nil for a
// new employee.
func validateJob(ctx context.Context, t *txn, prefix string, in jobInput, employeeID *uuid.UUID) ([]httpapi.FieldError, error) {
	var errs []httpapi.FieldError
	ok, err := t.q.EntityExists(ctx, in.EntityID)
	if err != nil {
		return nil, fmt.Errorf("employee: entity: %w", err)
	}
	if !ok {
		errs = append(errs, fieldError(prefix+"entity_id", httpapi.FieldCodeInvalid, "Entitas tidak ditemukan."))
	}
	branchEntity, err := t.q.BranchEntity(ctx, in.BranchID)
	switch {
	case isNoRows(err):
		errs = append(errs, fieldError(prefix+"branch_id", httpapi.FieldCodeInvalid, "Cabang tidak ditemukan."))
	case err != nil:
		return nil, fmt.Errorf("employee: branch: %w", err)
	case ok && branchEntity != in.EntityID:
		errs = append(errs, fieldError(prefix+"branch_id", httpapi.FieldCodeInvalid, "Cabang ini bukan milik entitas yang dipilih."))
	}
	if in.DepartmentID != nil {
		found, err := t.q.DepartmentExists(ctx, *in.DepartmentID)
		if err != nil {
			return nil, fmt.Errorf("employee: department: %w", err)
		}
		if !found {
			errs = append(errs, fieldError(prefix+"department_id", httpapi.FieldCodeInvalid, "Departemen tidak ditemukan."))
		}
	}
	if in.PositionID != nil {
		posDept, err := t.q.PositionDepartment(ctx, *in.PositionID)
		switch {
		case isNoRows(err):
			errs = append(errs, fieldError(prefix+"position_id", httpapi.FieldCodeInvalid, "Jabatan tidak ditemukan."))
		case err != nil:
			return nil, fmt.Errorf("employee: position: %w", err)
		case posDept != nil && (in.DepartmentID == nil || *posDept != *in.DepartmentID):
			errs = append(errs, fieldError(prefix+"position_id", httpapi.FieldCodeInvalid, "Jabatan ini milik departemen lain."))
		}
	}
	if in.GradeID != nil {
		found, err := t.q.GradeExists(ctx, *in.GradeID)
		if err != nil {
			return nil, fmt.Errorf("employee: grade: %w", err)
		}
		if !found {
			errs = append(errs, fieldError(prefix+"grade_id", httpapi.FieldCodeInvalid, "Grade tidak ditemukan."))
		}
	}
	if in.ManagerID != nil {
		field := prefix + "manager_employee_id"
		mgr, err := t.q.GetEmployee(ctx, *in.ManagerID)
		switch {
		case isNoRows(err):
			errs = append(errs, fieldError(field, httpapi.FieldCodeInvalid, "Atasan tidak ditemukan."))
		case err != nil:
			return nil, fmt.Errorf("employee: manager: %w", err)
		case employeeID != nil && mgr.ID == *employeeID:
			errs = append(errs, fieldError(field, httpapi.FieldCodeInvalid, "Karyawan tidak bisa menjadi atasan dirinya sendiri."))
		case mgr.Status != string(httpapi.EmployeeStatusActive):
			errs = append(errs, fieldError(field, httpapi.FieldCodeInvalid, "Atasan harus karyawan aktif."))
		case employeeID != nil:
			loop, err := t.q.ManagerChainReaches(ctx, employeedb.ManagerChainReachesParams{Start: mgr.ID, Target: *employeeID})
			if err != nil {
				return nil, fmt.Errorf("employee: manager chain: %w", err)
			}
			if loop {
				errs = append(errs, fieldError(field, httpapi.FieldCodeInvalid, "Atasan ini melapor (langsung atau tidak) kepada karyawan ini."))
			}
		}
	}
	return errs, nil
}

// outOfScope reports the placement fields of a job the caller's manage
// filter does not reach.
func outOfScope(c Caller, prefix string, in jobInput) []httpapi.FieldError {
	row := rbac.Row{EntityID: in.EntityID, BranchID: in.BranchID, DepartmentID: deref(in.DepartmentID)}
	if c.Subject.Filter(rbac.EmployeesManage).Allows(row) {
		return nil
	}
	msg := "Di luar lingkup data Anda."
	errs := []httpapi.FieldError{
		fieldError(prefix+"entity_id", httpapi.FieldCodeInvalid, msg),
		fieldError(prefix+"branch_id", httpapi.FieldCodeInvalid, msg),
	}
	if in.DepartmentID != nil {
		errs = append(errs, fieldError(prefix+"department_id", httpapi.FieldCodeInvalid, msg))
	}
	return errs
}

func (s *Service) insertJob(ctx context.Context, t *txn, c Caller, employeeID uuid.UUID, in jobInput) (uuid.UUID, error) {
	id, err := t.q.InsertJob(ctx, employeedb.InsertJobParams{
		TenantID: c.Tenant.ID, EmployeeID: employeeID, EffectiveFrom: in.EffectiveFrom,
		EntityID: in.EntityID, BranchID: in.BranchID, DepartmentID: in.DepartmentID, PositionID: in.PositionID,
		GradeID: in.GradeID, ManagerEmployeeID: in.ManagerID, WorkPattern: in.WorkPattern, CreatedBy: c.createdBy(),
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("employee: insert job: %w", err)
	}
	return id, nil
}

// uniqueness checks employee number, email and NIK against other
// employees (except, uuid.Nil for a new one).
func uniqueness(ctx context.Context, t *txn, except uuid.UUID, number *string, email *string, nikBidx []byte) ([]httpapi.FieldError, error) {
	var errs []httpapi.FieldError
	if number != nil {
		taken, err := t.q.EmployeeNumberTaken(ctx, employeedb.EmployeeNumberTakenParams{EmployeeNumber: *number, ExceptID: except})
		if err != nil {
			return nil, fmt.Errorf("employee: number taken: %w", err)
		}
		if taken {
			errs = append(errs, duplicate("employee_number", "Nomor karyawan sudah dipakai."))
		}
	}
	if email != nil {
		taken, err := t.q.EmailTaken(ctx, employeedb.EmailTakenParams{Email: *email, ExceptID: except})
		if err != nil {
			return nil, fmt.Errorf("employee: email taken: %w", err)
		}
		if taken {
			errs = append(errs, duplicate("email", "Email sudah dipakai karyawan lain."))
		}
	}
	if nikBidx != nil {
		taken, err := t.q.NikTaken(ctx, employeedb.NikTakenParams{NikBidx: nikBidx, ExceptID: except})
		if err != nil {
			return nil, fmt.Errorf("employee: nik taken: %w", err)
		}
		if taken {
			errs = append(errs, duplicate("nik", "NIK sudah terdaftar pada karyawan lain."))
		}
	}
	return errs, nil
}

// uniqueFieldOf maps a unique index to the field it guards, for races the
// checks above did not see.
func uniqueFieldOf(constraint string) (httpapi.FieldError, bool) {
	switch constraint {
	case "employees_number_key":
		return duplicate("employee_number", "Nomor karyawan sudah dipakai."), true
	case "employees_email_key":
		return duplicate("email", "Email sudah dipakai karyawan lain."), true
	case "employees_nik_bidx_key":
		return duplicate("nik", "NIK sudah terdaftar pada karyawan lain."), true
	}
	return httpapi.FieldError{}, false
}

// CreateEmployee adds an employee with the first job (from join_date) and
// the first contract, without salary.
func (s *Service) CreateEmployee(ctx context.Context, c Caller, in httpapi.EmployeeCreate) (httpapi.EmployeeDetail, error) {
	var out httpapi.EmployeeDetail
	err := s.inTx(ctx, c, func(t *txn) error {
		e, err := s.createEmployeeIn(ctx, t, c, in)
		if err != nil {
			return err
		}
		pl, err := t.q.EmployeePlacement(ctx, e.ID)
		if err != nil {
			return fmt.Errorf("employee: placement: %w", err)
		}
		out, err = s.detail(ctx, t, c, e, pl)
		return err
	})
	return out, err
}

// createEmployeeIn validates and inserts an employee with the first job
// and contract inside t, and writes the employee.create audit entry. It is
// the one path behind POST /employees and the CSV import commit.
func (s *Service) createEmployeeIn(ctx context.Context, t *txn, c Caller, in httpapi.EmployeeCreate) (employeedb.Employee, error) {
	joinDate := day(in.JoinDate)
	email := normalizeEmail(string(in.Email))
	job := jobInput{
		EffectiveFrom: joinDate, EntityID: in.Job.EntityID, BranchID: in.Job.BranchID,
		DepartmentID: in.Job.DepartmentID, PositionID: in.Job.PositionID, GradeID: in.Job.GradeID,
		ManagerID: in.Job.ManagerEmployeeID, WorkPattern: string(in.Job.WorkPattern),
	}
	contract := contractInput{
		Type: string(in.Contract.Type), StartDate: day(in.Contract.StartDate), EndDate: dayPtr(in.Contract.EndDate),
	}
	var none employeedb.Employee
	var errs []httpapi.FieldError
	if strings.TrimSpace(in.FullName) == "" {
		errs = append(errs, required("full_name"))
	}
	if in.BirthDate != nil && day(*in.BirthDate).After(t.today) {
		errs = append(errs, fieldError("birth_date", httpapi.FieldCodeInvalid, "Tanggal lahir tidak boleh di masa depan."))
	}
	errs = append(errs, outOfScope(c, "job.", job)...)
	jobErrs, err := validateJob(ctx, t, "job.", job, nil)
	if err != nil {
		return none, err
	}
	errs = append(errs, jobErrs...)
	errs = append(errs, contract.validate("contract.")...)
	if contract.StartDate.Before(joinDate) {
		errs = append(errs, fieldError("contract.start_date", httpapi.FieldCodeInvalid, "Kontrak tidak boleh mulai sebelum tanggal masuk."))
	}
	if in.Contract.DocumentObjectKey != nil {
		errs = append(errs, fieldError("contract.document_object_key", httpapi.FieldCodeInvalid,
			"Unggah dokumen kontrak setelah karyawan disimpan."))
	}

	nikBidx := t.cipher.BlindIndex(fieldNIK, []byte(in.Nik))
	var number *string
	if in.EmployeeNumber != nil {
		number = in.EmployeeNumber
	}
	uerrs, err := uniqueness(ctx, t, uuid.Nil, number, &email, nikBidx)
	if err != nil {
		return none, err
	}
	errs = append(errs, uerrs...)
	if len(errs) > 0 {
		return none, invalid(errs...)
	}

	if number == nil {
		// Serialize numbering per tenant so two creates do not pick the
		// same next number.
		if err := t.q.LockEmployeeNumbers(ctx, c.Tenant.ID); err != nil {
			return none, fmt.Errorf("employee: lock numbers: %w", err)
		}
		next, err := t.q.NextEmployeeNumber(ctx)
		if err != nil {
			return none, fmt.Errorf("employee: next number: %w", err)
		}
		number = strPtr(fmt.Sprintf("%05d", next))
	}
	nik, err := t.cipher.SealString(fieldNIK, in.Nik)
	if err != nil {
		return none, err
	}
	id, err := t.q.InsertEmployee(ctx, employeedb.InsertEmployeeParams{
		TenantID: c.Tenant.ID, EmployeeNumber: *number, FullName: strings.TrimSpace(in.FullName),
		Nik: nik, NikBidx: nikBidx, BirthPlace: in.BirthPlace, BirthDate: dayPtr(in.BirthDate),
		Gender: (*string)(in.Gender), Religion: (*string)(in.Religion), MaritalStatus: (*string)(in.MaritalStatus),
		Email: email, Phone: in.Phone, Address: in.Address, JoinDate: joinDate, CreatedBy: c.createdBy(),
	})
	if err != nil {
		if fe, ok := uniqueFieldOf(uniqueViolation(err)); ok {
			return none, invalid(fe)
		}
		return none, fmt.Errorf("employee: insert: %w", err)
	}
	if _, err := s.insertJob(ctx, t, c, id, job); err != nil {
		return none, err
	}
	if _, err := s.insertContract(ctx, t, c, id, contract); err != nil {
		return none, err
	}
	e, err := t.q.GetEmployee(ctx, id)
	if err != nil {
		return none, fmt.Errorf("employee: reload: %w", err)
	}
	if err := writeAudit(ctx, t, c, id, audit.Entry{
		Action: ActionCreate, EntityType: auditEntityEmployee, EntityID: id, After: snapshot(e, in.Nik),
	}); err != nil {
		return none, err
	}
	return e, nil
}

// GetEmployee returns one employee in the caller's employees.view reach.
func (s *Service) GetEmployee(ctx context.Context, c Caller, id uuid.UUID) (httpapi.EmployeeDetail, error) {
	var out httpapi.EmployeeDetail
	err := s.inTx(ctx, c, func(t *txn) error {
		pl, err := s.reach(ctx, t, c, rbac.EmployeesView, id)
		if err != nil {
			return err
		}
		e, err := t.q.GetEmployee(ctx, id)
		if err != nil {
			return fmt.Errorf("employee: get: %w", err)
		}
		out, err = s.detail(ctx, t, c, e, pl)
		return err
	})
	return out, err
}

// UpdateEmployee changes personal data, the photo or the status.
func (s *Service) UpdateEmployee(ctx context.Context, c Caller, id uuid.UUID, in httpapi.EmployeeUpdate) (httpapi.EmployeeDetail, error) {
	var out httpapi.EmployeeDetail
	err := s.inTx(ctx, c, func(t *txn) error {
		pl, err := s.reach(ctx, t, c, rbac.EmployeesManage, id)
		if err != nil {
			return err
		}
		e, err := t.q.GetEmployeeForUpdate(ctx, id)
		if err != nil {
			return fmt.Errorf("employee: get: %w", err)
		}
		oldNIK, err := t.cipher.OpenString(fieldNIK, e.Nik)
		if err != nil {
			return err
		}
		before := snapshot(e, oldNIK)
		nik := oldNIK
		var errs []httpapi.FieldError

		var number, email *string
		var nikBidx []byte
		if in.EmployeeNumber != nil && *in.EmployeeNumber != e.EmployeeNumber {
			number = in.EmployeeNumber
			e.EmployeeNumber = *in.EmployeeNumber
		}
		if in.FullName != nil {
			if strings.TrimSpace(*in.FullName) == "" {
				errs = append(errs, required("full_name"))
			}
			e.FullName = strings.TrimSpace(*in.FullName)
		}
		if in.Email != nil {
			v := normalizeEmail(string(*in.Email))
			if v != e.Email {
				email = &v
				e.Email = v
			}
		}
		if in.Nik != nil && *in.Nik != oldNIK {
			nik = *in.Nik
			nikBidx = t.cipher.BlindIndex(fieldNIK, []byte(nik))
			sealed, err := t.cipher.SealString(fieldNIK, nik)
			if err != nil {
				return err
			}
			e.Nik, e.NikBidx = sealed, nikBidx
		}
		applyString(&e.BirthPlace, in.BirthPlace.IsSpecified(), in.BirthPlace.IsNull(), in.BirthPlace)
		if in.BirthDate.IsSpecified() {
			e.BirthDate = nil
			if !in.BirthDate.IsNull() {
				d := day(in.BirthDate.MustGet())
				if d.After(t.today) {
					errs = append(errs, fieldError("birth_date", httpapi.FieldCodeInvalid, "Tanggal lahir tidak boleh di masa depan."))
				}
				e.BirthDate = &d
			}
		}
		applyString(&e.Gender, in.Gender.IsSpecified(), in.Gender.IsNull(), in.Gender)
		applyString(&e.Religion, in.Religion.IsSpecified(), in.Religion.IsNull(), in.Religion)
		applyString(&e.MaritalStatus, in.MaritalStatus.IsSpecified(), in.MaritalStatus.IsNull(), in.MaritalStatus)
		applyString(&e.Phone, in.Phone.IsSpecified(), in.Phone.IsNull(), in.Phone)
		applyString(&e.Address, in.Address.IsSpecified(), in.Address.IsNull(), in.Address)
		if in.PhotoObjectKey.IsSpecified() {
			if in.PhotoObjectKey.IsNull() {
				e.PhotoObjectKey = nil
			} else {
				key := in.PhotoObjectKey.MustGet()
				if e.PhotoObjectKey == nil || *e.PhotoObjectKey != key {
					if _, ferr, err := s.claimUpload(ctx, t, id, httpapi.UploadPurposePhoto, key, "photo_object_key"); err != nil {
						return err
					} else if ferr != nil {
						errs = append(errs, *ferr)
					}
					e.PhotoObjectKey = &key
				}
			}
		}
		if in.JoinDate != nil {
			jd := day(*in.JoinDate)
			earliest, err := t.q.EarliestDatedRow(ctx, id)
			if err != nil {
				return fmt.Errorf("employee: earliest row: %w", err)
			}
			if jd.After(earliest) {
				errs = append(errs, fieldError("join_date", httpapi.FieldCodeInvalid,
					"Tanggal masuk tidak boleh setelah tanggal berlaku jabatan atau gaji pertama ("+formatDate(earliest)+")."))
			}
			e.JoinDate = jd
		}
		if in.EndDate.IsSpecified() {
			e.EndDate = nil
			if !in.EndDate.IsNull() {
				d := day(in.EndDate.MustGet())
				e.EndDate = &d
			}
		}
		applyString(&e.EndReason, in.EndReason.IsSpecified(), in.EndReason.IsNull(), in.EndReason)
		if in.Status != nil {
			e.Status = string(*in.Status)
		}
		if e.Status == string(httpapi.EmployeeStatusActive) {
			if in.Status != nil && before.Status != e.Status {
				// Reactivated: the end of employment no longer applies.
				e.EndDate, e.EndReason = nil, nil
			} else if in.EndDate.IsSpecified() && !in.EndDate.IsNull() {
				errs = append(errs, fieldError("end_date", httpapi.FieldCodeInvalid, "Tanggal berhenti hanya untuk karyawan nonaktif."))
			}
		} else if e.EndDate == nil {
			errs = append(errs, fieldError("end_date", httpapi.FieldCodeRequired, "Wajib diisi saat menonaktifkan karyawan."))
		}
		if e.EndDate != nil && e.EndDate.Before(e.JoinDate) {
			errs = append(errs, fieldError("end_date", httpapi.FieldCodeInvalid, "Tanggal berhenti tidak boleh sebelum tanggal masuk."))
		}

		uerrs, err := uniqueness(ctx, t, id, number, email, nikBidx)
		if err != nil {
			return err
		}
		errs = append(errs, uerrs...)
		if len(errs) > 0 {
			return invalid(errs...)
		}
		err = t.q.UpdateEmployee(ctx, employeedb.UpdateEmployeeParams{
			ID: id, EmployeeNumber: e.EmployeeNumber, FullName: e.FullName, Nik: e.Nik, NikBidx: e.NikBidx,
			BirthPlace: e.BirthPlace, BirthDate: e.BirthDate, Gender: e.Gender, Religion: e.Religion,
			MaritalStatus: e.MaritalStatus, Email: e.Email, Phone: e.Phone, Address: e.Address,
			PhotoObjectKey: e.PhotoObjectKey, JoinDate: e.JoinDate, Status: e.Status, EndDate: e.EndDate, EndReason: e.EndReason,
		})
		if err != nil {
			if fe, ok := uniqueFieldOf(uniqueViolation(err)); ok {
				return invalid(fe)
			}
			return fmt.Errorf("employee: update: %w", err)
		}
		e, err = t.q.GetEmployee(ctx, id)
		if err != nil {
			return fmt.Errorf("employee: reload: %w", err)
		}
		if err := writeAudit(ctx, t, c, id, audit.Entry{
			Action: ActionUpdate, EntityType: auditEntityEmployee, EntityID: id, Before: before, After: snapshot(e, nik),
		}); err != nil {
			return err
		}
		out, err = s.detail(ctx, t, c, e, pl)
		return err
	})
	return out, err
}

// nullableString is the part of nullable.Nullable[string] applyString
// needs.
type nullableString interface{ MustGet() string }

func applyString(dst **string, specified, null bool, v nullableString) {
	if !specified {
		return
	}
	if null {
		*dst = nil
		return
	}
	s := v.MustGet()
	*dst = &s
}

// detail builds the K02 view of an employee for the caller.
func (s *Service) detail(ctx context.Context, t *txn, c Caller, e employeedb.Employee, pl employeedb.EmployeePlacementRow) (httpapi.EmployeeDetail, error) {
	nik, err := t.cipher.OpenString(fieldNIK, e.Nik)
	if err != nil {
		return httpapi.EmployeeDetail{}, err
	}
	out := httpapi.EmployeeDetail{
		ID: e.ID, EmployeeNumber: e.EmployeeNumber, FullName: e.FullName, NikMasked: maskID(nik),
		BirthPlace: e.BirthPlace, BirthDate: apiDatePtr(e.BirthDate),
		Gender: (*httpapi.Gender)(e.Gender), Religion: (*httpapi.Religion)(e.Religion),
		MaritalStatus: (*httpapi.MaritalStatus)(e.MaritalStatus), Email: httpapiEmail(e.Email),
		Phone: e.Phone, Address: e.Address, PhotoURL: s.photoURL(e.PhotoObjectKey),
		JoinDate: apiDate(e.JoinDate), Status: httpapi.EmployeeStatus(e.Status),
		EndDate: apiDatePtr(e.EndDate), EndReason: e.EndReason,
		MissingFields: []httpapi.EmployeeDetailMissingFields{}, Warnings: []httpapi.EmployeeWarning{},
		CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
		Access: httpapi.EmployeeAccess{
			Edit:           allows(c, rbac.EmployeesManage, pl),
			RevealIdentity: allows(c, rbac.EmployeeIdentityReveal, pl),
			ViewDocuments:  allows(c, rbac.EmployeeDocumentsView, pl),
			ViewSalary:     allows(c, rbac.EmployeeSalaryView, pl),
			ManageSalary:   allows(c, rbac.EmployeeSalaryManage, pl),
		},
	}

	jobs, err := t.q.ListJobs(ctx, e.ID)
	if err != nil {
		return out, fmt.Errorf("employee: jobs: %w", err)
	}
	for _, j := range jobs {
		if j.IsCurrent {
			job := jobOut(j)
			out.CurrentJob = &job
		}
	}
	contracts, err := t.q.ListContracts(ctx, e.ID)
	if err != nil {
		return out, fmt.Errorf("employee: contracts: %w", err)
	}
	for _, ct := range contracts {
		if ct.IsCurrent {
			co := contractOut(ct, t.today)
			out.CurrentContract = &co
		}
	}
	if e.Status == string(httpapi.EmployeeStatusActive) {
		out.Warnings = append(out.Warnings, contractWarnings(contracts, t.today)...)
		if s.face != nil {
			var branchID *uuid.UUID
			if out.CurrentJob != nil {
				branchID = &out.CurrentJob.Branch.ID
			}
			missing, err := s.face.FaceMissing(ctx, t.tx, e.ID, branchID)
			if err != nil {
				return out, fmt.Errorf("employee: face status: %w", err)
			}
			if missing {
				out.Warnings = append(out.Warnings, httpapi.EmployeeWarning{
					Code:    httpapi.EmployeeWarningCodeFaceNotEnrolled,
					Message: "Wajah belum didaftarkan. Karyawan belum bisa clock-in dengan verifikasi wajah.",
				})
			}
		}
	}

	if out.Access.ViewSalary {
		has, err := t.q.HasCurrentSalary(ctx, e.ID)
		if err != nil {
			return out, fmt.Errorf("employee: salary status: %w", err)
		}
		st := httpapi.SalaryStatusSet
		if !has {
			st = httpapi.SalaryStatusMissing
			if e.Status == string(httpapi.EmployeeStatusActive) {
				out.Warnings = append(out.Warnings, httpapi.EmployeeWarning{
					Code: httpapi.EmployeeWarningCodeSalaryMissing, Message: "Gaji belum diatur.",
				})
			}
		}
		out.SalaryStatus = &st
	}

	missing := func(f httpapi.EmployeeDetailMissingFields) { out.MissingFields = append(out.MissingFields, f) }
	if e.BirthDate == nil {
		missing(httpapi.EmployeeDetailMissingFieldsBirthDate)
	}
	if e.Gender == nil {
		missing(httpapi.EmployeeDetailMissingFieldsGender)
	}
	if e.MaritalStatus == nil {
		missing(httpapi.EmployeeDetailMissingFieldsMaritalStatus)
	}
	if e.Address == nil {
		missing(httpapi.EmployeeDetailMissingFieldsAddress)
	}
	if _, err := t.q.CurrentTaxProfile(ctx, employeedb.CurrentTaxProfileParams{EmployeeID: e.ID, Today: t.today}); isNoRows(err) {
		missing(httpapi.EmployeeDetailMissingFieldsTaxProfile)
	} else if err != nil {
		return out, fmt.Errorf("employee: tax profile: %w", err)
	}
	if _, err := t.q.GetBpjs(ctx, e.ID); isNoRows(err) {
		missing(httpapi.EmployeeDetailMissingFieldsBpjs)
	} else if err != nil {
		return out, fmt.Errorf("employee: bpjs: %w", err)
	}
	if has, err := t.q.HasPrimaryBankAccount(ctx, e.ID); err != nil {
		return out, fmt.Errorf("employee: bank account: %w", err)
	} else if !has {
		missing(httpapi.EmployeeDetailMissingFieldsBankAccount)
	}
	return out, nil
}

func (s *Service) photoURL(key *string) *string {
	if key == nil || s.store == nil {
		return nil
	}
	u, _, err := s.store.PresignGet(*key, "", photoTTL)
	if err != nil {
		return nil
	}
	return &u
}

func jobOut(j employeedb.ListJobsRow) httpapi.EmployeeJob {
	ref := func(id *uuid.UUID, name *string) *httpapi.OrgRef {
		if id == nil || name == nil {
			return nil
		}
		return &httpapi.OrgRef{ID: *id, Name: *name}
	}
	out := httpapi.EmployeeJob{
		ID: j.ID, EffectiveFrom: apiDate(j.EffectiveFrom),
		Entity:     httpapi.OrgRef{ID: j.EntityID, Name: j.EntityName},
		Branch:     httpapi.OrgRef{ID: j.BranchID, Name: j.BranchName},
		Department: ref(j.DepartmentID, j.DepartmentName), Position: ref(j.PositionID, j.PositionName),
		Grade: ref(j.GradeID, j.GradeName), WorkPattern: httpapi.WorkPattern(j.WorkPattern),
		IsCurrent: j.IsCurrent, CreatedAt: j.CreatedAt,
	}
	if j.ManagerEmployeeID != nil && j.ManagerName != nil && j.ManagerNumber != nil {
		out.Manager = &httpapi.EmployeeRef{ID: *j.ManagerEmployeeID, FullName: *j.ManagerName, EmployeeNumber: *j.ManagerNumber}
	}
	return out
}
