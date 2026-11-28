-- name: GetUserByID :one
SELECT id, email, password_hash, display_name, role, email_verified, created_at, updated_at
FROM users
WHERE id = $1 AND deleted_at IS NULL;

-- name: GetUserByEmail :one
SELECT id, email, password_hash, display_name, role, email_verified, created_at, updated_at
FROM users
WHERE email = $1 AND deleted_at IS NULL;

-- name: ListUsers :many
SELECT id, email, password_hash, display_name, role, email_verified, created_at, updated_at
FROM users
WHERE deleted_at IS NULL
  AND (sqlc.narg('after_id')::uuid IS NULL OR id < sqlc.narg('after_id')::uuid)
ORDER BY id DESC
LIMIT $1;

-- name: CreateUser :one
INSERT INTO users (id, email, password_hash, display_name, role)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, email, password_hash, display_name, role, email_verified, created_at, updated_at;

-- name: UpdateUserProfile :one
UPDATE users
SET display_name = $2, updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, email, password_hash, display_name, role, email_verified, created_at, updated_at;

-- name: UpdateUserPassword :execrows
UPDATE users
SET password_hash = $2, updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: MarkUserEmailVerified :execrows
UPDATE users
SET email_verified = TRUE, updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: SoftDeleteUser :execrows
UPDATE users
SET deleted_at = NOW(), updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;
