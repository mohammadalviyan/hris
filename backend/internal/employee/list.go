package employee

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

const defaultPageSize = 25

// sortColumns maps the sort keys of the contract to SQL. e.id breaks ties
// so pages never overlap.
var sortColumns = map[httpapi.EmployeeSort]string{
	httpapi.EmployeeSortFullName:       "lower(e.full_name)",
	httpapi.EmployeeSortEmployeeNumber: "e.employee_number",
	httpapi.EmployeeSortJoinDate:       "e.join_date",
	httpapi.EmployeeSortDepartment:     "lower(d.name)",
	httpapi.EmployeeSortBranch:         "lower(b.name)",
	httpapi.EmployeeSortContractType:   "c.type",
	httpapi.EmployeeSortStatus:         "e.status",
}

func orderBy(sort *httpapi.EmployeeSort) string {
	key, dir := httpapi.EmployeeSortFullName, "ASC"
	if sort != nil {
		s := string(*sort)
		if strings.HasPrefix(s, "-") {
			dir, s = "DESC", s[1:]
		}
		key = httpapi.EmployeeSort(s)
	}
	col, ok := sortColumns[key]
	if !ok {
		col = sortColumns[httpapi.EmployeeSortFullName]
	}
	return fmt.Sprintf("%s %s NULLS LAST, lower(e.full_name) %s, e.id %s", col, dir, dir, dir)
}

// listFingerprint ties a cursor to the filter and sort it was issued for.
func listFingerprint(p httpapi.ListEmployeesParams) string {
	str := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	id := func(u *openapi_types.UUID) string {
		if u == nil {
			return ""
		}
		return u.String()
	}
	parts := []string{
		strings.ToLower(strings.TrimSpace(str(p.Q))), id(p.EntityID), id(p.BranchID), id(p.DepartmentID),
		str((*string)(p.ContractType)), str((*string)(p.Status)), str((*string)(p.SalaryStatus)), str((*string)(p.Sort)),
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:6])
}

func encodeCursor(offset int, fp string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(offset) + ":" + fp))
}

func decodeCursor(cursor, fp string) (int, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0, false
	}
	off, got, ok := strings.Cut(string(raw), ":")
	if !ok || got != fp {
		return 0, false
	}
	n, err := strconv.Atoi(off)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

