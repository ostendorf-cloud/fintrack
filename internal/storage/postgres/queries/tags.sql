-- name: ListTags :many
SELECT * FROM tags ORDER BY name, id;

-- name: CreateTag :one
INSERT INTO tags (tenant_id, name)
VALUES (current_setting('app.tenant_id')::uuid, $1)
RETURNING *;

-- name: DeleteTag :execrows
DELETE FROM tags WHERE id = $1;
