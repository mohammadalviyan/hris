-- name: CreateRole :one
INSERT INTO roles (tenant_id, code, name)
VALUES ($1, $2, $3)
RETURNING id;

-- name: CreateInvitedUser :one
INSERT INTO users (tenant_id, email, status)
VALUES ($1, $2, 'invited')
RETURNING id;

-- name: AddUserRole :exec
INSERT INTO user_roles (tenant_id, user_id, role_id)
VALUES ($1, $2, $3);

-- name: CreateUserToken :exec
INSERT INTO user_tokens (tenant_id, user_id, kind, token_hash, expires_at)
VALUES ($1, $2, $3, $4, $5);
