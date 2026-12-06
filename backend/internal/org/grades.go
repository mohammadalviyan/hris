package org

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/org/orgdb"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// gradeRow is a grades row as the queries return it.
type gradeRow = orgdb.ListGradesRow

const (
	gradeNotFound      = "Grade tidak ditemukan."
	noSalaryRangeRight = "Anda tidak berhak melihat atau mengatur rentang gaji grade. Rentang gaji diatur Super Admin atau Payroll Admin."
	noGradeNameRight   = "Anda tidak berhak mengubah nama grade. Nama grade diatur Super Admin atau HR Admin."
	salaryRangeOrder   = "Batas atas harus sama dengan atau lebih besar dari batas bawah."
)

// gradeRange is a grade's salary range in whole rupiah; nil bounds are
// unset.
type gradeRange struct{ min, max *int64 }

// ListGrades returns every grade of the tenant. The salary range is filled
// only for organization.grade_salary.view holders.
func (s *Service) ListGrades(ctx context.Context, c Caller) ([]httpapi.Grade, error) {
	showRange := c.Subject.Can(rbac.OrganizationGradeSalaryView)
	out := []httpapi.Grade{}
	err := s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		rows, err := q.ListGrades(ctx)
		if err != nil {
			return fmt.Errorf("org: list grades: %w", err)
		}
		var ciph *fieldcrypt.TenantCipher
		if showRange && len(rows) > 0 {
			if ciph, err = s.cipher(ctx, tx, c); err != nil {
				return err
			}
		}
		for _, r := range rows {
			g, err := gradeOut(ciph, r, showRange)
			if err != nil {
				return err
			}
			out = append(out, g)
		}
		return nil
	})
	return out, err
}

// CreateGrade adds a grade (organization.manage, by the operation rule).
// Sending a salary range needs organization.grade_salary.manage.
func (s *Service) CreateGrade(ctx context.Context, c Caller, in httpapi.GradeCreate) (httpapi.Grade, error) {
	if (in.SalaryMin != nil || in.SalaryMax != nil) && !c.Subject.Can(rbac.OrganizationGradeSalaryManage) {
		return httpapi.Grade{}, httpapi.NewForbiddenError(noSalaryRangeRight)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return httpapi.Grade{}, invalid(required("name"))
	}
	rng := gradeRange{min: in.SalaryMin, max: in.SalaryMax}
	if err := rng.check(); err != nil {
		return httpapi.Grade{}, err
	}
	var out httpapi.Grade
	err := s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		ciph, err := s.cipher(ctx, tx, c)
		if err != nil {
			return err
		}
		sealedMin, sealedMax, err := rng.seal(ciph)
		if err != nil {
			return err
		}
		id, err := q.CreateGrade(ctx, orgdb.CreateGradeParams{
			TenantID: c.Tenant.ID, Name: name, SalaryMin: sealedMin, SalaryMax: sealedMax, CreatedBy: c.createdBy(),
		})
		if err != nil {
			return gradeWriteError(err)
		}
		out = gradeView(id, name, rng, c.Subject.Can(rbac.OrganizationGradeSalaryView))
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionGradeCreate, EntityType: "grade", EntityID: id, After: gradeSnapshot(name, rng),
		})
	})
	return out, err
}

// UpdateGrade changes a grade field by field: the name needs
// organization.manage, the salary range organization.grade_salary.manage.
func (s *Service) UpdateGrade(ctx context.Context, c Caller, id uuid.UUID, in httpapi.GradeUpdate) (httpapi.Grade, error) {
	if in.Name != nil && !c.Subject.Can(rbac.OrganizationManage) {
		return httpapi.Grade{}, httpapi.NewForbiddenError(noGradeNameRight)
	}
	if (in.SalaryMin.IsSpecified() || in.SalaryMax.IsSpecified()) && !c.Subject.Can(rbac.OrganizationGradeSalaryManage) {
		return httpapi.Grade{}, httpapi.NewForbiddenError(noSalaryRangeRight)
	}
	var name string
	if in.Name != nil {
		if name = strings.TrimSpace(*in.Name); name == "" {
			return httpapi.Grade{}, invalid(required("name"))
		}
	}
	var out httpapi.Grade
	err := s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		cur, err := q.GetGradeForUpdate(ctx, id)
		if isNoRows(err) {
			return httpapi.NewNotFoundError(gradeNotFound)
		}
		if err != nil {
			return fmt.Errorf("org: lock grade: %w", err)
		}
		ciph, err := s.cipher(ctx, tx, c)
		if err != nil {
			return err
		}
		before, err := openRange(ciph, gradeRow(cur))
		if err != nil {
			return err
		}
		after := before
		if in.SalaryMin.IsSpecified() {
			after.min = nullablePtr(in.SalaryMin)
		}
		if in.SalaryMax.IsSpecified() {
			after.max = nullablePtr(in.SalaryMax)
		}
		if err := after.check(); err != nil {
			return err
		}
		newName := cur.Name
		if in.Name != nil {
			newName = name
		}
		sealedMin, sealedMax := cur.SalaryMin, cur.SalaryMax
		if in.SalaryMin.IsSpecified() || in.SalaryMax.IsSpecified() {
			if sealedMin, sealedMax, err = after.seal(ciph); err != nil {
				return err
			}
		}
		if err := q.UpdateGrade(ctx, orgdb.UpdateGradeParams{ID: id, Name: newName, SalaryMin: sealedMin, SalaryMax: sealedMax}); err != nil {
			return gradeWriteError(err)
		}
		out = gradeView(id, newName, after, c.Subject.Can(rbac.OrganizationGradeSalaryView))
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionGradeUpdate, EntityType: "grade", EntityID: id,
			Before: gradeSnapshot(cur.Name, before), After: gradeSnapshot(newName, after),
		})
	})
	return out, err
}

