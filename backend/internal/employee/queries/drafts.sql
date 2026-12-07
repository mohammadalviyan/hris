-- K03 drafts (HRIS-011). Every query is limited to the drafts of the
-- transaction's user (owner_user_id = app_user_id()) that have not
-- expired; RLS limits them to the tenant.

-- name: DeleteExpiredDrafts :exec
-- Lazy cleanup: every expired draft of the tenant, whoever owns it.
DELETE FROM employee_drafts WHERE expires_at <= now();

-- name: LockDraftOwner :exec
-- Serializes draft creation per owner, so the count limit holds.
SELECT pg_advisory_xact_lock(hashtextextended('employee_drafts.owner:' || app_user_id()::text, 0));

-- name: CountDrafts :one
SELECT count(*) FROM employee_drafts
WHERE owner_user_id = app_user_id() AND expires_at > now();

-- name: InsertDraft :one
INSERT INTO employee_drafts (id, tenant_id, owner_user_id, employee_id, step, title, payload, expires_at)
VALUES (
    sqlc.arg(id), sqlc.arg(tenant_id), app_user_id(), sqlc.narg(employee_id), sqlc.arg(step),
    sqlc.arg(title), sqlc.arg(payload), now() + interval '30 days'
)
RETURNING id, employee_id, step, title, created_at, updated_at, expires_at;

-- name: ListDrafts :many
SELECT id, employee_id, step, title, created_at, updated_at, expires_at
FROM employee_drafts
WHERE owner_user_id = app_user_id() AND expires_at > now()
  AND (sqlc.narg(employee_id)::uuid IS NULL OR employee_id = sqlc.narg(employee_id)::uuid)
ORDER BY updated_at DESC, id DESC;

-- name: GetDraft :one
SELECT id, employee_id, step, title, payload, created_at, updated_at, expires_at
FROM employee_drafts
WHERE id = sqlc.arg(id) AND owner_user_id = app_user_id() AND expires_at > now();

-- name: UpdateDraft :one
UPDATE employee_drafts SET
    step = sqlc.arg(step),
    title = sqlc.arg(title),
    payload = sqlc.arg(payload),
    expires_at = now() + interval '30 days'
WHERE id = sqlc.arg(id) AND owner_user_id = app_user_id() AND expires_at > now()
RETURNING id, employee_id, step, title, created_at, updated_at, expires_at;

-- name: DeleteDraft :one
DELETE FROM employee_drafts
WHERE id = sqlc.arg(id) AND owner_user_id = app_user_id() AND expires_at > now()
RETURNING id, employee_id;
