package employee

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/employee/employeedb"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// Salaries are effective-dated rows of salary_assignments with the base
// salary sealed (decision #11: Super Admin and Payroll Admin only).
// Allowances (salary_assignment_items) arrive with HRIS-025.

func (s *Service) openSalary(t *txn, sealed []byte) (int64, error) {
	v, err := t.cipher.OpenString(fieldBaseSalary, sealed)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("employee: salary is not a whole rupiah: %w", err)
	}
	return n, nil
}

// minWageCheck compares salary (nil: none yet) with the minimum wage of
// the region of the branch of the job in force on day. The amount comes
// from rule_min_wages; while no amount applies (open question #23) the
// check is skipped and the status says why.
func minWageCheck(ctx context.Context, t *txn, employeeID uuid.UUID, on time.Time, salary *int64) (httpapi.MinWageCheck, error) {
	out := httpapi.MinWageCheck{}
	job, err := t.q.JobBranchOn(ctx, employeedb.JobBranchOnParams{EmployeeID: employeeID, Day: on})
	if isNoRows(err) {
		out.Status = httpapi.MinWageCheckStatusNoRegion
		out.Detail = "Karyawan belum punya jabatan, jadi cabang dan wilayah upah minimumnya belum diketahui. Pemeriksaan upah minimum dilewati."
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("employee: job branch: %w", err)
	}
	if job.MinWageRegionCode == nil {
		out.Status = httpapi.MinWageCheckStatusNoRegion
		out.Detail = fmt.Sprintf("Cabang %s belum punya wilayah upah minimum. Pemeriksaan upah minimum dilewati.", job.BranchName)
		return out, nil
	}
	out.RegionCode = job.MinWageRegionCode
	region, err := t.q.MinWageRegion(ctx, *job.MinWageRegionCode)
	if err != nil && !isNoRows(err) {
		return out, fmt.Errorf("employee: min wage region: %w", err)
	}
	regionName := *job.MinWageRegionCode
	if err == nil {
		regionName = region.Name
		out.RegionName = &region.Name
	}
	wage, err := t.q.MinWageOn(ctx, employeedb.MinWageOnParams{RegionCode: *job.MinWageRegionCode, Day: on})
	if isNoRows(err) {
		out.Status = httpapi.MinWageCheckStatusUnavailable
		out.Detail = fmt.Sprintf("Nominal upah minimum %s yang berlaku pada %s belum tersedia. Pemeriksaan upah minimum dilewati.",
			regionName, formatDate(on))
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("employee: min wage: %w", err)
	}
	amount := wage.Amount
	out.Amount = &amount
	out.EffectiveFrom = apiDatePtr(&wage.EffectiveFrom)
	switch {
	case salary == nil:
		out.Status = httpapi.MinWageCheckStatusNoSalary
		out.Detail = fmt.Sprintf("Upah minimum %s %s. Gaji belum diatur.", regionName, formatRupiah(amount))
	case *salary < amount:
		out.Status = httpapi.MinWageCheckStatusBelow
		out.Detail = fmt.Sprintf("Gaji pokok %s di bawah upah minimum %s %s.", formatRupiah(*salary), regionName, formatRupiah(amount))
	default:
		out.Status = httpapi.MinWageCheckStatusOk
		out.Detail = fmt.Sprintf("Gaji pokok tidak di bawah upah minimum %s %s.", regionName, formatRupiah(amount))
	}
	return out, nil
}

func salaryOut(r employeedb.ListSalariesRow, amount int64) httpapi.SalaryAssignment {
	return httpapi.SalaryAssignment{
		ID: r.ID, EffectiveFrom: apiDate(r.EffectiveFrom), BaseSalary: amount,
		BelowMinWageReason: r.BelowMinWageReason, IsCurrent: r.IsCurrent, CreatedAt: r.CreatedAt,
	}
}

// GetSalary returns the salary in force, the history and the minimum-wage
// check of the salary in force today.
func (s *Service) GetSalary(ctx context.Context, c Caller, id uuid.UUID) (httpapi.EmployeeSalary, error) {
	out := httpapi.EmployeeSalary{History: []httpapi.SalaryAssignment{}}
	err := s.inTx(ctx, c, func(t *txn) error {
		if _, err := s.reach(ctx, t, c, rbac.EmployeeSalaryView, id); err != nil {
			return err
		}
		rows, err := t.q.ListSalaries(ctx, id)
		if err != nil {
			return fmt.Errorf("employee: salaries: %w", err)
		}
		var current *int64
		for _, r := range rows {
			amount, err := s.openSalary(t, r.BaseSalary)
			if err != nil {
				return err
			}
			a := salaryOut(r, amount)
			out.History = append(out.History, a)
			if r.IsCurrent {
				cur := a
				out.Current = &cur
				current = &amount
			}
		}
		out.MinWage, err = minWageCheck(ctx, t, id, t.today, current)
		return err
	})
	return out, err
}

// salarySnapshot is the audit view of a salary row: never the amount.
type salarySnapshot struct {
	EffectiveFrom      string  `json:"effective_from"`
	BelowMinWage       bool    `json:"below_min_wage"`
	BelowMinWageReason *string `json:"below_min_wage_reason,omitempty"`
}

