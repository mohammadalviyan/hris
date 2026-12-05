-- name: GetTenantBySlug :one
SELECT id, slug, name, status, timezone_default
FROM tenants
WHERE slug = $1;

-- name: CreateTenant :one
-- Returns no row when the slug is taken (pgx.ErrNoRows).
INSERT INTO tenants (slug, name)
VALUES ($1, $2)
ON CONFLICT (slug) DO NOTHING
RETURNING id, slug, name, status, timezone_default;
