package org

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/org/orgdb"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

// branchRow is a branches row with its entity name.
type branchRow = orgdb.ListBranchesRow

const (
	branchNotFound       = "Cabang tidak ditemukan."
	defaultGeofenceM     = 100
	coordinatesTogether  = "Isi lintang dan bujur bersamaan, atau kosongkan keduanya."
	regionUnknownMessage = "Wilayah upah minimum tidak dikenal. Pilih dari daftar."
)

// reachesBranch reports whether f covers a branch: Super Admin, the branch
// scope, or the entity scope of its entity. A department scope never
// reaches structure (decision #18).
func reachesBranch(f rbac.Filter, entityID, branchID uuid.UUID) bool {
	return f.CoversEntity(entityID) || slices.Contains(f.BranchIDs, branchID)
}

// ListBranches returns the branches in the caller's organization.view
// reach, optionally of one entity. Branches whose entity is outside the
// entity scope are included (with entity_name) when the branch scope
// reaches them.
func (s *Service) ListBranches(ctx context.Context, c Caller, entityID *uuid.UUID) ([]httpapi.Branch, error) {
	f := c.Subject.Filter(rbac.OrganizationView)
	out := []httpapi.Branch{}
	if !f.All && len(f.EntityIDs) == 0 && len(f.BranchIDs) == 0 {
		return out, nil
	}
	err := s.inTx(ctx, c, func(_ pgx.Tx, q *orgdb.Queries) error {
		rows, err := q.ListBranches(ctx, orgdb.ListBranchesParams{
			ScopeAll: f.All, ScopeEntityIds: nonNil(f.EntityIDs), ScopeBranchIds: nonNil(f.BranchIDs), EntityID: entityID,
		})
		if err != nil {
			return fmt.Errorf("org: list branches: %w", err)
		}
		for _, r := range rows {
			out = append(out, branchOut(r))
		}
		return nil
	})
	return out, err
}

// GetBranch returns one branch in the caller's reach; others are 404.
func (s *Service) GetBranch(ctx context.Context, c Caller, id uuid.UUID) (httpapi.Branch, error) {
	f := c.Subject.Filter(rbac.OrganizationView)
	var out httpapi.Branch
	err := s.inTx(ctx, c, func(_ pgx.Tx, q *orgdb.Queries) error {
		r, err := q.GetBranch(ctx, id)
		if isNoRows(err) || (err == nil && !reachesBranch(f, r.EntityID, r.ID)) {
			return httpapi.NewNotFoundError(branchNotFound)
		}
		if err != nil {
			return fmt.Errorf("org: get branch: %w", err)
		}
		out = branchOut(branchRow(r))
		return nil
	})
	return out, err
}

// CreateBranch adds a branch to an entity the caller's organization.manage
// reach covers as a whole (entity scope or Super Admin).
func (s *Service) CreateBranch(ctx context.Context, c Caller, in httpapi.BranchCreate) (httpapi.Branch, error) {
	var errs []httpapi.FieldError
	name := strings.TrimSpace(in.Name)
	if name == "" {
		errs = append(errs, required("name"))
	}
	if (in.Latitude == nil) != (in.Longitude == nil) {
		errs = append(errs, coordinatesError(in.Latitude == nil))
	}
	radius := int32(defaultGeofenceM)
	if in.GeofenceRadiusM != nil {
		radius = *in.GeofenceRadiusM
	}
	region := trimmedOrNil(in.MinWageRegionCode)
	f := c.Subject.Filter(rbac.OrganizationManage)
	var out httpapi.Branch
	err := s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		errs := slices.Clone(errs)
		if _, err := q.GetEntity(ctx, in.EntityID); isNoRows(err) || (err == nil && !f.CoversEntity(in.EntityID)) {
			errs = append(errs, fieldError("entity_id", httpapi.FieldCodeInvalid, "Entitas tidak ditemukan atau di luar lingkup data Anda."))
		} else if err != nil {
			return fmt.Errorf("org: get entity: %w", err)
		}
		if fe, err := checkRegion(ctx, q, region); err != nil {
			return err
		} else if fe != nil {
			errs = append(errs, *fe)
		}
		if len(errs) > 0 {
			return invalid(errs...)
		}
		id, err := q.CreateBranch(ctx, orgdb.CreateBranchParams{
			TenantID: c.Tenant.ID, EntityID: in.EntityID, Name: name, Address: trimmedOrNil(in.Address),
			Timezone: string(in.TimeZone), Lat: in.Latitude, Lng: in.Longitude, GeofenceRadiusM: radius,
			MinWageRegionCode: region, CreatedBy: c.createdBy(),
		})
		if err != nil {
			return branchWriteError(err)
		}
		r, err := q.GetBranch(ctx, id)
		if err != nil {
			return fmt.Errorf("org: reload branch: %w", err)
		}
		out = branchOut(branchRow(r))
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionBranchCreate, EntityType: "branch", EntityID: id, After: branchSnapshot(out),
		})
	})
	return out, err
}

