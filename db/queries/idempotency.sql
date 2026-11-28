-- name: GetIdempotencyKey :one
SELECT key, request_hash, status_code, body_json, expires_at
FROM idempotency_keys
WHERE key = $1 AND expires_at > NOW();

-- name: PutIdempotencyKey :exec
INSERT INTO idempotency_keys (key, request_hash, status_code, body_json, expires_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (key) DO NOTHING;
