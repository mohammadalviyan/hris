-- Queries of the employee module (HRIS-008). Every query runs inside a
-- tenant transaction, so RLS limits rows to the request's tenant. The
-- caller's reach (rbac.Filter) is applied by the service: Filter.Allows on
-- a loaded placement, Filter.SQL in the hand-written list queries.

-- name: Today :one
SELECT (now() AT TIME ZONE 'Asia/Jakarta')::date AS today;

-- name: LockEmployeeNumbers :exec
SELECT pg_advisory_xact_lock(hashtextextended('employees.employee_number:' || sqlc.arg(tenant_id)::uuid::text, 0));

-- name: NextEmployeeNumber :one
SELECT (coalesce(max(employee_number::bigint), 0) + 1)::bigint AS next
FROM employees
WHERE employee_number ~ '^[0-9]{1,15}$';

-- name: EmployeeNumberTaken :one
SELECT EXISTS (
    SELECT 1 FROM employees
    WHERE lower(employee_number) = lower(sqlc.arg(employee_number)) AND id <> sqlc.arg(except_id)
) AS taken;

-- name: EmailTaken :one
SELECT EXISTS (SELECT 1 FROM employees WHERE email = sqlc.arg(email) AND id <> sqlc.arg(except_id)) AS taken;

-- name: NikTaken :one
SELECT EXISTS (SELECT 1 FROM employees WHERE nik_bidx = sqlc.arg(nik_bidx) AND id <> sqlc.arg(except_id)) AS taken;

-- name: InsertEmployee :one
INSERT INTO employees (
    tenant_id, employee_number, full_name, nik, nik_bidx, birth_place, birth_date, gender, religion,
    marital_status, email, phone, address, join_date, created_by
) VALUES (
    sqlc.arg(tenant_id), sqlc.arg(employee_number), sqlc.arg(full_name), sqlc.arg(nik), sqlc.arg(nik_bidx),
    sqlc.narg(birth_place), sqlc.narg(birth_date), sqlc.narg(gender), sqlc.narg(religion),
    sqlc.narg(marital_status), sqlc.arg(email), sqlc.narg(phone), sqlc.narg(address), sqlc.arg(join_date),
    sqlc.narg(created_by)
)
RETURNING id;

-- name: GetEmployee :one
SELECT * FROM employees WHERE id = $1;

-- name: GetEmployeeForUpdate :one
SELECT * FROM employees WHERE id = $1 FOR UPDATE;

-- name: UpdateEmployee :exec
UPDATE employees SET
    employee_number = sqlc.arg(employee_number),
    full_name = sqlc.arg(full_name),
    nik = sqlc.arg(nik),
    nik_bidx = sqlc.arg(nik_bidx),
    birth_place = sqlc.narg(birth_place),
    birth_date = sqlc.narg(birth_date),
    gender = sqlc.narg(gender),
    religion = sqlc.narg(religion),
    marital_status = sqlc.narg(marital_status),
    email = sqlc.arg(email),
    phone = sqlc.narg(phone),
    address = sqlc.narg(address),
    photo_object_key = sqlc.narg(photo_object_key),
    join_date = sqlc.arg(join_date),
    status = sqlc.arg(status),
    end_date = sqlc.narg(end_date),
    end_reason = sqlc.narg(end_reason)
WHERE id = sqlc.arg(id);

-- name: EmployeePlacement :one
-- Where the employee sits today, for Filter.Allows: the job in force
-- (none when the first job starts in the future).
SELECT e.id, e.join_date, e.status, j.entity_id, j.branch_id, j.department_id, j.manager_employee_id
FROM employees e
LEFT JOIN employee_current_jobs j ON j.employee_id = e.id
WHERE e.id = $1;

