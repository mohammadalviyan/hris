-- Employees (HRIS-008): the employee record, effective-dated jobs,
-- contracts, family, effective-dated tax profiles, BPJS, bank accounts,
-- documents, pending uploads and effective-dated salary assignments.
--
-- Business tables: tenant_id NOT NULL, Row Level Security enabled and
-- forced with the tenant_isolation policy, composite foreign keys
-- (tenant_id, parent_id) so a row never points into another tenant.
-- employee_jobs points at its branch through (tenant_id, entity_id,
-- branch_id), so a job's branch always belongs to the job's entity.
-- Employees are never deleted (status inactive keeps them for payroll and
-- tax); keys are RESTRICT.
--
-- Effective-dated rows (jobs, tax profiles, salaries) are never updated in
-- place by a change: a change inserts a row with a new effective_from. The
-- row in force on a day is the one with the latest effective_from on or
-- before it; the *_current views give the row in force today in
-- Asia/Jakarta (WIB). The views are security_invoker, so RLS of the
-- caller applies.
--
-- Columns marked [enc] hold ciphertext from internal/fieldcrypt; *_bidx
-- are its blind indexes (HMAC), used for uniqueness and equality lookups.

-- +goose Up

-- employee_jobs refers to (tenant_id, entity_id, id) of branches.
ALTER TABLE branches ADD CONSTRAINT branches_tenant_entity_id_key UNIQUE (tenant_id, entity_id, id);

CREATE TABLE employees (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    employee_number  text        NOT NULL
        CHECK (employee_number ~ '^[0-9A-Za-z][0-9A-Za-z./_\-]{0,29}$'),
    full_name        text        NOT NULL CHECK (btrim(full_name) <> '' AND char_length(full_name) <= 200),
    nik              bytea       NOT NULL, -- [enc] 16 digits
    nik_bidx         bytea       NOT NULL,
    birth_place      text,
    birth_date       date,
    gender           text        CHECK (gender IN ('male', 'female')),
    religion         text        CHECK (religion IN ('islam', 'protestant', 'catholic', 'hindu', 'buddhist', 'confucian', 'other')),
    marital_status   text        CHECK (marital_status IN ('single', 'married', 'divorced', 'widowed')),
    -- Stored lower-case; unique per tenant.
    email            text        NOT NULL CHECK (email = lower(email) AND position('@' IN email) > 1),
    phone            text,
    address          text,
    photo_object_key text,
    join_date        date        NOT NULL,
    status           text        NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'inactive')),
    end_date         date,
    end_reason       text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    created_by       uuid,
    UNIQUE (tenant_id, id),
    CHECK (status = 'active' OR end_date IS NOT NULL),
    CHECK (end_date IS NULL OR end_date >= join_date)
);
CREATE UNIQUE INDEX employees_number_key ON employees (tenant_id, lower(employee_number));
CREATE UNIQUE INDEX employees_email_key ON employees (tenant_id, email);
-- One record per person: the same NIK twice is a duplicate (rehire
-- reactivates the old record).
CREATE UNIQUE INDEX employees_nik_bidx_key ON employees (tenant_id, nik_bidx);
CREATE INDEX employees_name_idx ON employees (tenant_id, lower(full_name));