// CreateSalary adds a salary row from effective_from. Below the minimum
// wage it needs a reason (422 below_min_wage without one).
func (s *Service) CreateSalary(ctx context.Context, c Caller, id uuid.UUID, in httpapi.SalaryAssignmentCreate) (httpapi.SalaryAssignmentResult, error) {
	var out httpapi.SalaryAssignmentResult
	err := s.inTx(ctx, c, func(t *txn) error {
		pl, err := s.reach(ctx, t, c, rbac.EmployeeSalaryManage, id)
		if err != nil {
			return err
		}
		out, err = s.createSalaryIn(ctx, t, c, id, pl.JoinDate, in)
		return err
	})
	return out, err
}

// createSalaryIn adds a salary row inside t for an employee who joined on
// joinDate, with the minimum-wage check and its audit entry.
func (s *Service) createSalaryIn(ctx context.Context, t *txn, c Caller, id uuid.UUID, joinDate time.Time, in httpapi.SalaryAssignmentCreate) (httpapi.SalaryAssignmentResult, error) {
	out := httpapi.SalaryAssignmentResult{Warnings: []httpapi.EmployeeWarning{}}
	from := day(in.EffectiveFrom)
	var reason *string
	if in.BelowMinWageReason != nil {
		if r := strings.TrimSpace(*in.BelowMinWageReason); r != "" {
			reason = &r
		}
	}
	var errs []httpapi.FieldError
	if in.BaseSalary < 1 {
		errs = append(errs, fieldError("base_salary", httpapi.FieldCodeInvalid, "Gaji pokok harus lebih dari 0."))
	}
	if from.Before(joinDate) {
		errs = append(errs, fieldError("effective_from", httpapi.FieldCodeInvalid,
			"Tanggal berlaku tidak boleh sebelum tanggal masuk ("+formatDate(joinDate)+")."))
	}
	taken, err := t.q.SalaryDateTaken(ctx, employeedb.SalaryDateTakenParams{EmployeeID: id, EffectiveFrom: from})
	if err != nil {
		return out, fmt.Errorf("employee: salary date: %w", err)
	}
	if taken {
		errs = append(errs, duplicate("effective_from", "Sudah ada gaji yang berlaku pada tanggal ini."))
	}
	if len(errs) > 0 {
		return out, invalid(errs...)
	}
	salary := in.BaseSalary
	check, err := minWageCheck(ctx, t, id, from, &salary)
	if err != nil {
		return out, err
	}
	out.MinWage = check
	switch check.Status {
	case httpapi.MinWageCheckStatusBelow:
		if reason == nil {
			e := httpapi.NewValidationError(fieldError("below_min_wage_reason", FieldCodeBelowMinWage,
				check.Detail+" Isi alasan untuk tetap menyimpan."))
			e.Extensions = map[string]any{"min_wage": check}
			return out, e
		}
		out.Warnings = append(out.Warnings, httpapi.EmployeeWarning{
			Code: httpapi.EmployeeWarningCodeBelowMinWage, Message: check.Detail + " Alasan: " + *reason,
		})
	case httpapi.MinWageCheckStatusUnavailable, httpapi.MinWageCheckStatusNoRegion:
		out.Warnings = append(out.Warnings, httpapi.EmployeeWarning{
			Code: httpapi.EmployeeWarningCodeMinWageUnavailable, Message: check.Detail,
		})
	}
	if check.Status != httpapi.MinWageCheckStatusBelow {
		// The reason belongs to a salary below the minimum wage only.
		reason = nil
	}
	sealed, err := t.cipher.SealString(fieldBaseSalary, strconv.FormatInt(salary, 10))
	if err != nil {
		return out, err
	}
	row, err := t.q.InsertSalary(ctx, employeedb.InsertSalaryParams{
		TenantID: c.Tenant.ID, EmployeeID: id, EffectiveFrom: from, BaseSalary: sealed,
		BelowMinWageReason: reason, CreatedBy: c.createdBy(),
	})
	if err != nil {
		if uniqueViolation(err) != "" {
			return out, invalid(duplicate("effective_from", "Sudah ada gaji yang berlaku pada tanggal ini."))
		}
		return out, fmt.Errorf("employee: insert salary: %w", err)
	}
	if err := writeAudit(ctx, t, c, id, audit.Entry{
		Action: ActionSalaryCreate, EntityType: auditEntitySalary, EntityID: row.ID,
		After: salarySnapshot{
			EffectiveFrom: from.Format(time.DateOnly), BelowMinWage: check.Status == httpapi.MinWageCheckStatusBelow,
			BelowMinWageReason: reason,
		},
	}); err != nil {
		return out, err
	}
	rows, err := t.q.ListSalaries(ctx, id)
	if err != nil {
		return out, fmt.Errorf("employee: salaries: %w", err)
	}
	for _, r := range rows {
		if r.ID == row.ID {
			out.Assignment = salaryOut(r, salary)
		}
	}
	return out, nil
}
