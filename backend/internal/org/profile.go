package org

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/org/orgdb"
)

// GetCompanyProfile returns the company profile (S01): the tenant's own
// display name and default time zone, or the registered tenant values
// while no profile row exists. tenants stays read-only (CLAUDE.md rule 2).
func (s *Service) GetCompanyProfile(ctx context.Context, c Caller) (httpapi.Tenant, error) {
	var out httpapi.Tenant
	err := s.inTx(ctx, c, func(_ pgx.Tx, q *orgdb.Queries) error {
		var err error
		out, err = s.loadProfile(ctx, c, q)
		return err
	})
	return out, err
}

func (s *Service) loadProfile(ctx context.Context, c Caller, q *orgdb.Queries) (httpapi.Tenant, error) {
	out := httpapi.Tenant{
		ID: c.Tenant.ID, Slug: c.Tenant.Slug, Name: c.Tenant.Name,
		TimezoneDefault: httpapi.TimeZone(c.Tenant.TimezoneDefault),
	}
	p, err := q.GetCompanyProfile(ctx, c.Tenant.ID)
	switch {
	case isNoRows(err):
		return out, nil
	case err != nil:
		return out, fmt.Errorf("org: load company profile: %w", err)
	}
	out.Name = p.DisplayName
	out.TimezoneDefault = httpapi.TimeZone(p.TimezoneDefault)
	return out, nil
}

// UpdateCompanyProfile changes the display name and the default time zone
// (settings.company, checked by the operation rule).
func (s *Service) UpdateCompanyProfile(ctx context.Context, c Caller, in httpapi.TenantUpdate) (httpapi.Tenant, error) {
	var name *string
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" {
			return httpapi.Tenant{}, invalid(required("name"))
		}
		name = &n
	}
	var out httpapi.Tenant
	err := s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		before, err := s.loadProfile(ctx, c, q)
		if err != nil {
			return err
		}
		after := before
		if name != nil {
			after.Name = *name
		}
		if in.TimezoneDefault != nil {
			after.TimezoneDefault = *in.TimezoneDefault
		}
		if _, err := q.UpsertCompanyProfile(ctx, orgdb.UpsertCompanyProfileParams{
			TenantID: c.Tenant.ID, DisplayName: after.Name,
			TimezoneDefault: string(after.TimezoneDefault), CreatedBy: c.createdBy(),
		}); err != nil {
			return fmt.Errorf("org: save company profile: %w", err)
		}
		out = after
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionCompanyProfileUpdate, EntityType: "company_profile", EntityID: c.Tenant.ID,
			Before: profileSnapshot(before), After: profileSnapshot(after),
		})
	})
	return out, err
}

func profileSnapshot(t httpapi.Tenant) map[string]any {
	return map[string]any{"name": t.Name, "timezone_default": t.TimezoneDefault}
}
