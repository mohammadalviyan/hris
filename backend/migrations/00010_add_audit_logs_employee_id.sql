-- The employee an audit entry is about (HRIS-010, K02 "Riwayat perubahan").
--
-- entity_type/entity_id name the changed row, which for jobs, contracts,
-- bank accounts, documents, salaries, tax profiles and BPJS is not the
-- employee. employee_id links every employee.* entry to its employee so
-- the history tab reads one index range, newest first. NULL for entries
-- about no employee. Entries written before this migration keep NULL: the
-- trigger forbids UPDATE, and there was no production data yet.
-- No foreign key, like entity_id: the log outlives the rows it describes.

-- +goose Up
ALTER TABLE audit_logs ADD COLUMN employee_id uuid;
CREATE INDEX audit_logs_employee_idx ON audit_logs (tenant_id, employee_id, at DESC, id DESC)
    WHERE employee_id IS NOT NULL;

-- +goose Down
DROP INDEX audit_logs_employee_idx;
ALTER TABLE audit_logs DROP COLUMN employee_id;
