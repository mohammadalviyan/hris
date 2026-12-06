package org

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/org/orgdb"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// OrgChart returns the active employees in the caller's
// organization.chart reach (decision #18), narrowed by the header picker.
// Until HRIS-008 plugs in a ChartSource it is empty.
func (s *Service) OrgChart(ctx context.Context, c Caller, entityID, branchID *uuid.UUID) ([]httpapi.OrgChartNode, error) {
	f := c.Subject.Filter(rbac.OrganizationChart)
	out := []httpapi.OrgChartNode{}
	if f.None() {
		return out, nil
	}
	err := s.inTx(ctx, c, func(tx pgx.Tx, _ *orgdb.Queries) error {
		nodes, err := s.chart.ChartNodes(ctx, tx, ChartQuery{Filter: f, EntityID: entityID, BranchID: branchID})
		if err != nil {
			return fmt.Errorf("org: chart nodes: %w", err)
		}
		for _, n := range nodes {
			out = append(out, httpapi.OrgChartNode{
				ID: n.EmployeeID, FullName: n.FullName, PositionName: n.PositionName,
				DepartmentName: n.DepartmentName, BranchName: n.BranchName, ManagerID: n.ManagerID,
			})
		}
		return nil
	})
	return out, err
}

// ListMinWageRegions returns the minimum-wage regions of the platform table
// with the amount in force today (Asia/Jakarta), if any.
func (s *Service) ListMinWageRegions(ctx context.Context, c Caller) ([]httpapi.MinWageRegion, error) {
	out := []httpapi.MinWageRegion{}
	err := s.inTx(ctx, c, func(tx pgx.Tx, _ *orgdb.Queries) error {
		// Written with pgx: sqlc cannot tell that the scalar subqueries are
		// nullable.
		rows, err := tx.Query(ctx, `
			SELECT r.code, r.name, r.province, cur.amount, cur.effective_from
			FROM min_wage_regions r
			LEFT JOIN LATERAL (
			    SELECT m.amount, m.effective_from
			    FROM rule_min_wages m
			    WHERE m.region_code = r.code
			      AND m.effective_from <= (now() AT TIME ZONE 'Asia/Jakarta')::date
			    ORDER BY m.effective_from DESC
			    LIMIT 1
			) cur ON true
			ORDER BY r.province, r.kind, r.name`)
		if err != nil {
			return fmt.Errorf("org: list min wage regions: %w", err)
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (httpapi.MinWageRegion, error) {
			var m httpapi.MinWageRegion
			var from *time.Time
			if err := r.Scan(&m.Code, &m.Name, &m.Province, &m.Amount, &from); err != nil {
				return m, err
			}
			if from != nil {
				m.EffectiveFrom = &openapi_types.Date{Time: *from}
			}
			return m, nil
		})
		if err != nil {
			return fmt.Errorf("org: scan min wage regions: %w", err)
		}
		return nil
	})
	return out, err
}
