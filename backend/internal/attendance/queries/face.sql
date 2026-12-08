-- Biometric consent and face enrollment (HRIS-015). Every query runs in
-- the caller's tenant transaction, so Row Level Security limits it to the
-- tenant; the service passes the caller's own employee id.

-- name: GetActiveConsent :one
SELECT id, kind, text_version, granted_at, revoked_at
FROM consents
WHERE employee_id = $1 AND kind = $2 AND revoked_at IS NULL;

-- name: LockActiveConsent :one
-- Serializes enrollment, revoke and the attempt count of one employee.
SELECT id, kind, text_version, granted_at, revoked_at
FROM consents
WHERE employee_id = $1 AND kind = $2 AND revoked_at IS NULL
FOR UPDATE;

-- name: InsertConsent :one
-- Nothing is inserted when an active consent already exists (returns no
-- row), also under a concurrent grant.
INSERT INTO consents (tenant_id, employee_id, kind, text_version, ip, user_agent, created_by)
VALUES (
    sqlc.arg(tenant_id), sqlc.arg(employee_id), sqlc.arg(kind), sqlc.arg(text_version),
    sqlc.narg(ip), sqlc.narg(user_agent), sqlc.narg(created_by)
)
ON CONFLICT (tenant_id, employee_id, kind) WHERE revoked_at IS NULL DO NOTHING
RETURNING id, kind, text_version, granted_at, revoked_at;

-- name: RevokeConsent :one
UPDATE consents SET revoked_at = now()
WHERE id = $1 AND revoked_at IS NULL
RETURNING id, kind, text_version, granted_at, revoked_at;

-- name: GetFaceEnrollment :one
-- The template of an employee, counted only under an active consent.
SELECT f.id, f.consent_id, f.provider, f.provider_ref, f.quality_score, f.enrolled_at
FROM face_enrollments f
JOIN consents c ON c.tenant_id = f.tenant_id AND c.id = f.consent_id AND c.revoked_at IS NULL
WHERE f.employee_id = $1;

-- name: GetFaceTemplate :one
-- The sealed template for verification (HRIS-016), only under an active
-- consent.
SELECT f.id, f.embedding, f.provider
FROM face_enrollments f
JOIN consents c ON c.tenant_id = f.tenant_id AND c.id = f.consent_id AND c.revoked_at IS NULL
WHERE f.employee_id = $1;

-- name: DeleteFaceEnrollment :one
-- Hard delete: the template is gone, not flagged.
DELETE FROM face_enrollments
WHERE employee_id = $1
RETURNING id, provider, provider_ref;

-- name: InsertFaceEnrollment :one
INSERT INTO face_enrollments (tenant_id, employee_id, consent_id, embedding, provider, provider_ref, quality_score, created_by)
VALUES (
    sqlc.arg(tenant_id), sqlc.arg(employee_id), sqlc.arg(consent_id), sqlc.arg(embedding),
    sqlc.arg(provider), sqlc.narg(provider_ref), sqlc.arg(quality_score), sqlc.narg(created_by)
)
RETURNING id, enrolled_at;

-- name: DeleteExpiredFaceAttempts :exec
DELETE FROM face_enrollment_attempts
WHERE employee_id = $1 AND attempted_at <= now() - make_interval(mins => sqlc.arg(window_minutes)::int);

-- name: ListFaceAttempts :many
-- Attempts inside the rate limit window, oldest first.
SELECT attempted_at FROM face_enrollment_attempts
WHERE employee_id = $1 AND attempted_at > now() - make_interval(mins => sqlc.arg(window_minutes)::int)
ORDER BY attempted_at;

-- name: InsertFaceAttempt :exec
INSERT INTO face_enrollment_attempts (tenant_id, employee_id) VALUES ($1, $2);

-- name: DBNow :one
SELECT now()::timestamptz;

-- name: BranchRequiresFace :one
-- Whether clock-in at the branch needs a face: its policy says so, or it
-- has no policy yet (new policies require a face by default).
SELECT COALESCE((SELECT p.require_face FROM attendance_policies p WHERE p.branch_id = $1), true)::bool;
