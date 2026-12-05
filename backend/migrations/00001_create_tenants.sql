-- Platform table tenants plus the helpers every tenant-scoped table uses.
--
-- tenants is a platform table: no tenant_id, no RLS, read-only for the
-- application role hris_app. Rows are written by hrisctl as hris_owner.
--
-- The role hris_app must exist before this migration runs (dev:
-- backend/dev/postgres-init.sh; other environments: provisioned with the
-- database).

-- +goose Up

-- app_tenant_id returns the tenant of the current transaction, set with
-- SET LOCAL app.tenant_id (platform.InTenantTx). It returns NULL when the
-- setting is missing or empty, so RLS policies match no row and every
-- insert fails WITH CHECK. A custom setting reads as '' (not NULL) once it
-- has been set earlier in the same session, hence the NULLIF.
CREATE FUNCTION app_tenant_id() RETURNS uuid
    LANGUAGE sql STABLE PARALLEL SAFE
    AS $$ SELECT NULLIF(current_setting('app.tenant_id', true), '')::uuid $$;

-- app_user_id returns the signed-in user of the current transaction
-- (SET LOCAL app.user_id), or NULL for anonymous requests and jobs.
CREATE FUNCTION app_user_id() RETURNS uuid
    LANGUAGE sql STABLE PARALLEL SAFE
    AS $$ SELECT NULLIF(current_setting('app.user_id', true), '')::uuid $$;

-- set_updated_at keeps updated_at current on every UPDATE.
-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TABLE tenants (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    -- Subdomain label: {slug}.<domain>. Lower-case letters, digits and
    -- inner hyphens, at most 63 characters (one DNS label).
    slug             text        NOT NULL UNIQUE
        CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$'),
    name             text        NOT NULL CHECK (btrim(name) <> ''),
    status           text        NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'suspended')),
    plan             text        NOT NULL DEFAULT 'standard' CHECK (btrim(plan) <> ''),
    timezone_default text        NOT NULL DEFAULT 'Asia/Jakarta'
        CHECK (timezone_default IN ('Asia/Jakarta', 'Asia/Makassar', 'Asia/Jayapura')),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);

CREATE TRIGGER tenants_set_updated_at
    BEFORE UPDATE ON tenants
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Platform table: the application role may only read it.
GRANT SELECT ON tenants TO hris_app;

-- +goose Down
DROP TABLE tenants;
DROP FUNCTION set_updated_at();
DROP FUNCTION app_user_id();
DROP FUNCTION app_tenant_id();
