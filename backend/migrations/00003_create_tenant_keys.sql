-- Per-tenant data keys for field encryption (internal/fieldcrypt).
--
-- Each row holds one tenant root key wrapped by the master key (KMS in
-- production, a local key in development). The plaintext key never touches
-- the database. Field ciphertext names the key version it was sealed with,
-- so a new version can be added without rewriting old rows at once.
--
-- hris_app may only read its own tenant's keys; keys are created and
-- rotated by hrisctl as hris_owner.

-- +goose Up

CREATE TABLE tenant_keys (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    version     integer     NOT NULL CHECK (version > 0),
    wrapped_key bytea       NOT NULL,
    -- Identifies the master key that wrapped this row, e.g. "local:v1" or a
    -- KMS key ARN, so a master key rotation can find rows to rewrap.
    master_key_id text      NOT NULL CHECK (btrim(master_key_id) <> ''),
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, version)
);

ALTER TABLE tenant_keys ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON tenant_keys
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());

GRANT SELECT ON tenant_keys TO hris_app;

-- +goose Down
DROP TABLE tenant_keys;
