-- Drafts of the K03 add/edit employee form (HRIS-011).
--
-- The form holds NIK, NPWP, bank account numbers and, for Super Admin, the
-- salary, so a draft lives on the server with the whole form as one
-- fieldcrypt-sealed JSON blob (payload [enc]; the additional data binds the
-- tenant and the draft id). step and title are plaintext for the draft
-- list; title is what the user typed as the name and may be empty.
--
-- A draft is private to its owner: every query of internal/employee
-- filters owner_user_id = app_user_id(), the user of the transaction
-- session, besides the tenant_isolation policy. A draft expires 30 days
-- after its last save; expired rows are never returned and are deleted
-- lazily by the draft operations of the same tenant.
--
-- employee_id is set for an edit draft; one edit draft per owner and
-- employee. Drafts go with their owner (CASCADE); employees are never
-- deleted (RESTRICT, as elsewhere).

-- +goose Up
CREATE TABLE employee_drafts (
    -- Set by the service, which seals the payload for this id.
    id            uuid        PRIMARY KEY,
    tenant_id     uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    owner_user_id uuid        NOT NULL,
    employee_id   uuid,
    step          smallint    NOT NULL CHECK (step BETWEEN 1 AND 4),
    title         text        NOT NULL DEFAULT '' CHECK (char_length(title) <= 200),
    payload       bytea       NOT NULL, -- [enc] JSON object, at most 64 KiB before sealing
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL,
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, owner_user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id) ON DELETE RESTRICT
);
CREATE INDEX employee_drafts_owner_idx ON employee_drafts (tenant_id, owner_user_id, updated_at DESC);
CREATE UNIQUE INDEX employee_drafts_owner_employee_key ON employee_drafts (tenant_id, owner_user_id, employee_id)
    WHERE employee_id IS NOT NULL;
CREATE INDEX employee_drafts_expires_idx ON employee_drafts (tenant_id, expires_at);
CREATE INDEX employee_drafts_employee_idx ON employee_drafts (tenant_id, employee_id) WHERE employee_id IS NOT NULL;

CREATE TRIGGER employee_drafts_set_updated_at BEFORE UPDATE ON employee_drafts
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE employee_drafts ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON employee_drafts
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());

GRANT SELECT, INSERT, UPDATE, DELETE ON employee_drafts TO hris_app;

-- +goose Down
DROP TABLE employee_drafts;
