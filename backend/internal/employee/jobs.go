package employee

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/employee/employeedb"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// ListJobs returns the job history, newest first, with the job in force
// today marked.
func (s *Service) ListJobs(ctx context.Context, c Caller, id uuid.UUID) ([]httpapi.EmployeeJob, error) {
	out := []httpapi.EmployeeJob{}
	err := s.inTx(ctx, c, func(t *txn) error {
		if _, err := s.reach(ctx, t, c, rbac.EmployeesView, id); err != nil {
			return err
		}
		jobs, err := t.q.ListJobs(ctx, id)
		if err != nil {
			return fmt.Errorf("employee: jobs: %w", err)
		}
		for _, j := range jobs {
			out = append(out, jobOut(j))
		}
		return nil
	})
	return out, err
}

// jobSnapshot is the audit view of a job row.
type jobSnapshot struct {
	EffectiveFrom string     `json:"effective_from"`
	EntityID      uuid.UUID  `json:"entity_id"`
	BranchID      uuid.UUID  `json:"branch_id"`
	DepartmentID  *uuid.UUID `json:"department_id,omitempty"`
	PositionID    *uuid.UUID `json:"position_id,omitempty"`
	GradeID       *uuid.UUID `json:"grade_id,omitempty"`
	ManagerID     *uuid.UUID `json:"manager_employee_id,omitempty"`
	WorkPattern   string     `json:"work_pattern"`
}

// CreateJob adds a job row from effective_from (mutation, promotion or a
// new manager). Older rows stay as they are.
func (s *Service) CreateJob(ctx context.Context, c Caller, id uuid.UUID, in httpapi.EmployeeJobCreate) (httpapi.EmployeeJob, error) {
	var out httpapi.EmployeeJob
	job := jobInput{
		EffectiveFrom: day(in.EffectiveFrom), EntityID: in.EntityID, BranchID: in.BranchID,
		DepartmentID: in.DepartmentID, PositionID: in.PositionID, GradeID: in.GradeID,
		ManagerID: in.ManagerEmployeeID, WorkPattern: string(in.WorkPattern),
	}
	err := s.inTx(ctx, c, func(t *txn) error {
		pl, err := s.reach(ctx, t, c, rbac.EmployeesManage, id)
		if err != nil {
			return err
		}
		var errs []httpapi.FieldError
		if job.EffectiveFrom.Before(pl.JoinDate) {
			errs = append(errs, fieldError("effective_from", httpapi.FieldCodeInvalid,
				"Tanggal berlaku tidak boleh sebelum tanggal masuk ("+formatDate(pl.JoinDate)+")."))
		}
		taken, err := t.q.JobDateTaken(ctx, employeedb.JobDateTakenParams{EmployeeID: id, EffectiveFrom: job.EffectiveFrom})
		if err != nil {
			return fmt.Errorf("employee: job date: %w", err)
		}
		if taken {
			errs = append(errs, duplicate("effective_from", "Sudah ada jabatan yang berlaku pada tanggal ini."))
		}
		errs = append(errs, outOfScope(c, "", job)...)
		jerrs, err := validateJob(ctx, t, "", job, &id)
		if err != nil {
			return err
		}
		errs = append(errs, jerrs...)
		if len(errs) > 0 {
			return invalid(errs...)
		}
		// The job in force just before the new one, for the history diff.
		prior, err := priorJob(ctx, t, id, job.EffectiveFrom)
		if err != nil {
			return err
		}
		jobID, err := s.insertJob(ctx, t, c, id, job)
		if err != nil {
			if uniqueViolation(err) != "" {
				return invalid(duplicate("effective_from", "Sudah ada jabatan yang berlaku pada tanggal ini."))
			}
			return err
		}
		if err := writeAudit(ctx, t, c, id, audit.Entry{
			Action: ActionJobCreate, EntityType: auditEntityJob, EntityID: jobID, Before: prior,
			After: jobSnapshot{
				EffectiveFrom: job.EffectiveFrom.Format(time.DateOnly), EntityID: job.EntityID, BranchID: job.BranchID,
				DepartmentID: job.DepartmentID, PositionID: job.PositionID, GradeID: job.GradeID,
				ManagerID: job.ManagerID, WorkPattern: job.WorkPattern,
			},
		}); err != nil {
			return err
		}
		jobs, err := t.q.ListJobs(ctx, id)
		if err != nil {
			return fmt.Errorf("employee: jobs: %w", err)
		}
		for _, j := range jobs {
			if j.ID == jobID {
				out = jobOut(j)
			}
		}
		return nil
	})
	return out, err
}

// priorJob is the snapshot of the latest job starting before from, or an
// untyped nil (stored as NULL), audited as the "before" of a new job.
func priorJob(ctx context.Context, t *txn, id uuid.UUID, from time.Time) (any, error) {
	rows, err := t.q.ListJobs(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("employee: jobs: %w", err)
	}
	for _, r := range rows { // newest first
		if r.EffectiveFrom.Before(from) {
			return jobSnapshot{
				EffectiveFrom: r.EffectiveFrom.Format(time.DateOnly), EntityID: r.EntityID, BranchID: r.BranchID,
				DepartmentID: r.DepartmentID, PositionID: r.PositionID, GradeID: r.GradeID,
				ManagerID: r.ManagerEmployeeID, WorkPattern: r.WorkPattern,
			}, nil
		}
	}
	return nil, nil
}
