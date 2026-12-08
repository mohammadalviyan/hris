-- CSV employee import, screen K04 (HRIS-012).
--
-- An upload is parsed at once and only its rows are kept: the raw file is
-- never stored. Each row is one fieldcrypt-sealed JSON array of cell
-- strings (cells [enc]; the additional data binds the tenant, the import
-- and the line), because a row holds NIK, NPWP, the bank account number
-- and, for Super Admin, the salary. Column headers, the mapping and the
-- per-cell errors are plaintext: errors carry codes and messages, never
-- cell values.
--
-- An import is private to its owner: every query of internal/employee
-- filters owner_user_id = app_user_id(), besides the tenant_isolation
-- policy. It expires 24 hours after the upload; expired imports are
-- never returned and are deleted lazily (rows go with them, CASCADE).
--
-- Commit runs in the background of the API process. commit_lease_until is
-- the lease of the process doing it, renewed while it works: a commit
-- call that finds status 'committing' with an expired lease (the process
-- crashed or restarted) takes the commit over. Each row is created in its
-- own transaction that also marks the row 'created', so a resumed commit
-- skips it and never creates the employee twice.

-- +goose Up
CREATE TABLE employee_imports (
    -- Set by the service, which seals the rows for this id.
    id                 uuid        PRIMARY KEY,
    tenant_id          uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    owner_user_id      uuid        NOT NULL,
    file_name          text        NOT NULL CHECK (char_length(file_name) <= 255),
    delimiter          text        NOT NULL CHECK (delimiter IN (',', ';')),
    -- Headers of the file in column order: ["Nama lengkap", "NIK", ...].
    headers            jsonb       NOT NULL,
    -- Field per column index, null for an ignored column.
    mapping            jsonb       NOT NULL,
    status             text        NOT NULL DEFAULT 'needs_mapping'
        CHECK (status IN ('needs_mapping', 'validated', 'committing', 'committed')),
    commit_lease_until timestamptz,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    expires_at         timestamptz NOT NULL,
    committed_at       timestamptz,
    UNIQUE (tenant_id, id),
    CHECK ((status = 'committing') = (commit_lease_until IS NOT NULL)),
    CHECK ((status = 'committed') = (committed_at IS NOT NULL)),
    FOREIGN KEY (tenant_id, owner_user_id) REFERENCES users (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX employee_imports_owner_idx ON employee_imports (tenant_id, owner_user_id, created_at DESC);
CREATE INDEX employee_imports_expires_idx ON employee_imports (tenant_id, expires_at);

CREATE TRIGGER employee_imports_set_updated_at BEFORE UPDATE ON employee_imports
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

CREATE TABLE employee_import_rows (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    import_id   uuid        NOT NULL,
    -- Line in the file; the header is line 1.
    line        integer     NOT NULL CHECK (line >= 2),
    cells       bytea       NOT NULL, -- [enc] JSON array of cell strings
    status      text        NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'valid', 'invalid', 'created', 'failed')),
    -- FieldError objects keyed by import field; codes and messages only.
    errors      jsonb       NOT NULL DEFAULT '[]',
    employee_id uuid,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, import_id, line),
    CHECK ((status = 'created') = (employee_id IS NOT NULL)),
    FOREIGN KEY (tenant_id, import_id) REFERENCES employee_imports (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, employee_id) REFERENCES employees (tenant_id, id) ON DELETE RESTRICT
);
CREATE INDEX employee_import_rows_employee_idx ON employee_import_rows (tenant_id, employee_id)
    WHERE employee_id IS NOT NULL;

CREATE TRIGGER employee_import_rows_set_updated_at BEFORE UPDATE ON employee_import_rows
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE employee_imports ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON employee_imports
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());

ALTER TABLE employee_import_rows ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON employee_import_rows
    USING (tenant_id = app_tenant_id()) WITH CHECK (tenant_id = app_tenant_id());

GRANT SELECT, INSERT, UPDATE, DELETE ON employee_imports, employee_import_rows TO hris_app;

-- +goose Down
DROP TABLE employee_import_rows;
DROP TABLE employee_imports;