// DeleteGrade removes a grade no active employee uses.
func (s *Service) DeleteGrade(ctx context.Context, c Caller, id uuid.UUID) error {
	return s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		cur, err := q.GetGradeForUpdate(ctx, id)
		if isNoRows(err) {
			return httpapi.NewNotFoundError(gradeNotFound)
		}
		if err != nil {
			return fmt.Errorf("org: lock grade: %w", err)
		}
		n, err := s.employees.ActiveWithGrade(ctx, tx, id)
		if err != nil {
			return fmt.Errorf("org: count employees with grade: %w", err)
		}
		if n > 0 {
			return httpapi.NewConflictError(fmt.Sprintf(
				"Grade %s masih dipakai %d karyawan aktif. Ganti grade mereka sebelum menghapus.", cur.Name, n))
		}
		if _, err := q.DeleteGrade(ctx, id); err != nil {
			if isStillReferenced(err) {
				return inUse("Grade " + cur.Name)
			}
			return fmt.Errorf("org: delete grade: %w", err)
		}
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionGradeDelete, EntityType: "grade", EntityID: id,
			Before: map[string]any{"name": cur.Name, "salary_range_set": cur.SalaryMin != nil || cur.SalaryMax != nil},
		})
	})
}

func (r gradeRange) check() error {
	if r.min != nil && r.max != nil && *r.min > *r.max {
		return invalid(fieldError("salary_max", httpapi.FieldCodeTooSmall, salaryRangeOrder))
	}
	return nil
}

func (r gradeRange) seal(ciph *fieldcrypt.TenantCipher) (sealedMin, sealedMax []byte, err error) {
	if sealedMin, err = sealAmount(ciph, fieldGradeSalaryMin, r.min); err != nil {
		return nil, nil, err
	}
	if sealedMax, err = sealAmount(ciph, fieldGradeSalaryMax, r.max); err != nil {
		return nil, nil, err
	}
	return sealedMin, sealedMax, nil
}

func sealAmount(ciph *fieldcrypt.TenantCipher, field string, v *int64) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	b, err := ciph.SealString(field, strconv.FormatInt(*v, 10))
	if err != nil {
		return nil, fmt.Errorf("org: seal %s: %w", field, err)
	}
	return b, nil
}

func openAmount(ciph *fieldcrypt.TenantCipher, field string, sealed []byte) (*int64, error) {
	if sealed == nil {
		return nil, nil
	}
	s, err := ciph.OpenString(field, sealed)
	if err != nil {
		return nil, fmt.Errorf("org: open %s: %w", field, err)
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("org: parse %s: %w", field, err)
	}
	return &v, nil
}

func openRange(ciph *fieldcrypt.TenantCipher, r gradeRow) (gradeRange, error) {
	minV, err := openAmount(ciph, fieldGradeSalaryMin, r.SalaryMin)
	if err != nil {
		return gradeRange{}, err
	}
	maxV, err := openAmount(ciph, fieldGradeSalaryMax, r.SalaryMax)
	if err != nil {
		return gradeRange{}, err
	}
	return gradeRange{min: minV, max: maxV}, nil
}

// gradeOut builds the API grade; without showRange (or a cipher) the range
// stays hidden.
func gradeOut(ciph *fieldcrypt.TenantCipher, r gradeRow, showRange bool) (httpapi.Grade, error) {
	if !showRange || ciph == nil {
		return gradeView(r.ID, r.Name, gradeRange{}, false), nil
	}
	rng, err := openRange(ciph, r)
	if err != nil {
		return httpapi.Grade{}, err
	}
	return gradeView(r.ID, r.Name, rng, true), nil
}

func gradeView(id uuid.UUID, name string, r gradeRange, showRange bool) httpapi.Grade {
	g := httpapi.Grade{ID: id, Name: name, SalaryRangeHidden: !showRange}
	if showRange {
		g.SalaryMin, g.SalaryMax = r.min, r.max
	}
	return g
}

// gradeSnapshot is the audit view of a grade: no salary amounts (the audit
// log never holds salaries), only whether a range is set.
func gradeSnapshot(name string, r gradeRange) map[string]any {
	return map[string]any{"name": name, "salary_range_set": r.min != nil || r.max != nil}
}

func gradeWriteError(err error) error {
	if code, constraint := pgError(err); code == sqlStateUniqueViolation && constraint == "grades_name_key" {
		return invalid(fieldError("name", httpapi.FieldCodeDuplicate, "Nama grade sudah dipakai."))
	}
	return fmt.Errorf("org: write grade: %w", err)
}
