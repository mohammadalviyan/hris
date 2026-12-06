package org

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/org/orgdb"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// departmentRow is a departments row as the queries return it.
type departmentRow = orgdb.ListDepartmentsRow

const departmentNotFound = "Departemen tidak ditemukan."

var depthMessage = fmt.Sprintf("Departemen paling dalam %d tingkat.", MaxDepartmentDepth)

// ListDepartments returns every department of the tenant (a reference
// list), flat with parent_id.
func (s *Service) ListDepartments(ctx context.Context, c Caller) ([]httpapi.Department, error) {
	out := []httpapi.Department{}
	err := s.inTx(ctx, c, func(_ pgx.Tx, q *orgdb.Queries) error {
		rows, err := q.ListDepartments(ctx)
		if err != nil {
			return fmt.Errorf("org: list departments: %w", err)
		}
		for _, r := range rows {
			out = append(out, departmentOut(r))
		}
		return nil
	})
	return out, err
}

// CreateDepartment adds a department, top-level or under parent_id.
func (s *Service) CreateDepartment(ctx context.Context, c Caller, in httpapi.DepartmentCreate) (httpapi.Department, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return httpapi.Department{}, invalid(required("name"))
	}
	var out httpapi.Department
	err := s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		if err := q.LockDepartmentTree(ctx, c.Tenant.ID); err != nil {
			return fmt.Errorf("org: lock departments: %w", err)
		}
		if in.ParentID != nil {
			if fe, err := checkParent(ctx, q, *in.ParentID, 0); err != nil {
				return err
			} else if fe != nil {
				return invalid(*fe)
			}
		}
		id, err := q.CreateDepartment(ctx, orgdb.CreateDepartmentParams{
			TenantID: c.Tenant.ID, ParentID: in.ParentID, Name: name,
			CostCenter: trimmedOrNil(in.CostCenter), CreatedBy: c.createdBy(),
		})
		if err != nil {
			return departmentWriteError(err)
		}
		out = httpapi.Department{ID: id, ParentID: in.ParentID, Name: name, CostCenter: trimmedOrNil(in.CostCenter)}
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionDepartmentCreate, EntityType: "department", EntityID: id, After: departmentSnapshot(out),
		})
	})
	return out, err
}

// UpdateDepartment renames, moves or re-codes a department. Moving under
// itself or a descendant, or deeper than MaxDepartmentDepth, is refused.
func (s *Service) UpdateDepartment(ctx context.Context, c Caller, id uuid.UUID, in httpapi.DepartmentUpdate) (httpapi.Department, error) {
	var name string
	if in.Name != nil {
		if name = strings.TrimSpace(*in.Name); name == "" {
			return httpapi.Department{}, invalid(required("name"))
		}
	}
	var out httpapi.Department
	err := s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		if err := q.LockDepartmentTree(ctx, c.Tenant.ID); err != nil {
			return fmt.Errorf("org: lock departments: %w", err)
		}
		cur, err := q.GetDepartmentForUpdate(ctx, id)
		if isNoRows(err) {
			return httpapi.NewNotFoundError(departmentNotFound)
		}
		if err != nil {
			return fmt.Errorf("org: lock department: %w", err)
		}
		before := departmentOut(departmentRow(cur))
		after := before
		if in.Name != nil {
			after.Name = name
		}
		after.CostCenter = patchString(in.CostCenter, after.CostCenter)
		if in.ParentID.IsSpecified() {
			after.ParentID = nullablePtr(in.ParentID)
			if after.ParentID != nil && (before.ParentID == nil || *after.ParentID != *before.ParentID) {
				if fe, err := s.checkMove(ctx, q, id, *after.ParentID); err != nil {
					return err
				} else if fe != nil {
					return invalid(*fe)
				}
			}
		}
		if err := q.UpdateDepartment(ctx, orgdb.UpdateDepartmentParams{
			ID: id, ParentID: after.ParentID, Name: after.Name, CostCenter: after.CostCenter,
		}); err != nil {
			return departmentWriteError(err)
		}
		out = after
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionDepartmentUpdate, EntityType: "department", EntityID: id,
			Before: departmentSnapshot(before), After: departmentSnapshot(after),
		})
	})
	return out, err
}

