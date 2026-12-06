-- company_profiles: the company profile a tenant edits itself (S01): the
-- display name and the default time zone.
--
-- tenants stays a read-only platform table for hris_app (CLAUDE.md rule 2);
-- what a tenant may change about itself lives here instead, as a business
-- table with tenant_id and Row Level Security. One row per tenant at most;
-- without a row the application falls back to tenants.name and
-- tenants.timezone_default.

-- +goose Up

CREATE TABLE company_profiles (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        uuid        NOT NULL UNIQUE REFERENCES tenants (id) ON DELETE RESTRICT,
    display_name     text        NOT NULL
        CHECK (btrim(display_name) <> '' AND char_length(display_name) <= 200),
    timezone_default text        NOT NULL
        CHECK (timezone_default IN ('Asia/Jakarta', 'Asia/Makassar', 'Asia/Jayapura')),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    created_by       uuid
);

CREATE TRIGGER company_profiles_set_updated_at BEFORE UPDATE ON company_profiles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE company_profiles ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON company_profiles
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());

GRANT SELECT, INSERT, UPDATE, DELETE ON company_profiles TO hris_app;

-- +goose Down
DROP TABLE company_profiles;
