package attendance

import (
	"context"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/mohammadalviyan/hris/backend/internal/attendance/attendancedb"
	"github.com/mohammadalviyan/hris/backend/internal/audit"
	"github.com/mohammadalviyan/hris/backend/internal/httpapi"
	"github.com/mohammadalviyan/hris/backend/internal/rbac"
)

const branchNotFound = "Cabang tidak ditemukan."

// branchPolicyRow is a branch with its policy columns (NULL without one).
type branchPolicyRow = attendancedb.GetBranchPolicyRow

// reachesBranch reports whether f covers a branch, as in internal/org:
// Super Admin, the branch scope, or the entity scope of its entity. A
// department scope never reaches structure (decision #18).
func reachesBranch(f rbac.Filter, entityID, branchID uuid.UUID) bool {
	return f.CoversEntity(entityID) || slices.Contains(f.BranchIDs, branchID)
}

// ListAttendancePolicies returns every branch in the caller's reach with
// its geofence and policy, optionally of one entity.
func (s *Service) ListAttendancePolicies(ctx context.Context, c Caller, entityID *uuid.UUID) ([]httpapi.BranchAttendancePolicy, error) {
	f := c.Subject.Filter(rbac.SettingsAttendanceLeave)
	out := []httpapi.BranchAttendancePolicy{}
	if !f.All && len(f.EntityIDs) == 0 && len(f.BranchIDs) == 0 {
		return out, nil
	}
	err := s.inTx(ctx, c, func(_ pgx.Tx, q *attendancedb.Queries) error {
		rows, err := q.ListBranchPolicies(ctx, attendancedb.ListBranchPoliciesParams{
			ScopeAll: f.All, ScopeEntityIds: nonNil(f.EntityIDs), ScopeBranchIds: nonNil(f.BranchIDs), EntityID: entityID,
		})
		if err != nil {
			return wrap("list branch policies", err)
		}
		for _, r := range rows {
			out = append(out, branchPolicyOut(branchPolicyRow(r)))
		}
		return nil
	})
	return out, err
}

// GetBranchAttendancePolicy returns one branch in reach with its policy;
// other branches are 404.
func (s *Service) GetBranchAttendancePolicy(ctx context.Context, c Caller, branchID uuid.UUID) (httpapi.BranchAttendancePolicy, error) {
	f := c.Subject.Filter(rbac.SettingsAttendanceLeave)
	var out httpapi.BranchAttendancePolicy
	err := s.inTx(ctx, c, func(_ pgx.Tx, q *attendancedb.Queries) error {
		r, err := q.GetBranchPolicy(ctx, branchID)
		if isNoRows(err) || (err == nil && !reachesBranch(f, r.EntityID, r.BranchID)) {
			return httpapi.NewNotFoundError(branchNotFound)
		}
		if err != nil {
			return wrap("get branch policy", err)
		}
		out = branchPolicyOut(r)
		return nil
	})
	return out, err
}

// SetBranchAttendancePolicy creates or replaces the policy of a branch in
// reach. The branch row is locked, so PATCH /branches cannot clear its
// coordinates while a geofence policy is saved.
func (s *Service) SetBranchAttendancePolicy(ctx context.Context, c Caller, branchID uuid.UUID, in httpapi.AttendancePolicyInput) (httpapi.BranchAttendancePolicy, error) {
	f := c.Subject.Filter(rbac.SettingsAttendanceLeave)
	var out httpapi.BranchAttendancePolicy
	err := s.inTx(ctx, c, func(tx pgx.Tx, q *attendancedb.Queries) error {
		b, err := q.LockBranch(ctx, branchID)
		if isNoRows(err) || (err == nil && !reachesBranch(f, b.EntityID, b.ID)) {
			return httpapi.NewNotFoundError(branchNotFound)
		}
		if err != nil {
			return wrap("lock branch", err)
		}
		var errs []httpapi.FieldError
		ok, err := q.WorkScheduleExists(ctx, in.ScheduleID)
		if err != nil {
			return wrap("check work schedule", err)
		}
		if !ok {
			errs = append(errs, fieldError("schedule_id", httpapi.FieldCodeInvalid, "Jadwal kerja tidak ditemukan. Pilih dari daftar."))
		}
		if in.RequireGeofence && (b.Lat == nil || b.Lng == nil) {
			errs = append(errs, fieldError("require_geofence", httpapi.FieldCodeInvalid,
				"Atur titik lokasi cabang di peta dulu sebelum mewajibkan geofence."))
		}
		if in.AllowOutsideWithReason && !in.RequireGeofence {
			errs = append(errs, fieldError("allow_outside_with_reason", httpapi.FieldCodeInvalid,
				"Clock-in di luar lokasi dengan alasan hanya bisa diizinkan bila geofence diwajibkan."))
		}
		if len(errs) > 0 {
			return invalid(errs...)
		}
		before, err := q.GetBranchPolicy(ctx, branchID)
		if err != nil {
			return wrap("get branch policy", err)
		}
		created, err := q.UpsertPolicy(ctx, attendancedb.UpsertPolicyParams{
			TenantID: c.Tenant.ID, BranchID: branchID, ScheduleID: in.ScheduleID, RequireFace: in.RequireFace,
			RequireGeofence: in.RequireGeofence, AllowOutsideWithReason: in.AllowOutsideWithReason, CreatedBy: c.createdBy(),
		})
		if err != nil {
			return wrap("upsert policy", err)
		}
		r, err := q.GetBranchPolicy(ctx, branchID)
		if err != nil {
			return wrap("reload branch policy", err)
		}
		out = branchPolicyOut(r)
		e := audit.Entry{
			Action: ActionAttendancePolicyUpdate, EntityType: "attendance_policy", EntityID: branchID,
			Before: policySnapshot(branchPolicyOut(before).Policy), After: policySnapshot(out.Policy),
		}
		if created {
			e.Action, e.Before = ActionAttendancePolicyCreate, nil
		}
		return writeAudit(ctx, tx, c, e)
	})
	return out, err
}

func branchPolicyOut(r branchPolicyRow) httpapi.BranchAttendancePolicy {
	out := httpapi.BranchAttendancePolicy{
		BranchID: r.BranchID, BranchName: r.BranchName, EntityID: r.EntityID, EntityName: r.EntityName,
		TimeZone: httpapi.TimeZone(r.Timezone), Latitude: r.Lat, Longitude: r.Lng, GeofenceRadiusM: r.GeofenceRadiusM,
	}
	if r.ScheduleID != nil {
		out.Policy = &httpapi.AttendancePolicy{
			ScheduleID: *r.ScheduleID, ScheduleName: deref(r.ScheduleName), RequireFace: deref(r.RequireFace),
			RequireGeofence: deref(r.RequireGeofence), AllowOutsideWithReason: deref(r.AllowOutsideWithReason),
			UpdatedAt: deref(r.UpdatedAt),
		}
	}
	return out
}

func policySnapshot(p *httpapi.AttendancePolicy) map[string]any {
	if p == nil {
		return nil
	}
	return map[string]any{
		"schedule_id": p.ScheduleID, "schedule_name": p.ScheduleName, "require_face": p.RequireFace,
		"require_geofence": p.RequireGeofence, "allow_outside_with_reason": p.AllowOutsideWithReason,
	}
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
