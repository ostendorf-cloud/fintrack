-- name: ListRules :many
SELECT * FROM rules ORDER BY priority, created_at, id;

-- name: GetRule :one
SELECT * FROM rules WHERE id = $1;

-- name: CreateRule :one
INSERT INTO rules (tenant_id, match, category_id, project_id, tax_year, tax_note, priority)
VALUES (current_setting('app.tenant_id')::uuid, $1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateRule :one
UPDATE rules
SET match = $2, category_id = $3, project_id = $4, tax_year = $5, tax_note = $6, priority = $7
WHERE id = $1
RETURNING *;

-- name: DeleteRule :execrows
DELETE FROM rules WHERE id = $1;
