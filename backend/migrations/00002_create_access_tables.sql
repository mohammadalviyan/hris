-- Tenant access tables: entities, users and what hangs off a user (roles,
-- scopes, sessions, recovery codes, one-time tokens).
--
-- Every table here is a business table: tenant_id NOT NULL, Row Level
-- Security enabled and forced (so the owner is filtered too unless it is a
-- superuser), one policy tenant_isolation, and plain DML grants for hris_app.
-- Child rows reference their parent through (tenant_id, parent_id), so a row
-- can never point at a parent in another tenant.
--
-- Columns marked [enc] hold ciphertext from internal/fieldcrypt, never
-- plaintext; [bidx] columns hold its blind index for equality lookups.

-- +goose Up

CREATE TABLE entities (
    id              uuid         PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       uuid         NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    legal_name      text         NOT NULL CHECK (btrim(legal_name) <> ''),
    npwp            bytea,       -- [enc]
    npwp_bidx       bytea,       -- [bidx] one entity per NPWP within a tenant
    bpjs_tk_number  text,
    bpjs_kes_number text,
    address         text,
    logo_object_key text,
    -- JKK premium as a fraction of wages, e.g. 0.0024 for 0.24%.
    jkk_risk_rate   numeric(6, 5) CHECK (jkk_risk_rate > 0 AND jkk_risk_rate < 1),
    created_at      timestamptz  NOT NULL DEFAULT now(),
    updated_at      timestamptz  NOT NULL DEFAULT now(),
    created_by      uuid,
    UNIQUE (tenant_id, id),
    CHECK ((npwp IS NULL) = (npwp_bidx IS NULL))
);
CREATE UNIQUE INDEX entities_tenant_npwp_bidx_key ON entities (tenant_id, npwp_bidx)
    WHERE npwp_bidx IS NOT NULL;

CREATE TABLE users (
    id                 uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    -- NULL only for the first Super Admin created by hrisctl until it is
    -- linked to its employee record. The FK lands with the employees table.
    employee_id        uuid,
    -- Stored lower-cased; unique per tenant.
    email              text        NOT NULL CHECK (email = lower(email) AND email LIKE '_%@_%'),
    password_hash      text,       -- argon2id; NULL until the invitation is accepted
    totp_secret        bytea,      -- [enc]
    totp_enabled_at    timestamptz,
    status             text        NOT NULL DEFAULT 'invited'
        CHECK (status IN ('invited', 'active', 'inactive')),
    failed_login_count integer     NOT NULL DEFAULT 0 CHECK (failed_login_count >= 0),
    locked_until       timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    created_by         uuid,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, email),
    CHECK (status = 'invited' OR password_hash IS NOT NULL),
    CHECK (totp_enabled_at IS NULL OR totp_secret IS NOT NULL)
);
CREATE UNIQUE INDEX users_tenant_employee_key ON users (tenant_id, employee_id)
    WHERE employee_id IS NOT NULL;

CREATE TABLE user_recovery_codes (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid        NOT NULL,
    user_id    uuid        NOT NULL,
    code_hash  bytea       NOT NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX user_recovery_codes_user_idx ON user_recovery_codes (tenant_id, user_id);

CREATE TABLE roles (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    code       text        NOT NULL
        CHECK (code IN ('super_admin', 'hr_admin', 'payroll_admin', 'employee')),
    name       text        NOT NULL CHECK (btrim(name) <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    created_by uuid,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, code)
);

CREATE TABLE user_roles (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid        NOT NULL,
    user_id    uuid        NOT NULL,
    role_id    uuid        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by uuid,
    UNIQUE (tenant_id, user_id, role_id),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, role_id) REFERENCES roles (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX user_roles_role_idx ON user_roles (tenant_id, role_id);

-- scope_id points at an entity, branch or department depending on
-- scope_type, so it has no foreign key.
CREATE TABLE user_scopes (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid        NOT NULL,
    user_id    uuid        NOT NULL,
    scope_type text        NOT NULL CHECK (scope_type IN ('entity', 'branch', 'department')),
    scope_id   uuid        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by uuid,
    UNIQUE (tenant_id, user_id, scope_type, scope_id),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);

CREATE TABLE sessions (
    id                  uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           uuid        NOT NULL,
    user_id             uuid        NOT NULL,
    token_hash          bytea       NOT NULL UNIQUE,
    remember            boolean     NOT NULL DEFAULT false,
    created_at          timestamptz NOT NULL DEFAULT now(),
    last_seen_at        timestamptz NOT NULL DEFAULT now(),
    idle_expires_at     timestamptz NOT NULL,
    absolute_expires_at timestamptz NOT NULL,
    mfa_verified_at     timestamptz,
    ip                  inet,
    user_agent          text,
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX sessions_user_idx ON sessions (tenant_id, user_id);
CREATE INDEX sessions_absolute_expires_idx ON sessions (absolute_expires_at);

-- One-time tokens sent by link: the invitation to set a first password and
-- the password reset. Only the SHA-256 of the token is stored.
CREATE TABLE user_tokens (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  uuid        NOT NULL,
    user_id    uuid        NOT NULL,
    kind       text        NOT NULL CHECK (kind IN ('invite', 'password_reset')),
    token_hash bytea       NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX user_tokens_user_idx ON user_tokens (tenant_id, user_id);

CREATE TRIGGER entities_set_updated_at BEFORE UPDATE ON entities
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER users_set_updated_at BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER roles_set_updated_at BEFORE UPDATE ON roles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE entities            ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE users               ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE user_recovery_codes ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE roles               ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE user_roles          ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE user_scopes         ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE sessions            ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE user_tokens         ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON entities
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON users
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON user_recovery_codes
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON roles
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON user_roles
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON user_scopes
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON sessions
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON user_tokens
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());

GRANT SELECT, INSERT, UPDATE, DELETE ON
    entities, users, user_recovery_codes, roles, user_roles, user_scopes, sessions, user_tokens
    TO hris_app;

-- +goose Down
DROP TABLE user_tokens;
DROP TABLE sessions;
DROP TABLE user_scopes;
DROP TABLE user_roles;
DROP TABLE roles;
DROP TABLE user_recovery_codes;
DROP TABLE users;
DROP TABLE entities;
