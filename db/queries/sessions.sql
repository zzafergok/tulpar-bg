-- name: CreateSession :one
INSERT INTO sessions (id, user_id, family_id, refresh_token_hash, user_agent, expires_at)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, user_id, family_id, refresh_token_hash, user_agent, expires_at, revoked_at, created_at;

-- name: GetSessionByTokenHash :one
SELECT id, user_id, family_id, refresh_token_hash, user_agent, expires_at, revoked_at, created_at
FROM sessions
WHERE refresh_token_hash = $1;

-- name: RevokeSessionByID :exec
UPDATE sessions
SET revoked_at = COALESCE(revoked_at, NOW())
WHERE id = $1;

-- name: RevokeSessionFamily :exec
UPDATE sessions
SET revoked_at = COALESCE(revoked_at, NOW())
WHERE family_id = $1;

-- name: RevokeAllUserSessions :exec
UPDATE sessions
SET revoked_at = COALESCE(revoked_at, NOW())
WHERE user_id = $1;
