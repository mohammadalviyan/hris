-- Append-only audit log.
--
-- hris_app gets SELECT and INSERT only, and a trigger rejects UPDATE,
-- DELETE and TRUNCATE for every role, the owner included. The owner can
-- still drop or disable the trigger (it owns the table); that is a schema
-- change and goes through a reviewed migration. Before and after
-- snapshots must already be masked by the caller: no plaintext NIK, NPWP,
-- bank account numbers or salaries (internal/audit).

-- +goose Up

CREATE TABLE audit_logs (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     uuid        NOT NULL REFERENCES tenants (id) ON DELETE RESTRICT,
    -- NULL for actions without a signed-in user (hrisctl, jobs).
    actor_user_id uuid,
    action        text        NOT NULL CHECK (action ~ '^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$'),
    entity_type   text        NOT NULL CHECK (btrim(entity_type) <> ''),
    entity_id     uuid,
    before        jsonb,
    after         jsonb,
    ip            inet,
    at            timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_logs_at_idx ON audit_logs (tenant_id, at DESC, id DESC);
CREATE INDEX audit_logs_entity_idx ON audit_logs (tenant_id, entity_type, entity_id, at DESC);
CREATE INDEX audit_logs_actor_idx ON audit_logs (tenant_id, actor_user_id, at DESC);

-- +goose StatementBegin
CREATE FUNCTION audit_logs_reject_change() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs is append-only: % is not allowed', TG_OP
        USING ERRCODE = 'insufficient_privilege';
END
$$;
-- +goose StatementEnd

CREATE TRIGGER audit_logs_no_update_delete
    BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION audit_logs_reject_change();
CREATE TRIGGER audit_logs_no_truncate
    BEFORE TRUNCATE ON audit_logs
    FOR EACH STATEMENT EXECUTE FUNCTION audit_logs_reject_change();

ALTER TABLE audit_logs ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation_select ON audit_logs
    FOR SELECT USING (tenant_id = app_tenant_id());
-- The actor must be the session's user (both NULL for hrisctl and jobs),
-- so application code cannot record an action under someone else's name.
CREATE POLICY tenant_isolation_insert ON audit_logs
    FOR INSERT WITH CHECK (
        tenant_id = app_tenant_id()
        AND actor_user_id IS NOT DISTINCT FROM app_user_id()
    );

GRANT SELECT, INSERT ON audit_logs TO hris_app;

-- +goose Down
DROP TABLE audit_logs;
DROP FUNCTION audit_logs_reject_change();
