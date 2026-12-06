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
)

const positionNotFound = "Jabatan tidak ditemukan."

// ListPositions returns every position of the tenant (a reference list).
func (s *Service) ListPositions(ctx context.Context, c Caller) ([]httpapi.Position, error) {
	out := []httpapi.Position{}
	err := s.inTx(ctx, c, func(_ pgx.Tx, q *orgdb.Queries) error {
		rows, err := q.ListPositions(ctx)
		if err != nil {
			return fmt.Errorf("org: list positions: %w", err)
		}
		for _, r := range rows {
			out = append(out, httpapi.Position{ID: r.ID, DepartmentID: r.DepartmentID, Name: r.Name})
		}
		return nil
	})
	return out, err
}

// CreatePosition adds a position, optionally tied to a department.
func (s *Service) CreatePosition(ctx context.Context, c Caller, in httpapi.PositionCreate) (httpapi.Position, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return httpapi.Position{}, invalid(required("name"))
	}
	var out httpapi.Position
	err := s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		if err := checkDepartment(ctx, q, in.DepartmentID); err != nil {
			return err
		}
		id, err := q.CreatePosition(ctx, orgdb.CreatePositionParams{
			TenantID: c.Tenant.ID, DepartmentID: in.DepartmentID, Name: name, CreatedBy: c.createdBy(),
		})
		if err != nil {
			return positionWriteError(err)
		}
		out = httpapi.Position{ID: id, DepartmentID: in.DepartmentID, Name: name}
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionPositionCreate, EntityType: "position", EntityID: id, After: positionSnapshot(out),
		})
	})
	return out, err
}

// UpdatePosition renames a position or moves it to another department.
func (s *Service) UpdatePosition(ctx context.Context, c Caller, id uuid.UUID, in httpapi.PositionUpdate) (httpapi.Position, error) {
	var name string
	if in.Name != nil {
		if name = strings.TrimSpace(*in.Name); name == "" {
			return httpapi.Position{}, invalid(required("name"))
		}
	}
	var out httpapi.Position
	err := s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		cur, err := q.GetPositionForUpdate(ctx, id)
		if isNoRows(err) {
			return httpapi.NewNotFoundError(positionNotFound)
		}
		if err != nil {
			return fmt.Errorf("org: lock position: %w", err)
		}
		before := httpapi.Position{ID: cur.ID, DepartmentID: cur.DepartmentID, Name: cur.Name}
		after := before
		if in.Name != nil {
			after.Name = name
		}
		if in.DepartmentID.IsSpecified() {
			after.DepartmentID = nullablePtr(in.DepartmentID)
			if err := checkDepartment(ctx, q, after.DepartmentID); err != nil {
				return err
			}
		}
		if err := q.UpdatePosition(ctx, orgdb.UpdatePositionParams{ID: id, DepartmentID: after.DepartmentID, Name: after.Name}); err != nil {
			return positionWriteError(err)
		}
		out = after
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionPositionUpdate, EntityType: "position", EntityID: id,
			Before: positionSnapshot(before), After: positionSnapshot(after),
		})
	})
	return out, err
}

// DeletePosition removes a position no active employee holds.
func (s *Service) DeletePosition(ctx context.Context, c Caller, id uuid.UUID) error {
	return s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		cur, err := q.GetPositionForUpdate(ctx, id)
		if isNoRows(err) {
			return httpapi.NewNotFoundError(positionNotFound)
		}
		if err != nil {
			return fmt.Errorf("org: lock position: %w", err)
		}
		n, err := s.employees.ActiveWithPosition(ctx, tx, id)
		if err != nil {
			return fmt.Errorf("org: count employees with position: %w", err)
		}
		if n > 0 {
			return httpapi.NewConflictError(fmt.Sprintf(
				"Jabatan %s masih dipegang %d karyawan aktif. Ganti jabatan mereka sebelum menghapus.", cur.Name, n))
		}
		if _, err := q.DeletePosition(ctx, id); err != nil {
			if isStillReferenced(err) {
				return inUse("Jabatan " + cur.Name)
			}
			return fmt.Errorf("org: delete position: %w", err)
		}
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionPositionDelete, EntityType: "position", EntityID: id,
			Before: positionSnapshot(httpapi.Position{ID: cur.ID, DepartmentID: cur.DepartmentID, Name: cur.Name}),
		})
	})
}

// checkDepartment refuses a department_id that does not exist.
func checkDepartment(ctx context.Context, q *orgdb.Queries, id *uuid.UUID) error {
	if id == nil {
		return nil
	}
	if _, err := q.GetDepartment(ctx, *id); isNoRows(err) {
		return invalid(fieldError("department_id", httpapi.FieldCodeInvalid, departmentNotFound))
	} else if err != nil {
		return fmt.Errorf("org: get department: %w", err)
	}
	return nil
}

func positionWriteError(err error) error {
	if code, constraint := pgError(err); code == sqlStateUniqueViolation && constraint == "positions_department_name_key" {
		return invalid(fieldError("name", httpapi.FieldCodeDuplicate, "Nama jabatan sudah dipakai di departemen ini."))
	}
	return fmt.Errorf("org: write position: %w", err)
}

func positionSnapshot(p httpapi.Position) map[string]any {
	return map[string]any{"name": p.Name, "department_id": p.DepartmentID}
}
