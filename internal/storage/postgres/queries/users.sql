-- name: CreateUser :one
INSERT INTO users (id, tenant_id, email, password_hash)
VALUES ($1, $2, $3, $4)
RETURNING id, tenant_id, email, password_hash, created_at;

-- name: GetUser :one
SELECT id, tenant_id, email, password_hash, created_at
FROM users
WHERE id = $1;

-- name: GetUserByEmail :one
SELECT id, tenant_id, email, password_hash, created_at
FROM users
WHERE email = $1;
