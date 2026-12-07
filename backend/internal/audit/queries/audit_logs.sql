-- name: InsertAuditLog :one
INSERT INTO audit_logs (tenant_id, actor_user_id, action, entity_type, entity_id, employee_id, before, after, ip)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, at;