// checkMove checks that department id may sit under parent: parent is not
// id or one of its descendants, and the moved subtree stays within
// MaxDepartmentDepth.
func (s *Service) checkMove(ctx context.Context, q *orgdb.Queries, id, parent uuid.UUID) (*httpapi.FieldError, error) {
	subtree, err := q.DepartmentSubtree(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("org: department subtree: %w", err)
	}
	height := 0
	for _, d := range subtree {
		if d.ID == parent {
			fe := fieldError("parent_id", httpapi.FieldCodeInvalid, "Induk tidak boleh departemen ini sendiri atau turunannya.")
			return &fe, nil
		}
		height = max(height, int(d.Level))
	}
	return checkParent(ctx, q, parent, height)
}

// checkParent checks that parent exists and that a department with height
// levels below it fits under parent within MaxDepartmentDepth.
func checkParent(ctx context.Context, q *orgdb.Queries, parent uuid.UUID, height int) (*httpapi.FieldError, error) {
	if _, err := q.GetDepartment(ctx, parent); isNoRows(err) {
		fe := fieldError("parent_id", httpapi.FieldCodeInvalid, "Departemen induk tidak ditemukan.")
		return &fe, nil
	} else if err != nil {
		return nil, fmt.Errorf("org: get parent department: %w", err)
	}
	depth, err := q.DepartmentDepth(ctx, parent)
	if err != nil {
		return nil, fmt.Errorf("org: department depth: %w", err)
	}
	if int(depth)+1+height > MaxDepartmentDepth {
		fe := fieldError("parent_id", httpapi.FieldCodeInvalid, depthMessage)
		return &fe, nil
	}
	return nil, nil
}

// DeleteDepartment removes a department without active employees,
// subdepartments or positions; otherwise 409 says which.
func (s *Service) DeleteDepartment(ctx context.Context, c Caller, id uuid.UUID) error {
	return s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		if err := q.LockDepartmentTree(ctx, c.Tenant.ID); err != nil {
			return fmt.Errorf("org: lock departments: %w", err)
		}
		cur, err := q.GetDepartmentForUpdate(ctx, id)
		if isNoRows(err) {
			return httpapi.NewNotFoundError(departmentNotFound)
		}
		if err != nil {
			return fmt.Errorf("org: lock department: %w", err)
		}
		n, err := s.employees.ActiveInDepartment(ctx, tx, id)
		if err != nil {
			return fmt.Errorf("org: count employees of department: %w", err)
		}
		if n > 0 {
			return httpapi.NewConflictError(fmt.Sprintf(
				"Departemen %s masih punya %d karyawan aktif. Pindahkan mereka ke departemen lain sebelum menghapus.", cur.Name, n))
		}
		children, err := q.CountChildDepartments(ctx, &id)
		if err != nil {
			return fmt.Errorf("org: count subdepartments: %w", err)
		}
		if children > 0 {
			return httpapi.NewConflictError(fmt.Sprintf(
				"Departemen %s masih punya %d subdepartemen. Pindahkan atau hapus subdepartemen itu dulu.", cur.Name, children))
		}
		positions, err := q.CountDepartmentPositions(ctx, &id)
		if err != nil {
			return fmt.Errorf("org: count positions: %w", err)
		}
		if positions > 0 {
			return httpapi.NewConflictError(fmt.Sprintf(
				"Departemen %s masih dipakai %d jabatan. Pindahkan atau hapus jabatan itu dulu.", cur.Name, positions))
		}
		scopes, err := q.DeleteUserScopesOf(ctx, orgdb.DeleteUserScopesOfParams{ScopeType: string(rbac.ScopeDepartment), ScopeID: id})
		if err != nil {
			return fmt.Errorf("org: delete scopes of department: %w", err)
		}
		if _, err := q.DeleteDepartment(ctx, id); err != nil {
			if isStillReferenced(err) {
				return inUse("Departemen " + cur.Name)
			}
			return fmt.Errorf("org: delete department: %w", err)
		}
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionDepartmentDelete, EntityType: "department", EntityID: id,
			Before: departmentSnapshot(departmentOut(departmentRow(cur))), After: map[string]any{"user_scopes_removed": scopes},
		})
	})
}

func departmentWriteError(err error) error {
	if code, constraint := pgError(err); code == sqlStateUniqueViolation && constraint == "departments_parent_name_key" {
		return invalid(fieldError("name", httpapi.FieldCodeDuplicate, "Nama departemen sudah dipakai di tingkat yang sama."))
	}
	return fmt.Errorf("org: write department: %w", err)
}

func departmentOut(r departmentRow) httpapi.Department {
	return httpapi.Department{ID: r.ID, ParentID: r.ParentID, Name: r.Name, CostCenter: r.CostCenter}
}

func departmentSnapshot(d httpapi.Department) map[string]any {
	return map[string]any{"name": d.Name, "parent_id": d.ParentID, "cost_center": d.CostCenter}
}