CREATE TABLE employee_jobs (
    id                  uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    employee_id         uuid        NOT NULL,
    effective_from      date        NOT NULL,
    entity_id           uuid        NOT NULL,
    branch_id           uuid        NOT NULL,
    department_id       uuid,
    position_id         uuid,
    grade_id            uuid,
    manager_employee_id uuid,
    work_pattern        text        NOT NULL CHECK (work_pattern IN ('5_day', '6_day')),
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    created_by          uuid,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, employee_id, effective_from),
    CHECK (manager_employee_id IS NULL OR manager_employee_id <> employee_id),
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (tenant_id, entity_id) REFERENCES entities (tenant_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (tenant_id, entity_id, branch_id) REFERENCES branches (tenant_id, entity_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (tenant_id, department_id) REFERENCES departments (tenant_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (tenant_id, position_id) REFERENCES positions (tenant_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (tenant_id, grade_id) REFERENCES grades (tenant_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (tenant_id, manager_employee_id) REFERENCES employees (tenant_id, id) ON DELETE RESTRICT
);
CREATE INDEX employee_jobs_manager_idx ON employee_jobs (tenant_id, manager_employee_id);
CREATE INDEX employee_jobs_branch_idx ON employee_jobs (tenant_id, branch_id);
CREATE INDEX employee_jobs_department_idx ON employee_jobs (tenant_id, department_id);
CREATE INDEX employee_jobs_position_idx ON employee_jobs (tenant_id, position_id);
CREATE INDEX employee_jobs_grade_idx ON employee_jobs (tenant_id, grade_id);

CREATE TABLE employment_contracts (
    id                  uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    employee_id         uuid        NOT NULL,
    type                text        NOT NULL CHECK (type IN ('pkwtt', 'pkwt', 'probation')),
    start_date          date        NOT NULL,
    end_date            date,
    -- The contract this one extends, of the same employee.
    extension_of_id     uuid,
    document_object_key text,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    created_by          uuid,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, employee_id, id),
    CHECK ((type = 'pkwtt') = (end_date IS NULL)),
    CHECK (end_date IS NULL OR end_date >= start_date),
    CHECK (extension_of_id IS NULL OR extension_of_id <> id),
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (tenant_id, employee_id, extension_of_id)
        REFERENCES employment_contracts (tenant_id, employee_id, id) ON DELETE RESTRICT
);
CREATE INDEX employment_contracts_employee_idx ON employment_contracts (tenant_id, employee_id, start_date);

CREATE TABLE employee_family (
    id                uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    employee_id       uuid        NOT NULL,
    name              text        NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 200),
    relation          text        NOT NULL CHECK (relation IN ('spouse', 'child', 'parent', 'sibling', 'other')),
    birth_date        date,
    is_tax_dependent  boolean     NOT NULL DEFAULT false,
    is_bpjs_dependent boolean     NOT NULL DEFAULT false,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    created_by        uuid,
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id) ON DELETE RESTRICT
);
CREATE INDEX employee_family_employee_idx ON employee_family (tenant_id, employee_id);

CREATE TABLE employee_tax_profiles (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    employee_id    uuid        NOT NULL,
    effective_from date        NOT NULL,
    npwp           bytea,      -- [enc] 16 digits; NULL without NPWP
    npwp_bidx      bytea,
    ptkp_status    text        NOT NULL
        CHECK (ptkp_status IN ('TK/0', 'TK/1', 'TK/2', 'TK/3', 'K/0', 'K/1', 'K/2', 'K/3')),
    -- TER category of PP 58/2023 (docs/05-payroll-rules.md), derived.
    ter_category   text        NOT NULL GENERATED ALWAYS AS (
        CASE
            WHEN ptkp_status IN ('TK/0', 'TK/1', 'K/0') THEN 'A'
            WHEN ptkp_status = 'K/3' THEN 'C'
            ELSE 'B'
        END) STORED,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    created_by     uuid,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, employee_id, effective_from),
    CHECK ((npwp IS NULL) = (npwp_bidx IS NULL)),
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id) ON DELETE RESTRICT
);
-- Not unique: the history of one employee repeats the NPWP. The service
-- refuses an NPWP already used by another employee.
CREATE INDEX employee_tax_profiles_npwp_bidx_idx ON employee_tax_profiles (tenant_id, npwp_bidx);

CREATE TABLE employee_bpjs (
    id                 uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    employee_id        uuid        NOT NULL,
    bpjs_tk_number     text        CHECK (bpjs_tk_number ~ '^[0-9]{8,20}$'),
    bpjs_kes_number    text        CHECK (bpjs_kes_number ~ '^[0-9]{8,20}$'),
    jp_enrolled        boolean     NOT NULL DEFAULT true,
    extra_family_count integer     NOT NULL DEFAULT 0 CHECK (extra_family_count BETWEEN 0 AND 10),
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    created_by         uuid,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, employee_id),
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id) ON DELETE RESTRICT
);

CREATE TABLE employee_bank_accounts (
    id             uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    employee_id    uuid        NOT NULL,
    bank_code      text        NOT NULL CHECK (bank_code ~ '^[0-9]{3}$'),
    account_number bytea       NOT NULL, -- [enc] digits
    account_name   text        NOT NULL CHECK (btrim(account_name) <> '' AND char_length(account_name) <= 200),
    is_primary     boolean     NOT NULL DEFAULT false,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    created_by     uuid,
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id) ON DELETE RESTRICT
);
CREATE INDEX employee_bank_accounts_employee_idx ON employee_bank_accounts (tenant_id, employee_id);
CREATE UNIQUE INDEX employee_bank_accounts_primary_key ON employee_bank_accounts (tenant_id, employee_id) WHERE is_primary;

-- Presigned uploads handed out by POST /employees/{id}/uploads. The second
-- step (document, contract, photo) must name an object_key issued here for
-- the same employee and purpose, so a client cannot attach another
-- tenant's or employee's object.
CREATE TABLE employee_uploads (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    employee_id  uuid        NOT NULL,
    purpose      text        NOT NULL CHECK (purpose IN ('document', 'contract', 'photo')),
    object_key   text        NOT NULL,
    file_name    text        NOT NULL CHECK (btrim(file_name) <> '' AND char_length(file_name) <= 200),
    content_type text        NOT NULL CHECK (content_type IN ('application/pdf', 'image/jpeg', 'image/png')),
    size_bytes   bigint      NOT NULL CHECK (size_bytes BETWEEN 1 AND 10485760),
    expires_at   timestamptz NOT NULL,
    used_at      timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    created_by   uuid,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, object_key),
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id) ON DELETE RESTRICT
);