-- name: EarliestDatedRow :one
-- The earliest effective date among jobs and salaries, which join_date
-- may not pass.
-- 9999-12-31 when there is none.
SELECT coalesce(least(
    (SELECT min(j.effective_from) FROM employee_jobs j WHERE j.employee_id = sqlc.arg(employee_id)::uuid),
    (SELECT min(s.effective_from) FROM salary_assignments s WHERE s.employee_id = sqlc.arg(employee_id)::uuid)
), '9999-12-31')::date AS earliest;

-- name: EntityExists :one
SELECT EXISTS (SELECT 1 FROM entities WHERE id = $1) AS found;

-- name: BranchEntity :one
SELECT entity_id FROM branches WHERE id = $1;

-- name: DepartmentExists :one
SELECT EXISTS (SELECT 1 FROM departments WHERE id = $1) AS found;

-- name: PositionDepartment :one
SELECT department_id FROM positions WHERE id = $1;

-- name: GradeExists :one
SELECT EXISTS (SELECT 1 FROM grades WHERE id = $1) AS found;

-- name: ManagerChainReaches :one
-- Whether walking up the reporting line from start (through jobs in force
-- today) reaches target, i.e. making start the manager of target would
-- close a loop.
WITH RECURSIVE chain (id, depth) AS (
    SELECT sqlc.arg(start)::uuid, 0
    UNION ALL
    SELECT j.manager_employee_id, c.depth + 1
    FROM chain c
    JOIN employee_current_jobs j ON j.employee_id = c.id
    WHERE j.manager_employee_id IS NOT NULL AND c.depth < 100
)
SELECT EXISTS (SELECT 1 FROM chain WHERE id = sqlc.arg(target)::uuid) AS reaches;

-- name: InsertJob :one
INSERT INTO employee_jobs (
    tenant_id, employee_id, effective_from, entity_id, branch_id, department_id, position_id, grade_id,
    manager_employee_id, work_pattern, created_by
) VALUES (
    sqlc.arg(tenant_id), sqlc.arg(employee_id), sqlc.arg(effective_from), sqlc.arg(entity_id), sqlc.arg(branch_id),
    sqlc.narg(department_id), sqlc.narg(position_id), sqlc.narg(grade_id), sqlc.narg(manager_employee_id),
    sqlc.arg(work_pattern), sqlc.narg(created_by)
)
RETURNING id;

-- name: JobDateTaken :one
SELECT EXISTS (
    SELECT 1 FROM employee_jobs WHERE employee_id = sqlc.arg(employee_id) AND effective_from = sqlc.arg(effective_from)
) AS taken;

-- name: ListJobs :many
SELECT j.id, j.effective_from, j.entity_id, en.legal_name AS entity_name, j.branch_id, b.name AS branch_name,
       j.department_id, d.name AS department_name, j.position_id, p.name AS position_name,
       j.grade_id, g.name AS grade_name, j.manager_employee_id, m.full_name AS manager_name,
       m.employee_number AS manager_number, j.work_pattern, j.created_at,
       (cj.id IS NOT NULL)::bool AS is_current
FROM employee_jobs j
JOIN entities en ON en.id = j.entity_id
JOIN branches b ON b.id = j.branch_id
LEFT JOIN departments d ON d.id = j.department_id
LEFT JOIN positions p ON p.id = j.position_id
LEFT JOIN grades g ON g.id = j.grade_id
LEFT JOIN employees m ON m.id = j.manager_employee_id
LEFT JOIN employee_current_jobs cj ON cj.id = j.id
WHERE j.employee_id = $1
ORDER BY j.effective_from DESC;

-- name: JobBranchOn :one
-- The branch of the job in force on a day, or of the first job when the
-- day comes before every job, with its minimum-wage region.
SELECT b.id AS branch_id, b.name AS branch_name, b.min_wage_region_code
FROM employee_jobs j
JOIN branches b ON b.id = j.branch_id
WHERE j.employee_id = sqlc.arg(employee_id)
ORDER BY (j.effective_from <= sqlc.arg(day)::date) DESC,
         CASE WHEN j.effective_from <= sqlc.arg(day)::date THEN j.effective_from END DESC,
         j.effective_from ASC
