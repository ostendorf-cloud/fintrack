-- name: CreateTenant :one
INSERT INTO tenants (id, name)
VALUES ($1, $2)
RETURNING id, name, created_at;

-- name: GetTenant :one
SELECT id, name, created_at
FROM tenants
WHERE id = $1;
