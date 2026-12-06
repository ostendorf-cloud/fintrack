-- total_cost is the spending booked on the project in the project currency.
-- An expense counts positive, a refund reduces it.

-- name: ListProjects :many
SELECT p.id, p.name, COALESCE(p.budget::text, '')::text AS budget, p.currency, p.archived,
       (SELECT COALESCE(-sum(t.amount), 0)
          FROM transactions t
         WHERE t.tenant_id = p.tenant_id AND t.project_id = p.id
           AND t.status = 'booked' AND t.currency = p.currency)::text AS total_cost
FROM projects p
ORDER BY p.name, p.id;

-- name: GetProject :one
SELECT p.id, p.name, COALESCE(p.budget::text, '')::text AS budget, p.currency, p.archived,
       (SELECT COALESCE(-sum(t.amount), 0)
          FROM transactions t
         WHERE t.tenant_id = p.tenant_id AND t.project_id = p.id
           AND t.status = 'booked' AND t.currency = p.currency)::text AS total_cost
FROM projects p
WHERE p.id = $1;

-- name: CreateProject :one
INSERT INTO projects (tenant_id, name, budget, currency)
VALUES (current_setting('app.tenant_id')::uuid, $1, sqlc.narg('budget')::text::numeric, $2)
RETURNING id;

-- name: UpdateProject :execrows
UPDATE projects
SET name = $2, budget = sqlc.narg('budget')::text::numeric, archived = $3
WHERE id = $1;

-- name: DeleteProject :execrows
DELETE FROM projects WHERE id = $1;