LIMIT 1;

-- name: InsertContract :one
INSERT INTO employment_contracts (
    tenant_id, employee_id, type, start_date, end_date, extension_of_id, document_object_key, created_by
) VALUES (
    sqlc.arg(tenant_id), sqlc.arg(employee_id), sqlc.arg(type), sqlc.arg(start_date), sqlc.narg(end_date),
    sqlc.narg(extension_of_id), sqlc.narg(document_object_key), sqlc.narg(created_by)
)
RETURNING id;

-- name: ListContracts :many
SELECT c.*, (cc.id IS NOT NULL)::bool AS is_current
FROM employment_contracts c
LEFT JOIN employee_current_contracts cc ON cc.id = c.id
WHERE c.employee_id = $1
ORDER BY c.start_date DESC, c.created_at DESC;

-- name: GetContract :one
SELECT * FROM employment_contracts WHERE id = $1 AND employee_id = $2;

-- name: ListFamily :many
SELECT * FROM employee_family WHERE employee_id = $1 ORDER BY lower(name), id;

-- name: DeleteFamily :exec
DELETE FROM employee_family WHERE employee_id = $1;

-- name: InsertFamilyMember :exec
INSERT INTO employee_family (tenant_id, employee_id, name, relation, birth_date, is_tax_dependent, is_bpjs_dependent, created_by)
VALUES (sqlc.arg(tenant_id), sqlc.arg(employee_id), sqlc.arg(name), sqlc.arg(relation), sqlc.narg(birth_date),
        sqlc.arg(is_tax_dependent), sqlc.arg(is_bpjs_dependent), sqlc.narg(created_by));

-- name: ListTaxProfiles :many
SELECT t.*, (t.id = (
    SELECT c.id FROM employee_tax_profiles c
    WHERE c.employee_id = t.employee_id AND c.effective_from <= sqlc.arg(today)::date
    ORDER BY c.effective_from DESC LIMIT 1
))::bool AS is_current
FROM employee_tax_profiles t
WHERE t.employee_id = sqlc.arg(employee_id)
ORDER BY t.effective_from DESC;

-- name: CurrentTaxProfile :one
SELECT * FROM employee_tax_profiles
WHERE employee_id = sqlc.arg(employee_id) AND effective_from <= sqlc.arg(today)::date
ORDER BY effective_from DESC
LIMIT 1;

-- name: NpwpUsedByOther :one
SELECT EXISTS (
    SELECT 1 FROM employee_tax_profiles WHERE npwp_bidx = sqlc.arg(npwp_bidx) AND employee_id <> sqlc.arg(employee_id)
) AS used;

-- name: UpsertTaxProfile :exec
INSERT INTO employee_tax_profiles (tenant_id, employee_id, effective_from, npwp, npwp_bidx, ptkp_status, created_by)
VALUES (sqlc.arg(tenant_id), sqlc.arg(employee_id), sqlc.arg(effective_from), sqlc.narg(npwp), sqlc.narg(npwp_bidx),
        sqlc.arg(ptkp_status), sqlc.narg(created_by))
ON CONFLICT (tenant_id, employee_id, effective_from) DO UPDATE
SET npwp = excluded.npwp, npwp_bidx = excluded.npwp_bidx, ptkp_status = excluded.ptkp_status;

-- name: GetBpjs :one
SELECT * FROM employee_bpjs WHERE employee_id = $1;

-- name: UpsertBpjs :exec
INSERT INTO employee_bpjs (tenant_id, employee_id, bpjs_tk_number, bpjs_kes_number, jp_enrolled, extra_family_count, created_by)
VALUES (sqlc.arg(tenant_id), sqlc.arg(employee_id), sqlc.narg(bpjs_tk_number), sqlc.narg(bpjs_kes_number),
        sqlc.arg(jp_enrolled), sqlc.arg(extra_family_count), sqlc.narg(created_by))
