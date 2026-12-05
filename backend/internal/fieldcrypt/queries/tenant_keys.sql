-- name: ListTenantKeys :many
SELECT version, wrapped_key, master_key_id
FROM tenant_keys
WHERE tenant_id = $1
ORDER BY version;

-- name: InsertTenantKey :exec
INSERT INTO tenant_keys (tenant_id, version, wrapped_key, master_key_id)
VALUES ($1, $2, $3, $4);
