-- Queries of internal/auth. Every statement runs inside a tenant
-- transaction (platform.InTenantTx), so RLS limits it to one tenant; the
-- tenant_id filters below only help the planner and the composite FKs.

-- name: GetUserByEmailForUpdate :one
SELECT id, email, employee_id, password_hash, totp_secret, totp_enabled_at, totp_last_step,
       status, failed_login_count, locked_until
FROM users
WHERE email = $1
FOR UPDATE;

-- name: GetUserForUpdate :one
SELECT id, email, employee_id, password_hash, totp_secret, totp_enabled_at, totp_last_step,
       status, failed_login_count, locked_until
FROM users
WHERE id = $1
FOR UPDATE;

-- name: GetUser :one
SELECT id, email, employee_id, totp_enabled_at, status
FROM users
WHERE id = $1;

-- name: ListUserRoleCodes :many
SELECT r.code
FROM user_roles ur
JOIN roles r ON r.tenant_id = ur.tenant_id AND r.id = ur.role_id
WHERE ur.user_id = $1
ORDER BY r.code;

-- name: ListUserScopes :many
SELECT scope_type, scope_id
FROM user_scopes
WHERE user_id = $1
ORDER BY scope_type, scope_id;

-- name: SetLoginFailures :exec
UPDATE users
SET failed_login_count = $2, locked_until = $3
WHERE id = $1;

-- name: SetPendingTOTPSecret :exec
UPDATE users
SET totp_secret = $2, totp_last_step = NULL
WHERE id = $1 AND totp_enabled_at IS NULL;

-- name: EnableTOTP :exec
UPDATE users
SET totp_enabled_at = $2, totp_last_step = $3
WHERE id = $1;

-- name: SetTOTPLastStep :exec
UPDATE users
SET totp_last_step = $2
WHERE id = $1;

-- name: SetPassword :exec
-- Accepting an invitation activates the user; an inactive user never gets
-- here (the service refuses its tokens).
UPDATE users
SET password_hash = $2,
    status = 'active',
    failed_login_count = 0,
    locked_until = NULL
WHERE id = $1;

-- name: DeleteRecoveryCodes :exec
DELETE FROM user_recovery_codes WHERE user_id = $1;

-- name: InsertRecoveryCode :exec
INSERT INTO user_recovery_codes (tenant_id, user_id, code_hash)
VALUES ($1, $2, $3);

-- name: UseRecoveryCode :one
UPDATE user_recovery_codes
SET used_at = sqlc.arg(used_at)
WHERE id = (
    SELECT c.id FROM user_recovery_codes c
    WHERE c.user_id = sqlc.arg(user_id) AND c.code_hash = sqlc.arg(code_hash) AND c.used_at IS NULL
    LIMIT 1
    FOR UPDATE
)
RETURNING id;

-- name: CountUnusedRecoveryCodes :one
SELECT count(*) FROM user_recovery_codes WHERE user_id = $1 AND used_at IS NULL;

-- name: CreateSession :one
INSERT INTO sessions (tenant_id, user_id, token_hash, remember, created_at, last_seen_at,
                      idle_expires_at, absolute_expires_at, mfa_pending, mfa_verified_at, ip, user_agent)
VALUES ($1, $2, $3, $4, $5, $5, $6, $7, $8, $9, $10, $11)
RETURNING id;

-- name: GetSessionByTokenHash :one
SELECT s.id, s.user_id, s.remember, s.last_seen_at, s.idle_expires_at, s.absolute_expires_at,
       s.mfa_pending, u.status AS user_status
FROM sessions s
JOIN users u ON u.tenant_id = s.tenant_id AND u.id = s.user_id
WHERE s.token_hash = $1;

-- name: TouchSession :exec
UPDATE sessions
SET last_seen_at = $2, idle_expires_at = $3
WHERE id = $1;

-- name: CompleteSessionMFA :exec
-- The second factor is done: a new token replaces the one issued after the
-- password step, and the idle window starts.
UPDATE sessions
SET token_hash = $2,
    mfa_pending = NULL,
    mfa_verified_at = $3,
    last_seen_at = $3,
    idle_expires_at = $4
WHERE id = $1 AND mfa_pending IS NOT NULL;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE id = $1;

-- name: DeleteSessionByTokenHash :one
DELETE FROM sessions WHERE token_hash = $1
RETURNING id, user_id;

-- name: DeleteUserSessions :execrows
DELETE FROM sessions WHERE user_id = $1;

-- name: CreateUserToken :exec
INSERT INTO user_tokens (tenant_id, user_id, kind, token_hash, expires_at, created_at)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: DeleteOpenUserTokens :exec
DELETE FROM user_tokens
WHERE user_id = $1 AND kind = $2 AND used_at IS NULL;

-- name: GetUserTokenForUpdate :one
SELECT id, user_id, kind, expires_at, used_at
FROM user_tokens
WHERE token_hash = $1
FOR UPDATE;

-- name: MarkUserTokenUsed :exec
UPDATE user_tokens SET used_at = $2 WHERE id = $1;

-- name: DeleteUserPendingSessions :execrows
DELETE FROM sessions WHERE user_id = $1 AND mfa_pending IS NOT NULL;

-- name: GetCompanyDisplayName :one
-- The tenant's own display name (company_profiles, S01); no row until the
-- profile is first saved.
SELECT display_name FROM company_profiles WHERE tenant_id = $1;