ON CONFLICT (tenant_id, employee_id) DO UPDATE
SET bpjs_tk_number = excluded.bpjs_tk_number, bpjs_kes_number = excluded.bpjs_kes_number,
    jp_enrolled = excluded.jp_enrolled, extra_family_count = excluded.extra_family_count;

-- name: ListBankAccounts :many
SELECT * FROM employee_bank_accounts WHERE employee_id = $1 ORDER BY is_primary DESC, created_at, id;

-- name: GetBankAccount :one
SELECT * FROM employee_bank_accounts WHERE id = $1 AND employee_id = $2;

-- name: CountBankAccounts :one
SELECT count(*)::int AS n FROM employee_bank_accounts WHERE employee_id = $1;

-- name: ClearPrimaryBankAccount :exec
UPDATE employee_bank_accounts SET is_primary = false WHERE employee_id = $1 AND is_primary;

-- name: InsertBankAccount :one
INSERT INTO employee_bank_accounts (tenant_id, employee_id, bank_code, account_number, account_name, is_primary, created_by)
VALUES (sqlc.arg(tenant_id), sqlc.arg(employee_id), sqlc.arg(bank_code), sqlc.arg(account_number), sqlc.arg(account_name),
        sqlc.arg(is_primary), sqlc.narg(created_by))
RETURNING *;

-- name: UpdateBankAccount :one
UPDATE employee_bank_accounts SET account_name = sqlc.arg(account_name), is_primary = sqlc.arg(is_primary)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: DeleteBankAccount :exec
DELETE FROM employee_bank_accounts WHERE id = $1;

-- name: HasPrimaryBankAccount :one
SELECT EXISTS (SELECT 1 FROM employee_bank_accounts WHERE employee_id = $1 AND is_primary) AS found;

-- name: InsertUpload :exec
INSERT INTO employee_uploads (tenant_id, employee_id, purpose, object_key, file_name, content_type, size_bytes, expires_at, created_by)
VALUES (sqlc.arg(tenant_id), sqlc.arg(employee_id), sqlc.arg(purpose), sqlc.arg(object_key), sqlc.arg(file_name),
        sqlc.arg(content_type), sqlc.arg(size_bytes), sqlc.arg(expires_at), sqlc.narg(created_by));

-- name: GetUploadForUse :one
SELECT * FROM employee_uploads
WHERE object_key = sqlc.arg(object_key) AND employee_id = sqlc.arg(employee_id) AND purpose = sqlc.arg(purpose)
FOR UPDATE;

-- name: MarkUploadUsed :exec
UPDATE employee_uploads SET used_at = now() WHERE id = $1;

-- name: ListDocuments :many
SELECT * FROM employee_documents WHERE employee_id = $1 ORDER BY created_at DESC, id;

-- name: GetDocument :one
SELECT * FROM employee_documents WHERE id = $1 AND employee_id = $2;

-- name: InsertDocument :one
INSERT INTO employee_documents (tenant_id, employee_id, type, object_key, file_name, content_type, size_bytes, expires_at, created_by)
VALUES (sqlc.arg(tenant_id), sqlc.arg(employee_id), sqlc.arg(type), sqlc.arg(object_key), sqlc.arg(file_name),
        sqlc.arg(content_type), sqlc.arg(size_bytes), sqlc.narg(expires_at), sqlc.narg(created_by))
RETURNING *;

-- name: DeleteDocument :exec
DELETE FROM employee_documents WHERE id = $1;

-- name: ListSalaries :many
SELECT s.*, (cs.id IS NOT NULL)::bool AS is_current
FROM salary_assignments s
LEFT JOIN employee_current_salaries cs ON cs.id = s.id
WHERE s.employee_id = $1
ORDER BY s.effective_from DESC;

