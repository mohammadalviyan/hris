-- K04 CSV import (HRIS-012). Imports are limited to the transaction's user
-- (owner_user_id = app_user_id()) and to those that have not expired; rows
-- are reached through their import. RLS limits both to the tenant.

-- name: DeleteExpiredImports :exec
-- Lazy cleanup: every expired import of the tenant, whoever owns it,
-- except one whose commit still holds a live lease.
DELETE FROM employee_imports
WHERE expires_at <= now() AND (status <> 'committing' OR commit_lease_until <= now());

-- name: LockImportOwner :exec
-- Serializes import creation per owner, so the active-import limit holds.
SELECT pg_advisory_xact_lock(hashtextextended('employee_imports.owner:' || app_user_id()::text, 0));

-- name: CountActiveImports :one
SELECT count(*) FROM employee_imports
WHERE owner_user_id = app_user_id() AND expires_at > now() AND status <> 'committed';

-- name: InsertImport :one
INSERT INTO employee_imports (id, tenant_id, owner_user_id, file_name, delimiter, headers, mapping, expires_at)
VALUES (
    sqlc.arg(id), sqlc.arg(tenant_id), app_user_id(), sqlc.arg(file_name), sqlc.arg(delimiter),
    sqlc.arg(headers), sqlc.arg(mapping), now() + interval '24 hours'
)
RETURNING *;

-- name: InsertImportRows :exec
INSERT INTO employee_import_rows (tenant_id, import_id, line, cells)
SELECT sqlc.arg(tenant_id), sqlc.arg(import_id), unnest(sqlc.arg(lines)::integer[]), unnest(sqlc.arg(cells)::bytea[]);

-- name: GetImport :one
SELECT * FROM employee_imports
WHERE id = sqlc.arg(id) AND owner_user_id = app_user_id() AND expires_at > now();

-- name: GetImportForUpdate :one
SELECT * FROM employee_imports
WHERE id = sqlc.arg(id) AND owner_user_id = app_user_id() AND expires_at > now()
FOR UPDATE;

-- name: ListImportRows :many
SELECT r.* FROM employee_import_rows r
JOIN employee_imports i ON i.tenant_id = r.tenant_id AND i.id = r.import_id
WHERE r.import_id = sqlc.arg(import_id) AND i.owner_user_id = app_user_id()
ORDER BY r.line;

-- name: SetImportMapping :exec
UPDATE employee_imports SET mapping = sqlc.arg(mapping), status = sqlc.arg(status)
WHERE id = sqlc.arg(id) AND owner_user_id = app_user_id();

-- name: SetImportRowResults :exec
-- Validation result of many rows at once.
UPDATE employee_import_rows r SET status = u.status, errors = u.errors
FROM (
    SELECT unnest(sqlc.arg(lines)::integer[]) AS line, unnest(sqlc.arg(statuses)::text[]) AS status,
           unnest(sqlc.arg(errors)::jsonb[]) AS errors
) AS u
WHERE r.import_id = sqlc.arg(import_id) AND r.line = u.line
  AND EXISTS (SELECT 1 FROM employee_imports i WHERE i.tenant_id = r.tenant_id AND i.id = r.import_id AND i.owner_user_id = app_user_id());

-- name: StartImportCommit :exec
-- The report stays available for 24 hours after the commit starts.
UPDATE employee_imports SET
    status = 'committing',
    commit_lease_until = sqlc.arg(lease_until),
    expires_at = greatest(expires_at, now() + interval '24 hours')
WHERE id = sqlc.arg(id) AND owner_user_id = app_user_id();

-- name: RenewImportLease :execrows
UPDATE employee_imports SET commit_lease_until = sqlc.arg(lease_until)
WHERE id = sqlc.arg(id) AND owner_user_id = app_user_id() AND status = 'committing';

-- name: FinishImportCommit :execrows
UPDATE employee_imports SET status = 'committed', commit_lease_until = NULL, committed_at = now()
WHERE id = sqlc.arg(id) AND owner_user_id = app_user_id() AND status = 'committing';

-- name: LockImportRow :one
-- The row a commit works on; the lock makes two commit runs take turns,
-- and the second sees the row already created.
SELECT r.* FROM employee_import_rows r
JOIN employee_imports i ON i.tenant_id = r.tenant_id AND i.id = r.import_id
WHERE r.import_id = sqlc.arg(import_id) AND r.line = sqlc.arg(line) AND i.owner_user_id = app_user_id()
FOR UPDATE OF r;

-- name: MarkImportRowCreated :exec
UPDATE employee_import_rows SET status = 'created', employee_id = sqlc.arg(employee_id), errors = '[]'
WHERE import_id = sqlc.arg(import_id) AND line = sqlc.arg(line);

-- name: MarkImportRowFailed :exec
UPDATE employee_import_rows SET status = 'failed', errors = sqlc.arg(errors)
WHERE import_id = sqlc.arg(import_id) AND line = sqlc.arg(line) AND status IN ('valid', 'failed');

-- name: DeleteImport :exec
DELETE FROM employee_imports WHERE id = sqlc.arg(id) AND owner_user_id = app_user_id();

-- Lookups for validation: the organization by name and what must stay
-- unique, fetched once per validation run.

-- name: ImportEntities :many
SELECT id, legal_name FROM entities;

-- name: ImportBranches :many
SELECT id, entity_id, name, min_wage_region_code FROM branches;

-- name: ImportDepartments :many
SELECT id, name FROM departments;

-- name: ImportPositions :many
SELECT id, name, department_id FROM positions;

-- name: ImportGrades :many
SELECT id, name FROM grades;

-- name: EmployeesByNumbers :many
SELECT id, lower(employee_number)::text AS number, status FROM employees
WHERE lower(employee_number) = ANY(sqlc.arg(numbers)::text[]);

-- name: EmailsTaken :many
SELECT email FROM employees WHERE email = ANY(sqlc.arg(emails)::text[]);

-- name: NiksTaken :many
SELECT nik_bidx FROM employees WHERE nik_bidx = ANY(sqlc.arg(bidx)::bytea[]);

-- name: NpwpsTaken :many
SELECT DISTINCT npwp_bidx FROM employee_tax_profiles WHERE npwp_bidx = ANY(sqlc.arg(bidx)::bytea[]);
