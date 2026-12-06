package employee

import (
	"context"
	"fmt"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/employee/employeedb"
	"github.com/mohammadalviyan/hris/backend/internal/org"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// Directory answers what other modules ask of employees over the active
// jobs (employee_current_jobs): the reporting line for auth
// (auth.ManagerResolver), active employee counts before an org delete
// (org.ActiveEmployeeCounter) and the org chart (org.ChartSource). Every
// method runs inside the caller's tenant transaction, so RLS applies.
type Directory struct{}

// NewDirectory returns the employee directory.
func NewDirectory() Directory { return Directory{} }

// Reporting reports whether the employee manages another active employee
// and who manages the employee's own active job.
func (Directory) Reporting(ctx context.Context, tx pgx.Tx, employeeID uuid.UUID) (rbac.Reporting, error) {
	var r rbac.Reporting
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
		           SELECT 1 FROM employee_current_jobs j JOIN employees e ON e.id = j.employee_id
		           WHERE j.manager_employee_id = $1 AND e.status = 'active'),
		       (SELECT j.manager_employee_id FROM employee_current_jobs j WHERE j.employee_id = $1)`,
		employeeID).Scan(&r.IsManager, &r.ReportsTo)
	if err != nil {
		return r, fmt.Errorf("employee: reporting: %w", err)
	}
	return r, nil
}

// ActiveInBranch counts active employees whose active job is in the
// branch.
func (Directory) ActiveInBranch(ctx context.Context, tx pgx.Tx, id uuid.UUID) (int, error) {
	n, err := employeedb.New(tx).CountActiveInBranch(ctx, id)
	return int(n), err
}

// ActiveInDepartment counts active employees whose active job is in the
// department.
func (Directory) ActiveInDepartment(ctx context.Context, tx pgx.Tx, id uuid.UUID) (int, error) {
	n, err := employeedb.New(tx).CountActiveInDepartment(ctx, &id)
	return int(n), err
}

// ActiveWithPosition counts active employees whose active job has the
// position.
func (Directory) ActiveWithPosition(ctx context.Context, tx pgx.Tx, id uuid.UUID) (int, error) {
	n, err := employeedb.New(tx).CountActiveWithPosition(ctx, &id)
	return int(n), err
}

// ActiveWithGrade counts active employees whose active job has the grade.
func (Directory) ActiveWithGrade(ctx context.Context, tx pgx.Tx, id uuid.UUID) (int, error) {
	n, err := employeedb.New(tx).CountActiveWithGrade(ctx, &id)
	return int(n), err
}

// ChartNodes lists the active employees with an active job in the
// caller's organization.chart reach, narrowed by the entity or branch
// picker.
func (Directory) ChartNodes(ctx context.Context, tx pgx.Tx, q org.ChartQuery) ([]org.ChartNode, error) {
	cond, args := q.Filter.SQL(rbac.Columns{
		Employee: "e.id", Entity: "j.entity_id", Branch: "j.branch_id",
		Department: "j.department_id", Manager: "j.manager_employee_id",
	}, 1)
	n := len(args)
	args = append(args, q.EntityID, q.BranchID)
	rows, err := tx.Query(ctx, `
		SELECT e.id, e.full_name, po.name, d.name, b.name, j.manager_employee_id
		FROM employees e
		JOIN employee_current_jobs j ON j.employee_id = e.id
		JOIN branches b ON b.id = j.branch_id
		LEFT JOIN departments d ON d.id = j.department_id
		LEFT JOIN positions po ON po.id = j.position_id
		WHERE e.status = 'active' AND `+cond+`
		  AND ($`+strconv.Itoa(n+1)+`::uuid IS NULL OR j.entity_id = $`+strconv.Itoa(n+1)+`)
		  AND ($`+strconv.Itoa(n+2)+`::uuid IS NULL OR j.branch_id = $`+strconv.Itoa(n+2)+`)
		ORDER BY lower(e.full_name), e.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("employee: chart nodes: %w", err)
	}
	nodes, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (org.ChartNode, error) {
		var c org.ChartNode
		var branch string
		err := r.Scan(&c.EmployeeID, &c.FullName, &c.PositionName, &c.DepartmentName, &branch, &c.ManagerID)
		c.BranchName = &branch
		return c, err
	})
	if err != nil {
		return nil, fmt.Errorf("employee: scan chart nodes: %w", err)
	}
	return nodes, nil
}
