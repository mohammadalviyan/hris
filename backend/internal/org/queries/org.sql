-- Queries of the organisation module. Every query runs in a tenant
-- transaction, so Row Level Security limits it to the tenant; scope
-- predicates narrow entities and branches further (rbac.Filter).

-- name: GetCompanyProfile :one
SELECT display_name, timezone_default
FROM company_profiles
WHERE tenant_id = $1;

-- name: UpsertCompanyProfile :one
INSERT INTO company_profiles (tenant_id, display_name, timezone_default, created_by)
VALUES ($1, $2, $3, $4)
ON CONFLICT (tenant_id) DO UPDATE
SET display_name = excluded.display_name, timezone_default = excluded.timezone_default
RETURNING display_name, timezone_default;

-- name: ListEntities :many
SELECT id, legal_name, npwp, bpjs_tk_number, bpjs_kes_number, address, jkk_risk_rate
FROM entities
WHERE sqlc.arg(scope_all)::bool OR id = ANY(sqlc.arg(scope_entity_ids)::uuid[])
ORDER BY lower(legal_name), id;

-- name: GetEntity :one
SELECT id, legal_name, npwp, bpjs_tk_number, bpjs_kes_number, address, jkk_risk_rate
FROM entities
WHERE id = $1;

-- name: GetEntityForUpdate :one
SELECT id, legal_name, npwp, bpjs_tk_number, bpjs_kes_number, address, jkk_risk_rate
FROM entities
WHERE id = $1
FOR UPDATE;

-- name: CreateEntity :one
INSERT INTO entities (tenant_id, legal_name, npwp, npwp_bidx, bpjs_tk_number, bpjs_kes_number, address, jkk_risk_rate, created_by)
VALUES (
    sqlc.arg(tenant_id), sqlc.arg(legal_name), sqlc.narg(npwp), sqlc.narg(npwp_bidx),
    sqlc.narg(bpjs_tk_number), sqlc.narg(bpjs_kes_number), sqlc.narg(address),
    sqlc.arg(jkk_risk_rate)::text::numeric, sqlc.narg(created_by)
)
RETURNING id;

-- name: UpdateEntity :exec
UPDATE entities
SET legal_name = sqlc.arg(legal_name),
    -- NPWP changes only when set_npwp is true, so an update that leaves it
    -- alone keeps its ciphertext and blind index.
    npwp = CASE WHEN sqlc.arg(set_npwp)::bool THEN sqlc.narg(npwp) ELSE npwp END,
    npwp_bidx = CASE WHEN sqlc.arg(set_npwp)::bool THEN sqlc.narg(npwp_bidx) ELSE npwp_bidx END,
    bpjs_tk_number = sqlc.narg(bpjs_tk_number),
    bpjs_kes_number = sqlc.narg(bpjs_kes_number),
    address = sqlc.narg(address),
    jkk_risk_rate = sqlc.narg(jkk_risk_rate)::text::numeric
WHERE id = sqlc.arg(id);

-- name: ListBranches :many
SELECT b.id, b.entity_id, e.legal_name AS entity_name, b.name, b.address, b.timezone,
       b.lat, b.lng, b.geofence_radius_m, b.min_wage_region_code
FROM branches b
JOIN entities e ON e.tenant_id = b.tenant_id AND e.id = b.entity_id
WHERE (sqlc.arg(scope_all)::bool
       OR b.entity_id = ANY(sqlc.arg(scope_entity_ids)::uuid[])
       OR b.id = ANY(sqlc.arg(scope_branch_ids)::uuid[]))
  AND (sqlc.narg(entity_id)::uuid IS NULL OR b.entity_id = sqlc.narg(entity_id)::uuid)
ORDER BY lower(e.legal_name), e.id, lower(b.name), b.id;

-- name: GetBranch :one
SELECT b.id, b.entity_id, e.legal_name AS entity_name, b.name, b.address, b.timezone,
       b.lat, b.lng, b.geofence_radius_m, b.min_wage_region_code
FROM branches b
JOIN entities e ON e.tenant_id = b.tenant_id AND e.id = b.entity_id
WHERE b.id = $1;

-- name: GetBranchForUpdate :one
SELECT b.id, b.entity_id, e.legal_name AS entity_name, b.name, b.address, b.timezone,
       b.lat, b.lng, b.geofence_radius_m, b.min_wage_region_code
FROM branches b
JOIN entities e ON e.tenant_id = b.tenant_id AND e.id = b.entity_id
WHERE b.id = $1
FOR UPDATE OF b;

-- name: CreateBranch :one
INSERT INTO branches (tenant_id, entity_id, name, address, timezone, lat, lng, geofence_radius_m, min_wage_region_code, created_by)
VALUES (
    sqlc.arg(tenant_id), sqlc.arg(entity_id), sqlc.arg(name), sqlc.narg(address), sqlc.arg(timezone),
    sqlc.narg(lat), sqlc.narg(lng), sqlc.arg(geofence_radius_m), sqlc.narg(min_wage_region_code), sqlc.narg(created_by)
)
RETURNING id;