// ListEmployees is K01: the employees in the caller's employees.view reach,
// filtered, sorted and paged by offset cursors.
func (s *Service) ListEmployees(ctx context.Context, c Caller, p httpapi.ListEmployeesParams) (httpapi.EmployeeList, error) {
	out := httpapi.EmployeeList{Items: []httpapi.EmployeeListItem{}}
	canSalary := c.Subject.Can(rbac.EmployeeSalaryView)
	if p.SalaryStatus != nil && !canSalary {
		return out, httpapi.NewForbiddenError("Filter status gaji hanya untuk Super Admin dan Payroll Admin.")
	}
	view := c.Subject.Filter(rbac.EmployeesView)
	if view.None() {
		return out, nil
	}
	limit := defaultPageSize
	if p.Limit != nil {
		limit = int(*p.Limit)
	}
	fp := listFingerprint(p)
	offset := 0
	if p.Cursor != nil {
		var ok bool
		if offset, ok = decodeCursor(*p.Cursor, fp); !ok {
			return out, invalid(fieldError("cursor", httpapi.FieldCodeInvalid,
				"Cursor tidak berlaku untuk filter ini. Muat ulang daftar dari halaman pertama."))
		}
	}

	cond, args := view.SQL(rbac.Columns{
		Employee: "e.id", Entity: "j.entity_id", Branch: "j.branch_id",
		Department: "j.department_id", Manager: "j.manager_employee_id",
	}, 1)
	where := []string{cond}
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	if p.Q != nil {
		if q := strings.TrimSpace(*p.Q); q != "" {
			like := arg("%" + escapeLike(strings.ToLower(q)) + "%")
			where = append(where, fmt.Sprintf(
				"(lower(e.full_name) LIKE %[1]s OR lower(e.employee_number) LIKE %[1]s OR e.email LIKE %[1]s)", like))
		}
	}
	if p.EntityID != nil {
		where = append(where, "j.entity_id = "+arg(*p.EntityID))
	}
	if p.BranchID != nil {
		where = append(where, "j.branch_id = "+arg(*p.BranchID))
	}
	if p.DepartmentID != nil {
		where = append(where, "j.department_id = "+arg(*p.DepartmentID))
	}
	if p.ContractType != nil {
		where = append(where, "c.type = "+arg(string(*p.ContractType)))
	}
	if p.Status != nil {
		where = append(where, "e.status = "+arg(string(*p.Status)))
	}
	if p.SalaryStatus != nil {
		if *p.SalaryStatus == httpapi.SalaryStatusMissing {
			where = append(where, "s.id IS NULL")
		} else {
			where = append(where, "s.id IS NOT NULL")
		}
	}
	limitArg, offsetArg := arg(limit+1), arg(offset)
	query := `
		SELECT e.id, e.employee_number, e.full_name, e.email, e.photo_object_key, e.join_date, e.status,
		       j.entity_id, en.legal_name, j.branch_id, b.name, j.department_id, d.name, j.position_id, po.name,
		       j.manager_employee_id, c.type, s.id IS NOT NULL, count(*) OVER ()
		FROM employees e
		LEFT JOIN employee_current_jobs j ON j.employee_id = e.id
		LEFT JOIN entities en ON en.id = j.entity_id
		LEFT JOIN branches b ON b.id = j.branch_id
		LEFT JOIN departments d ON d.id = j.department_id
		LEFT JOIN positions po ON po.id = j.position_id
		LEFT JOIN employee_current_contracts c ON c.employee_id = e.id
		LEFT JOIN employee_current_salaries s ON s.employee_id = e.id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY ` + orderBy(p.Sort) + `
		LIMIT ` + limitArg + ` OFFSET ` + offsetArg

	err := s.inTx(ctx, c, func(t *txn) error {
		rows, err := t.tx.Query(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("employee: list: %w", err)
		}
		var total int64
		items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (httpapi.EmployeeListItem, error) {
			var (
				it                                    httpapi.EmployeeListItem
				email                                 string
				photo                                 *string
				joinDate                              time.Time
				status                                string
				entityID, branchID, deptID, posID     *uuid.UUID
				entityName, branchName, dept, posName *string
				managerID                             *uuid.UUID
				contractType                          *string
				hasSalary                             bool
			)
			if err := r.Scan(&it.ID, &it.EmployeeNumber, &it.FullName, &email, &photo, &joinDate, &status,
				&entityID, &entityName, &branchID, &branchName, &deptID, &dept, &posID, &posName,
				&managerID, &contractType, &hasSalary, &total); err != nil {
				return it, err
			}
			it.Email = httpapiEmail(email)
			it.JoinDate = apiDate(joinDate)
			it.Status = httpapi.EmployeeStatus(status)
			it.PhotoURL = s.photoURL(photo)
			it.Entity, it.Branch = orgRef(entityID, entityName), orgRef(branchID, branchName)
			it.Department, it.Position = orgRef(deptID, dept), orgRef(posID, posName)
			it.ContractType = (*httpapi.ContractType)(contractType)
			row := rbac.Row{EmployeeID: it.ID, EntityID: deref(entityID), BranchID: deref(branchID),
				DepartmentID: deref(deptID), ManagerEmployeeID: managerID}
			if canSalary && c.Subject.Filter(rbac.EmployeeSalaryView).Allows(row) {
				st := httpapi.SalaryStatusMissing
				if hasSalary {
					st = httpapi.SalaryStatusSet
				}
				it.SalaryStatus = &st
			}
			return it, nil
		})
		if err != nil {
			return fmt.Errorf("employee: scan list: %w", err)
		}
		if len(items) > limit {
			items = items[:limit]
			next := encodeCursor(offset+limit, fp)
			out.NextCursor = &next
		}
		out.Items = append(out.Items, items...)
		if len(items) == 0 && offset > 0 {
			// The window count is 0 past the end; count again for total.
			countQuery := `SELECT count(*) FROM employees e
				LEFT JOIN employee_current_jobs j ON j.employee_id = e.id
				LEFT JOIN employee_current_contracts c ON c.employee_id = e.id
				LEFT JOIN employee_current_salaries s ON s.employee_id = e.id
				WHERE ` + strings.Join(where, " AND ")
			if err := t.tx.QueryRow(ctx, countQuery, args[:len(args)-2]...).Scan(&total); err != nil {
				return fmt.Errorf("employee: count: %w", err)
			}
		}
		out.Total = int32(min(total, int64(^uint32(0)>>1))) //nolint:gosec // G115: clamped
		return nil
	})
	return out, err
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func orgRef(id *uuid.UUID, name *string) *httpapi.OrgRef {
	if id == nil || name == nil {
		return nil
	}
	return &httpapi.OrgRef{ID: *id, Name: *name}
}

func httpapiEmail(s string) openapi_types.Email { return openapi_types.Email(s) }
