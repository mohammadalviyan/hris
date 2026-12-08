-- Queries of the attendance settings. Every query on a business table runs
-- in a tenant transaction, so Row Level Security limits it to the tenant;
-- scope predicates narrow branches and company holidays further
-- (rbac.Filter). holidays is a platform table without tenant_id.

-- name: ListWorkSchedules :many
SELECT s.id, s.name, s.days_of_week, s.start_time, s.end_time, s.break_minutes, s.late_tolerance_min,
       (SELECT count(*) FROM attendance_policies p WHERE p.schedule_id = s.id)::int AS branch_count
FROM work_schedules s
ORDER BY lower(s.name), s.id;

-- name: GetWorkSchedule :one
SELECT s.id, s.name, s.days_of_week, s.start_time, s.end_time, s.break_minutes, s.late_tolerance_min,
       (SELECT count(*) FROM attendance_policies p WHERE p.schedule_id = s.id)::int AS branch_count
FROM work_schedules s
WHERE s.id = $1;

-- name: LockWorkSchedule :one
SELECT id, name, days_of_week, start_time, end_time, break_minutes, late_tolerance_min
FROM work_schedules
WHERE id = $1
FOR UPDATE;

-- name: CreateWorkSchedule :one
INSERT INTO work_schedules (tenant_id, name, days_of_week, start_time, end_time, break_minutes, late_tolerance_min, created_by)
VALUES (
    sqlc.arg(tenant_id), sqlc.arg(name), sqlc.arg(days_of_week)::int[], sqlc.arg(start_time), sqlc.arg(end_time),
    sqlc.arg(break_minutes), sqlc.arg(late_tolerance_min), sqlc.narg(created_by)
)
RETURNING id;

-- name: UpdateWorkSchedule :exec
UPDATE work_schedules
SET name = sqlc.arg(name),
    days_of_week = sqlc.arg(days_of_week)::int[],
    start_time = sqlc.arg(start_time),
    end_time = sqlc.arg(end_time),
    break_minutes = sqlc.arg(break_minutes),
    late_tolerance_min = sqlc.arg(late_tolerance_min)
WHERE id = sqlc.arg(id);

-- name: CountPoliciesOfSchedule :one
SELECT count(*)::int FROM attendance_policies WHERE schedule_id = $1;

-- name: DeleteWorkSchedule :execrows
DELETE FROM work_schedules WHERE id = $1;

-- name: ListBranchPolicies :many
-- Branches in reach (scope_all, the entity scope, or the branch scope) with
-- their policy, if any.
SELECT b.id AS branch_id, b.name AS branch_name, b.entity_id, e.legal_name AS entity_name, b.timezone,
       b.lat, b.lng, b.geofence_radius_m,
       p.schedule_id, s.name AS schedule_name, p.require_face, p.require_geofence,
       p.allow_outside_with_reason, p.updated_at
FROM branches b
JOIN entities e ON e.tenant_id = b.tenant_id AND e.id = b.entity_id
LEFT JOIN attendance_policies p ON p.tenant_id = b.tenant_id AND p.branch_id = b.id
LEFT JOIN work_schedules s ON s.tenant_id = p.tenant_id AND s.id = p.schedule_id
WHERE (sqlc.arg(scope_all)::bool
       OR b.entity_id = ANY(sqlc.arg(scope_entity_ids)::uuid[])
       OR b.id = ANY(sqlc.arg(scope_branch_ids)::uuid[]))
  AND (sqlc.narg(entity_id)::uuid IS NULL OR b.entity_id = sqlc.narg(entity_id)::uuid)
ORDER BY lower(e.legal_name), e.id, lower(b.name), b.id;

-- name: GetBranchPolicy :one
SELECT b.id AS branch_id, b.name AS branch_name, b.entity_id, e.legal_name AS entity_name, b.timezone,
       b.lat, b.lng, b.geofence_radius_m,
       p.schedule_id, s.name AS schedule_name, p.require_face, p.require_geofence,
       p.allow_outside_with_reason, p.updated_at
FROM branches b
JOIN entities e ON e.tenant_id = b.tenant_id AND e.id = b.entity_id
LEFT JOIN attendance_policies p ON p.tenant_id = b.tenant_id AND p.branch_id = b.id
LEFT JOIN work_schedules s ON s.tenant_id = p.tenant_id AND s.id = p.schedule_id
WHERE b.id = $1;

-- name: LockBranch :one
-- Locks the branch so its coordinates cannot be cleared (PATCH /branches)
-- while a policy requiring a geofence is saved.
SELECT id, entity_id, lat, lng
FROM branches
WHERE id = $1
FOR UPDATE;

-- name: WorkScheduleExists :one
SELECT EXISTS (SELECT 1 FROM work_schedules WHERE id = $1);