-- name: UpdateBranch :exec
UPDATE branches
SET name = sqlc.arg(name),
    address = sqlc.narg(address),
    timezone = sqlc.arg(timezone),
    lat = sqlc.narg(lat),
    lng = sqlc.narg(lng),
    geofence_radius_m = sqlc.arg(geofence_radius_m),
    min_wage_region_code = sqlc.narg(min_wage_region_code)
WHERE id = sqlc.arg(id);

-- name: BranchRequiresGeofence :one
-- Whether the attendance policy of the branch (HRIS-014) requires a
-- geofence, so its coordinates must stay.
SELECT EXISTS (SELECT 1 FROM attendance_policies WHERE branch_id = $1 AND require_geofence);

-- name: DeleteBranch :execrows
DELETE FROM branches WHERE id = $1;

-- name: DeleteUserScopesOf :execrows
-- user_scopes.scope_id has no foreign key (it points at an entity, branch
-- or department), so scopes of a deleted row are removed with it.
DELETE FROM user_scopes WHERE scope_type = $1 AND scope_id = $2;

-- name: MinWageRegionExists :one
SELECT EXISTS (SELECT 1 FROM min_wage_regions WHERE code = $1);

-- name: ListDepartments :many
SELECT id, parent_id, name, cost_center
FROM departments
ORDER BY lower(name), id;

-- name: GetDepartment :one
SELECT id, parent_id, name, cost_center
FROM departments
WHERE id = $1;

-- name: GetDepartmentForUpdate :one
SELECT id, parent_id, name, cost_center
FROM departments
WHERE id = $1
FOR UPDATE;

-- name: LockDepartmentTree :exec
-- Serializes changes to the department tree of a tenant, so two moves
-- cannot form a cycle or pass the depth limit together.
SELECT pg_advisory_xact_lock(hashtextextended('departments:' || sqlc.arg(tenant_id)::uuid::text, 0));

-- name: DepartmentDepth :one
-- Levels from the department up to its top-level ancestor (1 for a
-- top-level department).
WITH RECURSIVE up AS (
    SELECT d.id, d.parent_id, 1 AS depth FROM departments d WHERE d.id = sqlc.arg(id)
    UNION ALL
    SELECT p.id, p.parent_id, up.depth + 1
    FROM departments p JOIN up ON p.id = up.parent_id
    WHERE up.depth < 100
)
SELECT max(depth)::int AS depth FROM up;

-- name: DepartmentSubtree :many
-- The department and every descendant with its level below it (0 for the
-- department itself).
WITH RECURSIVE down AS (
    SELECT d.id, 0 AS level FROM departments d WHERE d.id = sqlc.arg(id)
    UNION ALL
    SELECT c.id, down.level + 1
    FROM departments c JOIN down ON c.parent_id = down.id
    WHERE down.level < 100
)
SELECT id, level::int AS level FROM down;

-- name: CreateDepartment :one
INSERT INTO departments (tenant_id, parent_id, name, cost_center, created_by)
VALUES (sqlc.arg(tenant_id), sqlc.narg(parent_id), sqlc.arg(name), sqlc.narg(cost_center), sqlc.narg(created_by))
RETURNING id;

-- name: UpdateDepartment :exec
UPDATE departments
SET parent_id = sqlc.narg(parent_id), name = sqlc.arg(name), cost_center = sqlc.narg(cost_center)
WHERE id = sqlc.arg(id);

-- name: CountChildDepartments :one
SELECT count(*) FROM departments WHERE parent_id = $1;

-- name: CountDepartmentPositions :one
SELECT count(*) FROM positions WHERE department_id = $1;

-- name: DeleteDepartment :execrows
DELETE FROM departments WHERE id = $1;

-- name: ListPositions :many
SELECT id, department_id, name
FROM positions
ORDER BY lower(name), id;

-- name: GetPositionForUpdate :one
SELECT id, department_id, name
FROM positions
WHERE id = $1
FOR UPDATE;

-- name: CreatePosition :one
INSERT INTO positions (tenant_id, department_id, name, created_by)
VALUES (sqlc.arg(tenant_id), sqlc.narg(department_id), sqlc.arg(name), sqlc.narg(created_by))
RETURNING id;

-- name: UpdatePosition :exec
UPDATE positions SET department_id = sqlc.narg(department_id), name = sqlc.arg(name)
WHERE id = sqlc.arg(id);

-- name: DeletePosition :execrows
DELETE FROM positions WHERE id = $1;

-- name: ListGrades :many
SELECT id, name, salary_min, salary_max
FROM grades
ORDER BY lower(name), id;

-- name: GetGradeForUpdate :one
SELECT id, name, salary_min, salary_max
FROM grades
WHERE id = $1
FOR UPDATE;

-- name: CreateGrade :one
INSERT INTO grades (tenant_id, name, salary_min, salary_max, created_by)
VALUES (sqlc.arg(tenant_id), sqlc.arg(name), sqlc.narg(salary_min), sqlc.narg(salary_max), sqlc.narg(created_by))
RETURNING id;

-- name: UpdateGrade :exec
UPDATE grades SET name = sqlc.arg(name), salary_min = sqlc.narg(salary_min), salary_max = sqlc.narg(salary_max)
WHERE id = sqlc.arg(id);

-- name: DeleteGrade :execrows
DELETE FROM grades WHERE id = $1;