-- name: HasCurrentSalary :one
SELECT EXISTS (SELECT 1 FROM employee_current_salaries WHERE employee_id = $1) AS found;

-- name: SalaryDateTaken :one
SELECT EXISTS (
    SELECT 1 FROM salary_assignments WHERE employee_id = sqlc.arg(employee_id) AND effective_from = sqlc.arg(effective_from)
) AS taken;

-- name: InsertSalary :one
INSERT INTO salary_assignments (tenant_id, employee_id, effective_from, base_salary, below_min_wage_reason, created_by)
VALUES (sqlc.arg(tenant_id), sqlc.arg(employee_id), sqlc.arg(effective_from), sqlc.arg(base_salary),
        sqlc.narg(below_min_wage_reason), sqlc.narg(created_by))
RETURNING *;

-- name: MinWageRegion :one
SELECT code, name FROM min_wage_regions WHERE code = $1;

-- name: MinWageOn :one
SELECT amount, effective_from FROM rule_min_wages
WHERE region_code = sqlc.arg(region_code) AND effective_from <= sqlc.arg(day)::date
ORDER BY effective_from DESC
LIMIT 1;

-- name: CountActiveInBranch :one
SELECT count(*)::int AS n FROM employee_current_jobs j JOIN employees e ON e.id = j.employee_id
WHERE j.branch_id = $1 AND e.status = 'active';

-- name: CountActiveInDepartment :one
SELECT count(*)::int AS n FROM employee_current_jobs j JOIN employees e ON e.id = j.employee_id
WHERE j.department_id = $1 AND e.status = 'active';

-- name: CountActiveWithPosition :one
SELECT count(*)::int AS n FROM employee_current_jobs j JOIN employees e ON e.id = j.employee_id
WHERE j.position_id = $1 AND e.status = 'active';

-- name: CountActiveWithGrade :one
SELECT count(*)::int AS n FROM employee_current_jobs j JOIN employees e ON e.id = j.employee_id
WHERE j.grade_id = $1 AND e.status = 'active';

-- name: ListHistory :many
-- One page of the employee's audit entries, newest first, on
-- audit_logs_employee_idx. Only the given actions; the cursor is the
-- (at, id) of the last entry of the previous page. The actor name is the
-- linked employee's name, else the user's email.
SELECT a.id, a.at, a.actor_user_id, a.action, a.before, a.after,
       coalesce(ae.full_name, u.email, '')::text AS actor_name
FROM audit_logs a
LEFT JOIN users u ON u.id = a.actor_user_id
LEFT JOIN employees ae ON ae.id = u.employee_id
WHERE a.tenant_id = sqlc.arg(tenant_id)
  AND a.employee_id = sqlc.arg(employee_id)
  AND a.action = ANY(sqlc.arg(actions)::text[])
  AND (sqlc.narg(cursor_at)::timestamptz IS NULL
       OR (a.at, a.id) < (sqlc.narg(cursor_at)::timestamptz, sqlc.narg(cursor_id)::uuid))
ORDER BY a.at DESC, a.id DESC
LIMIT sqlc.arg(page_size);

-- name: HistoryRefNames :many
-- Names of the entities, branches, departments, positions, grades and
-- employees (managers) that history snapshots refer to by id.
SELECT id, legal_name AS name FROM entities WHERE id = ANY(sqlc.arg(ids)::uuid[])
UNION ALL SELECT id, name FROM branches WHERE id = ANY(sqlc.arg(ids)::uuid[])
UNION ALL SELECT id, name FROM departments WHERE id = ANY(sqlc.arg(ids)::uuid[])
UNION ALL SELECT id, name FROM positions WHERE id = ANY(sqlc.arg(ids)::uuid[])
UNION ALL SELECT id, name FROM grades WHERE id = ANY(sqlc.arg(ids)::uuid[])
UNION ALL SELECT id, full_name FROM employees WHERE id = ANY(sqlc.arg(ids)::uuid[]);
