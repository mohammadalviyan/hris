-- Biometric consent and face enrollment (HRIS-015, T04).
--
-- Face data is specific personal data under UU PDP (Law 27/2022): it is
-- processed only with explicit consent, only for attendance verification,
-- and deleted when the consent is withdrawn. The photos sent to enroll are
-- never stored; only the template the face matching provider derives from
-- them, sealed with fieldcrypt.
--
-- consents records each consent: kind, the version of the text the
-- employee accepted, when, and from which address and browser. A revoked
-- consent keeps its row (revoked_at) as evidence; at most one active
-- consent per employee and kind.
--
-- face_enrollments holds at most one template per employee. embedding is
-- [enc]: the provider's template sealed with the field name bound to the
-- employee id. Revoking the consent deletes the row in the same
-- transaction (hard delete), and so does deleting the consent row
-- (ON DELETE CASCADE).
--
-- face_enrollment_attempts counts enrollment attempts per employee for the
-- rate limit (10 per 60 minutes). It holds no image data; rows older than
-- the window are deleted lazily.
--
-- All three are business tables: tenant_id NOT NULL, Row Level Security
-- enabled and forced with the tenant_isolation policy, composite foreign
-- keys (tenant_id, x_id).

-- +goose Up
CREATE TABLE consents (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    employee_id  uuid        NOT NULL,
    kind         text        NOT NULL CHECK (kind IN ('biometric')),
    text_version text        NOT NULL CHECK (btrim(text_version) <> '' AND char_length(text_version) <= 40),
    granted_at   timestamptz NOT NULL DEFAULT now(),
    revoked_at   timestamptz,
    -- Client address and browser at grant time, as evidence of the consent.
    ip           inet,
    user_agent   text        CHECK (char_length(user_agent) <= 512),
    -- The user who granted it (the employee's own account).
    created_by   uuid,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CHECK (revoked_at IS NULL OR revoked_at >= granted_at),
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id) ON DELETE RESTRICT
);
-- One active consent per employee and kind.
CREATE UNIQUE INDEX consents_active_key ON consents (tenant_id, employee_id, kind) WHERE revoked_at IS NULL;
CREATE INDEX consents_employee_idx ON consents (tenant_id, employee_id, granted_at DESC);

CREATE TABLE face_enrollments (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    employee_id   uuid        NOT NULL,
    -- The active consent the template was enrolled under.
    consent_id    uuid        NOT NULL,
    embedding     bytea       NOT NULL, -- [enc] provider template
    -- Provider that made the template (facematch.Provider.Name) and its own
    -- reference when it keeps a copy on its side (NULL for the fake).
    provider      text        NOT NULL CHECK (btrim(provider) <> '' AND char_length(provider) <= 40),
    provider_ref  text        CHECK (char_length(provider_ref) <= 200),
    -- Lowest quality of the three poses, 0-100.
    quality_score smallint    NOT NULL CHECK (quality_score BETWEEN 0 AND 100),
    -- Only active templates exist: revoking deletes the row. Kept as a
    -- column for a later state such as a vendor change that needs a new
    -- enrollment.
    status        text        NOT NULL DEFAULT 'active' CHECK (status IN ('active')),
    enrolled_at   timestamptz NOT NULL DEFAULT now(),
    created_by    uuid,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    -- One template per employee: enrolling again replaces it.
    UNIQUE (tenant_id, employee_id),
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (tenant_id, consent_id) REFERENCES consents (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX face_enrollments_consent_idx ON face_enrollments (tenant_id, consent_id);

CREATE TABLE face_enrollment_attempts (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    employee_id  uuid        NOT NULL,
    attempted_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id) ON DELETE RESTRICT
);
CREATE INDEX face_enrollment_attempts_employee_idx ON face_enrollment_attempts (tenant_id, employee_id, attempted_at);

CREATE TRIGGER consents_set_updated_at BEFORE UPDATE ON consents
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER face_enrollments_set_updated_at BEFORE UPDATE ON face_enrollments
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE consents                 ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE face_enrollments         ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
ALTER TABLE face_enrollment_attempts ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON consents
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON face_enrollments
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());
CREATE POLICY tenant_isolation ON face_enrollment_attempts
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());

-- internal/attendance never deletes consents (a revoke is an UPDATE); the
-- DELETE grant is for removing an employee's data as a whole later.
GRANT SELECT, INSERT, UPDATE, DELETE ON consents, face_enrollments, face_enrollment_attempts TO hris_app;

-- +goose Down
DROP TABLE face_enrollment_attempts;
DROP TABLE face_enrollments;
DROP TABLE consents;
