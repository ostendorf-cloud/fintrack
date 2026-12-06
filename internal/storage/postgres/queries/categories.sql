-- name: ListCategories :many
SELECT * FROM categories ORDER BY name, id;

-- name: GetCategory :one
SELECT * FROM categories WHERE id = $1;

-- name: CreateCategory :one
INSERT INTO categories (tenant_id, name, parent_id)
VALUES (current_setting('app.tenant_id')::uuid, $1, $2)
RETURNING *;

-- name: UpdateCategory :one
UPDATE categories SET name = $2, parent_id = $3
WHERE id = $1
RETURNING *;

-- name: DeleteCategory :execrows
DELETE FROM categories WHERE id = $1;