// UpdateBranch changes a branch in the caller's organization.manage reach;
// others are 404. The entity of a branch never changes.
func (s *Service) UpdateBranch(ctx context.Context, c Caller, id uuid.UUID, in httpapi.BranchUpdate) (httpapi.Branch, error) {
	var name string
	if in.Name != nil {
		if name = strings.TrimSpace(*in.Name); name == "" {
			return httpapi.Branch{}, invalid(required("name"))
		}
	}
	f := c.Subject.Filter(rbac.OrganizationManage)
	var out httpapi.Branch
	err := s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		cur, err := q.GetBranchForUpdate(ctx, id)
		if isNoRows(err) || (err == nil && !reachesBranch(f, cur.EntityID, cur.ID)) {
			return httpapi.NewNotFoundError(branchNotFound)
		}
		if err != nil {
			return fmt.Errorf("org: lock branch: %w", err)
		}
		before := branchOut(branchRow(cur))
		p := orgdb.UpdateBranchParams{
			ID: id, Name: cur.Name, Address: cur.Address, Timezone: cur.Timezone, Lat: cur.Lat, Lng: cur.Lng,
			GeofenceRadiusM: cur.GeofenceRadiusM, MinWageRegionCode: cur.MinWageRegionCode,
		}
		if in.Name != nil {
			p.Name = name
		}
		p.Address = patchString(in.Address, p.Address)
		if in.TimeZone != nil {
			p.Timezone = string(*in.TimeZone)
		}
		if in.Latitude.IsSpecified() {
			p.Lat = nullablePtr(in.Latitude)
		}
		if in.Longitude.IsSpecified() {
			p.Lng = nullablePtr(in.Longitude)
		}
		if in.GeofenceRadiusM != nil {
			p.GeofenceRadiusM = *in.GeofenceRadiusM
		}
		var errs []httpapi.FieldError
		if (p.Lat == nil) != (p.Lng == nil) {
			errs = append(errs, coordinatesError(p.Lat == nil))
		} else if p.Lat == nil && cur.Lat != nil {
			// Clearing the point: the attendance policy (HRIS-014) may
			// require a geofence around it. The branch row is locked, so
			// a policy cannot start requiring one meanwhile.
			needed, err := q.BranchRequiresGeofence(ctx, id)
			if err != nil {
				return fmt.Errorf("org: check attendance policy: %w", err)
			}
			if needed {
				errs = append(errs, fieldError("latitude", httpapi.FieldCodeInvalid,
					"Kebijakan kehadiran cabang ini mewajibkan geofence. Matikan wajib geofence dulu sebelum menghapus titik lokasi."))
			}
		}
		if in.MinWageRegionCode.IsSpecified() {
			p.MinWageRegionCode = patchString(in.MinWageRegionCode, nil)
			if fe, err := checkRegion(ctx, q, p.MinWageRegionCode); err != nil {
				return err
			} else if fe != nil {
				errs = append(errs, *fe)
			}
		}
		if len(errs) > 0 {
			return invalid(errs...)
		}
		if err := q.UpdateBranch(ctx, p); err != nil {
			return branchWriteError(err)
		}
		r, err := q.GetBranch(ctx, id)
		if err != nil {
			return fmt.Errorf("org: reload branch: %w", err)
		}
		out = branchOut(branchRow(r))
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionBranchUpdate, EntityType: "branch", EntityID: id,
			Before: branchSnapshot(before), After: branchSnapshot(out),
		})
	})
	return out, err
}

