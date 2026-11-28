-- name: CreateAuditLog :exec
INSERT INTO audit_logs (id, user_id, action, entity, entity_id, metadata_json)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListAuditLogsForUser :many
SELECT id, user_id, action, entity, entity_id, metadata_json, created_at
FROM audit_logs
WHERE user_id = $1
ORDER BY created_at DESC
LIMIT $2;