CREATE TABLE employee_documents (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    employee_id  uuid        NOT NULL,
    type         text        NOT NULL CHECK (type IN ('ktp', 'kk', 'npwp', 'ijazah', 'certificate', 'health', 'other')),
    object_key   text        NOT NULL,
    file_name    text        NOT NULL,
    content_type text        NOT NULL,
    size_bytes   bigint      NOT NULL CHECK (size_bytes > 0),
    expires_at   date,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    created_by   uuid,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, object_key),
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id) ON DELETE RESTRICT
);
CREATE INDEX employee_documents_employee_idx ON employee_documents (tenant_id, employee_id);

-- Salary per employee, effective-dated (docs/03-data-model.md#gaji). Read
-- and written only by Super Admin and Payroll Admin (decision #11).
-- salary_assignment_items lands with salary components (HRIS-025).
CREATE TABLE salary_assignments (
    id                    uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id             uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    employee_id           uuid        NOT NULL,
    effective_from        date        NOT NULL,
    base_salary           bytea       NOT NULL, -- [enc] whole rupiah as a decimal string
    -- Set when the base salary was saved below the branch minimum wage.
    below_min_wage_reason text        CHECK (below_min_wage_reason IS NULL OR btrim(below_min_wage_reason) <> ''),
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    created_by            uuid,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, employee_id, effective_from),
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id) ON DELETE RESTRICT
);

-- Rows in force today (WIB). DISTINCT ON keeps the latest effective_from
-- per employee that is not in the future.
CREATE VIEW employee_current_jobs WITH (security_invoker = true) AS
SELECT DISTINCT ON (j.tenant_id, j.employee_id) j.*
FROM employee_jobs j
WHERE j.effective_from <= (now() AT TIME ZONE 'Asia/Jakarta')::date
ORDER BY j.tenant_id, j.employee_id, j.effective_from DESC;

CREATE VIEW employee_current_contracts WITH (security_invoker = true) AS
SELECT DISTINCT ON (c.tenant_id, c.employee_id) c.*
FROM employment_contracts c
WHERE c.start_date <= (now() AT TIME ZONE 'Asia/Jakarta')::date
ORDER BY c.tenant_id, c.employee_id, c.start_date DESC, c.created_at DESC;

CREATE VIEW employee_current_salaries WITH (security_invoker = true) AS
SELECT DISTINCT ON (s.tenant_id, s.employee_id) s.*
FROM salary_assignments s
WHERE s.effective_from <= (now() AT TIME ZONE 'Asia/Jakarta')::date
ORDER BY s.tenant_id, s.employee_id, s.effective_from DESC;

CREATE TRIGGER employees_set_updated_at BEFORE UPDATE ON employees
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER employee_jobs_set_updated_at BEFORE UPDATE ON employee_jobs
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER employment_contracts_set_updated_at BEFORE UPDATE ON employment_contracts
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER employee_family_set_updated_at BEFORE UPDATE ON employee_family
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER employee_tax_profiles_set_updated_at BEFORE UPDATE ON employee_tax_profiles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER employee_bpjs_set_updated_at BEFORE UPDATE ON employee_bpjs
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER employee_bank_accounts_set_updated_at BEFORE UPDATE ON employee_bank_accounts
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER employee_uploads_set_updated_at BEFORE UPDATE ON employee_uploads
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER employee_documents_set_updated_at BEFORE UPDATE ON employee_documents
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER salary_assignments_set_updated_at BEFORE UPDATE ON salary_assignments
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE employees              ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE employee_jobs          ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE employment_contracts   ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE employee_family        ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE employee_tax_profiles  ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE employee_bpjs          ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE employee_bank_accounts ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE employee_uploads       ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE employee_documents     ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE salary_assignments     ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON employees
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON employee_jobs
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON employment_contracts
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON employee_family
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON employee_tax_profiles
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON employee_bpjs
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON employee_bank_accounts
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON employee_uploads
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON employee_documents
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON salary_assignments
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());

GRANT SELECT, INSERT, UPDATE, DELETE ON
    employees, employee_jobs, employment_contracts, employee_family, employee_tax_profiles,
    employee_bpjs, employee_bank_accounts, employee_uploads, employee_documents, salary_assignments
    TO hris_app;
GRANT SELECT ON employee_current_jobs, employee_current_contracts, employee_current_salaries TO hris_app;

-- +goose Down
DROP VIEW employee_current_salaries;
DROP VIEW employee_current_contracts;
DROP VIEW employee_current_jobs;
DROP TABLE salary_assignments;
DROP TABLE employee_documents;
DROP TABLE employee_uploads;
DROP TABLE employee_bank_accounts;
DROP TABLE employee_bpjs;
DROP TABLE employee_tax_profiles;
DROP TABLE employee_family;
DROP TABLE employment_contracts;
DROP TABLE employee_jobs;
DROP TABLE employees;
ALTER TABLE branches DROP CONSTRAINT branches_tenant_entity_id_key;