// DeleteBranch removes a branch in the caller's organization.manage reach.
// A branch with active employees is refused with 409; user_scopes rows that
// point at it go with it.
func (s *Service) DeleteBranch(ctx context.Context, c Caller, id uuid.UUID) error {
	f := c.Subject.Filter(rbac.OrganizationManage)
	return s.inTx(ctx, c, func(tx pgx.Tx, q *orgdb.Queries) error {
		cur, err := q.GetBranchForUpdate(ctx, id)
		if isNoRows(err) || (err == nil && !reachesBranch(f, cur.EntityID, cur.ID)) {
			return httpapi.NewNotFoundError(branchNotFound)
		}
		if err != nil {
			return fmt.Errorf("org: lock branch: %w", err)
		}
		n, err := s.employees.ActiveInBranch(ctx, tx, id)
		if err != nil {
			return fmt.Errorf("org: count employees of branch: %w", err)
		}
		if n > 0 {
			return httpapi.NewConflictError(fmt.Sprintf(
				"Cabang %s masih punya %d karyawan aktif. Pindahkan mereka ke cabang lain sebelum menghapus.", cur.Name, n))
		}
		scopes, err := q.DeleteUserScopesOf(ctx, orgdb.DeleteUserScopesOfParams{ScopeType: string(rbac.ScopeBranch), ScopeID: id})
		if err != nil {
			return fmt.Errorf("org: delete scopes of branch: %w", err)
		}
		if _, err := q.DeleteBranch(ctx, id); err != nil {
			if isStillReferenced(err) {
				return inUse("Cabang " + cur.Name)
			}
			return fmt.Errorf("org: delete branch: %w", err)
		}
		return writeAudit(ctx, tx, c, audit.Entry{
			Action: ActionBranchDelete, EntityType: "branch", EntityID: id,
			Before: branchSnapshot(branchOut(branchRow(cur))), After: map[string]any{"user_scopes_removed": scopes},
		})
	})
}

func checkRegion(ctx context.Context, q *orgdb.Queries, code *string) (*httpapi.FieldError, error) {
	if code == nil {
		return nil, nil
	}
	ok, err := q.MinWageRegionExists(ctx, *code)
	if err != nil {
		return nil, fmt.Errorf("org: check region: %w", err)
	}
	if !ok {
		fe := fieldError("min_wage_region_code", httpapi.FieldCodeInvalid, regionUnknownMessage)
		return &fe, nil
	}
	return nil, nil
}

// coordinatesError names the coordinate that is missing.
func coordinatesError(latMissing bool) httpapi.FieldError {
	field := "longitude"
	if latMissing {
		field = "latitude"
	}
	return fieldError(field, httpapi.FieldCodeRequired, coordinatesTogether)
}

func branchWriteError(err error) error {
	if code, constraint := pgError(err); code == sqlStateUniqueViolation && constraint == "branches_entity_name_key" {
		return invalid(fieldError("name", httpapi.FieldCodeDuplicate, "Nama cabang sudah dipakai di entitas ini."))
	}
	return fmt.Errorf("org: write branch: %w", err)
}

func branchOut(r branchRow) httpapi.Branch {
	return httpapi.Branch{
		ID: r.ID, EntityID: r.EntityID, EntityName: r.EntityName, Name: r.Name, Address: r.Address,
		TimeZone: httpapi.TimeZone(r.Timezone), Latitude: r.Lat, Longitude: r.Lng,
		GeofenceRadiusM: r.GeofenceRadiusM, MinWageRegionCode: r.MinWageRegionCode,
	}
}

func branchSnapshot(b httpapi.Branch) map[string]any {
	return map[string]any{
		"entity_id": b.EntityID, "name": b.Name, "address": b.Address, "time_zone": b.TimeZone,
		"latitude": b.Latitude, "longitude": b.Longitude, "geofence_radius_m": b.GeofenceRadiusM,
		"min_wage_region_code": b.MinWageRegionCode,
	}
}
