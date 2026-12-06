-- Organisation structure (HRIS-007): branches of an entity, nested
-- departments, positions and grades. entities already exists (00002).
--
-- Business tables: tenant_id NOT NULL, Row Level Security enabled and
-- forced with the tenant_isolation policy, composite foreign keys
-- (tenant_id, parent_id) so a row never points into another tenant.
-- Deletes are RESTRICT: the service refuses with a clear message first
-- (active employees, child departments, positions), and the keys catch
-- what it does not know about yet.
--
-- Columns marked [enc] hold ciphertext from internal/fieldcrypt.

-- +goose Up

CREATE TABLE branches (
    id                   uuid             PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            uuid             NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    entity_id            uuid             NOT NULL,
    name                 text             NOT NULL
        CHECK (btrim(name) <> '' AND char_length(name) <= 120),
    address              text,
    timezone             text             NOT NULL
        CHECK (timezone IN ('Asia/Jakarta', 'Asia/Makassar', 'Asia/Jayapura')),
    lat                  double precision CHECK (lat BETWEEN -90 AND 90),
    lng                  double precision CHECK (lng BETWEEN -180 AND 180),
    geofence_radius_m    integer          NOT NULL DEFAULT 100
        CHECK (geofence_radius_m BETWEEN 10 AND 10000),
    min_wage_region_code text             REFERENCES min_wage_regions (code) ON DELETE RESTRICT,
    created_at           timestamptz      NOT NULL DEFAULT now(),
    updated_at           timestamptz      NOT NULL DEFAULT now(),
    created_by           uuid,
    UNIQUE (tenant_id, id),
    CHECK ((lat IS NULL) = (lng IS NULL)),
    FOREIGN KEY (tenant_id, entity_id) REFERENCES entities (tenant_id, id) ON DELETE RESTRICT
);
CREATE UNIQUE INDEX branches_entity_name_key ON branches (tenant_id, entity_id, lower(name));

CREATE TABLE departments (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    -- NULL for a top-level department.
    parent_id   uuid,
    name        text        NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 120),
    cost_center text,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    created_by  uuid,
    UNIQUE (tenant_id, id),
    CHECK (parent_id <> id),
    FOREIGN KEY (tenant_id, parent_id) REFERENCES departments (tenant_id, id) ON DELETE RESTRICT
);
-- Names are unique among siblings; top-level departments are siblings too.
CREATE UNIQUE INDEX departments_parent_name_key ON departments (tenant_id, parent_id, lower(name)) NULLS NOT DISTINCT;
CREATE INDEX departments_parent_idx ON departments (tenant_id, parent_id);

CREATE TABLE positions (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    -- NULL for a position used across departments.
    department_id uuid,
    name          text        NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 120),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    created_by    uuid,
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, department_id) REFERENCES departments (tenant_id, id) ON DELETE RESTRICT
);
CREATE UNIQUE INDEX positions_department_name_key ON positions (tenant_id, department_id, lower(name)) NULLS NOT DISTINCT;
CREATE INDEX positions_department_idx ON positions (tenant_id, department_id);

-- The salary range is a salary amount: encrypted like salaries, shown and
-- set only through organization.grade_salary.* (Super Admin, Payroll
-- Admin). The service checks salary_min <= salary_max before sealing.
CREATE TABLE grades (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    name       text        NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 50),
    salary_min bytea,      -- [enc] whole rupiah as a decimal string
    salary_max bytea,      -- [enc] whole rupiah as a decimal string
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    created_by uuid,
    UNIQUE (tenant_id, id)
);
CREATE UNIQUE INDEX grades_name_key ON grades (tenant_id, lower(name));

CREATE TRIGGER branches_set_updated_at BEFORE UPDATE ON branches
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER departments_set_updated_at BEFORE UPDATE ON departments
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER positions_set_updated_at BEFORE UPDATE ON positions
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER grades_set_updated_at BEFORE UPDATE ON grades
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE branches    ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE departments ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE positions   ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE grades      ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON branches
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON departments
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON positions
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON grades
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());

GRANT SELECT, INSERT, UPDATE, DELETE ON branches, departments, positions, grades TO hris_app;

-- +goose Down
DROP TABLE grades;
DROP TABLE positions;
DROP TABLE departments;
DROP TABLE branches;