-- name: UpsertPolicy :one
-- created is true when the branch had no policy before.
INSERT INTO attendance_policies (tenant_id, branch_id, schedule_id, require_face, require_geofence, allow_outside_with_reason, created_by)
VALUES (
    sqlc.arg(tenant_id), sqlc.arg(branch_id), sqlc.arg(schedule_id), sqlc.arg(require_face),
    sqlc.arg(require_geofence), sqlc.arg(allow_outside_with_reason), sqlc.narg(created_by)
)
ON CONFLICT (tenant_id, branch_id) DO UPDATE
SET schedule_id = excluded.schedule_id,
    require_face = excluded.require_face,
    require_geofence = excluded.require_geofence,
    allow_outside_with_reason = excluded.allow_outside_with_reason
RETURNING (xmax = 0) AS created;

-- name: ListPlatformHolidays :many
SELECT date, name, type, source
FROM holidays
WHERE date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
ORDER BY date, CASE type WHEN 'national' THEN 0 ELSE 1 END, name;

-- name: ListVisibleCompanyHolidays :many
-- Company holidays of a date range that apply to every entity, or to an
-- entity the caller sees: scope_all, the entity scope, the entity of a
-- branch in the branch scope, or the entity of the employee's current job
-- (own_employee_id). only_entity_id narrows to all-entity holidays plus
-- that entity.
SELECT c.id, c.date, c.name, c.entity_id, e.legal_name AS entity_name
FROM company_holidays c
LEFT JOIN entities e ON e.tenant_id = c.tenant_id AND e.id = c.entity_id
WHERE c.date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
  AND (c.entity_id IS NULL
       OR sqlc.arg(scope_all)::bool
       OR c.entity_id = ANY(sqlc.arg(scope_entity_ids)::uuid[])
       OR c.entity_id IN (SELECT b.entity_id FROM branches b WHERE b.id = ANY(sqlc.arg(scope_branch_ids)::uuid[]))
       OR c.entity_id IN (SELECT j.entity_id FROM employee_current_jobs j WHERE j.employee_id = sqlc.narg(own_employee_id)::uuid))
  AND (sqlc.narg(only_entity_id)::uuid IS NULL OR c.entity_id IS NULL OR c.entity_id = sqlc.narg(only_entity_id)::uuid)
ORDER BY c.date, lower(c.name), c.id;

-- name: EntityVisible :one
-- Whether the caller sees the entity, with the same rule as
-- ListVisibleCompanyHolidays.
SELECT EXISTS (
    SELECT 1 FROM entities e
    WHERE e.id = sqlc.arg(entity_id)
      AND (sqlc.arg(scope_all)::bool
           OR e.id = ANY(sqlc.arg(scope_entity_ids)::uuid[])
           OR e.id IN (SELECT b.entity_id FROM branches b WHERE b.id = ANY(sqlc.arg(scope_branch_ids)::uuid[]))
           OR e.id IN (SELECT j.entity_id FROM employee_current_jobs j WHERE j.employee_id = sqlc.narg(own_employee_id)::uuid))
);

-- name: GetCompanyHoliday :one
SELECT c.id, c.date, c.name, c.entity_id, e.legal_name AS entity_name
FROM company_holidays c
LEFT JOIN entities e ON e.tenant_id = c.tenant_id AND e.id = c.entity_id
WHERE c.id = $1;

-- name: EntityExists :one
SELECT EXISTS (SELECT 1 FROM entities WHERE id = $1);

-- name: CreateCompanyHoliday :one
INSERT INTO company_holidays (tenant_id, date, name, entity_id, created_by)
VALUES (sqlc.arg(tenant_id), sqlc.arg(date), sqlc.arg(name), sqlc.narg(entity_id), sqlc.narg(created_by))
RETURNING id;

-- name: DeleteCompanyHoliday :execrows
DELETE FROM company_holidays WHERE id = $1;

-- The queries below are for hrisctl (hris_owner, no tenant): the platform
-- holidays import.

-- name: UpsertHoliday :one
-- No row comes back when the stored row already has this name and source.
INSERT INTO holidays (date, name, type, source)
VALUES (sqlc.arg(date), sqlc.arg(name), sqlc.arg(type), sqlc.arg(source))
ON CONFLICT (date, type) DO UPDATE
SET name = excluded.name, source = excluded.source
WHERE holidays.name IS DISTINCT FROM excluded.name OR holidays.source IS DISTINCT FROM excluded.source
RETURNING (xmax = 0) AS inserted;

-- name: DeleteHolidaysExcept :execrows
-- Removes the holidays of a date range whose "date|type" key is not in
-- keep_keys (hrisctl holidays import --replace).
DELETE FROM holidays
WHERE date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
  AND (to_char(date, 'YYYY-MM-DD') || '|' || type) <> ALL(sqlc.arg(keep_keys)::text[]);
