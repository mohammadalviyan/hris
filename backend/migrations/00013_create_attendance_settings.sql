-- Attendance settings (HRIS-014, S02/S03): work schedules, the attendance
-- policy of each branch, platform holidays and company holidays.
--
-- work_schedules, attendance_policies and company_holidays are business
-- tables: tenant_id NOT NULL, Row Level Security enabled and forced with
-- the tenant_isolation policy, composite foreign keys (tenant_id, x_id).
--
-- holidays is a platform table like rule_*: no tenant_id, no RLS,
-- read-only for hris_app. hrisctl (hris_owner) fills it per year from the
-- SKB 3 Menteri on national holidays and cuti bersama
-- (`hrisctl holidays import`, seed files in backend/seed/holidays).

-- +goose Up

CREATE TABLE work_schedules (
    id                 uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    name               text        NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 80),
    -- ISO weekdays, 1 = Monday ... 7 = Sunday, sorted without repeats (the
    -- service normalizes them).
    days_of_week       integer[]   NOT NULL
        CHECK (cardinality(days_of_week) BETWEEN 1 AND 7 AND days_of_week <@ ARRAY[1, 2, 3, 4, 5, 6, 7]),
    -- Local wall-clock times in the time zone of the branch that uses the
    -- schedule. No overnight shifts in v1: the day ends after it starts.
    start_time         time        NOT NULL,
    end_time           time        NOT NULL,
    break_minutes      integer     NOT NULL CHECK (break_minutes BETWEEN 0 AND 240),
    late_tolerance_min integer     NOT NULL CHECK (late_tolerance_min BETWEEN 0 AND 120),
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    created_by         uuid,
    UNIQUE (tenant_id, id),
    CHECK (end_time > start_time),
    CHECK (break_minutes * interval '1 minute' < end_time - start_time)
);
CREATE UNIQUE INDEX work_schedules_name_key ON work_schedules (tenant_id, lower(name));

CREATE TABLE attendance_policies (
    id                        uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                 uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    branch_id                 uuid        NOT NULL,
    schedule_id               uuid        NOT NULL,
    require_face              boolean     NOT NULL,
    require_geofence          boolean     NOT NULL,
    allow_outside_with_reason boolean     NOT NULL,
    created_at                timestamptz NOT NULL DEFAULT now(),
    updated_at                timestamptz NOT NULL DEFAULT now(),
    created_by                uuid,
    UNIQUE (tenant_id, id),
    -- One policy per branch.
    UNIQUE (tenant_id, branch_id),
    CHECK (require_geofence OR NOT allow_outside_with_reason),
    -- The policy goes with its branch; a schedule in use cannot be deleted
    -- (the service answers 409 first).
    FOREIGN KEY (tenant_id, branch_id) REFERENCES branches (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, schedule_id) REFERENCES work_schedules (tenant_id, id) ON DELETE RESTRICT
);
CREATE INDEX attendance_policies_schedule_idx ON attendance_policies (tenant_id, schedule_id);

CREATE TABLE company_holidays (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    date       date        NOT NULL CHECK (date BETWEEN '2000-01-01' AND '2100-12-31'),
    name       text        NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 120),
    -- NULL: the holiday applies to every entity of the tenant.
    entity_id  uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    created_by uuid,
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, entity_id) REFERENCES entities (tenant_id, id) ON DELETE RESTRICT
);
CREATE UNIQUE INDEX company_holidays_date_entity_key ON company_holidays (tenant_id, date, entity_id) NULLS NOT DISTINCT;

CREATE TRIGGER work_schedules_set_updated_at BEFORE UPDATE ON work_schedules
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER attendance_policies_set_updated_at BEFORE UPDATE ON attendance_policies
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER company_holidays_set_updated_at BEFORE UPDATE ON company_holidays
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE work_schedules      ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE attendance_policies ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE company_holidays    ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON work_schedules
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON attendance_policies
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON company_holidays
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());

GRANT SELECT, INSERT, UPDATE, DELETE ON work_schedules, attendance_policies, company_holidays TO hris_app;

-- Platform table: national holidays (libur nasional) and cuti bersama per
-- year, each with its legal source. One row per date and type: a holiday
-- spanning two days is two rows.
CREATE TABLE holidays (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    date       date        NOT NULL CHECK (date BETWEEN '2000-01-01' AND '2100-12-31'),
    name       text        NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 200),
    type       text        NOT NULL CHECK (type IN ('national', 'collective_leave')),
    -- Legal basis, e.g. the numbers of the SKB 3 Menteri.
    source     text        NOT NULL CHECK (btrim(source) <> '' AND char_length(source) <= 500),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (date, type)
);

CREATE TRIGGER holidays_set_updated_at BEFORE UPDATE ON holidays
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

GRANT SELECT ON holidays TO hris_app;

-- +goose Down
DROP TABLE holidays;
DROP TABLE company_holidays;
DROP TABLE attendance_policies;
DROP TABLE work_schedules;
