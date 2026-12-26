-- SPDX-License-Identifier: Elastic-2.0

-- name: ListProjects :many
-- The projects of the spaces of a person with the number of transactions they hold and what is left
-- of the budget: those of the personal space first, open before closed, then the newest.
WITH links AS MATERIALIZED (
    SELECT x.project_id, x.transaction_id, CASE WHEN s.kind = 'personal' THEN 'person' ELSE 'household' END AS view
    FROM project_transactions x
    JOIN spaces s ON s.id = x.space_id
    JOIN transactions t ON t.id = x.transaction_id AND (s.kind = 'personal' OR t.space_id = x.space_id)
    WHERE x.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id)
      AND (sqlc.narg('id')::uuid IS NULL OR x.project_id = sqlc.narg('id'))
), held AS (
    SELECT l.project_id, count(*) AS transactions FROM links l GROUP BY l.project_id
), spent AS (
    SELECT l.project_id, v.currency, -sum(v.amount) AS amount
    FROM links l
    JOIN counted_transactions v ON v.transaction_id = l.transaction_id AND v.view = l.view AND v.user_id = @user_id
    WHERE v.side = 'spending'
    GROUP BY l.project_id, v.currency
)
SELECT p.id, p.space_id, s.kind AS space_kind, s.name AS space_name, p.name,
       COALESCE(p.starts_on::text, '')::text AS starts_on, COALESCE(p.ends_on::text, '')::text AS ends_on,
       COALESCE(p.budget_amount::text, '')::text AS budget_amount, COALESCE(p.budget_currency, '')::text AS budget_currency,
       COALESCE((p.budget_amount - COALESCE(b.amount, 0))::numeric(23, 4)::text, '')::text AS budget_left,
       p.closed_at, COALESCE(h.transactions, 0)::bigint AS transactions
FROM projects p
JOIN spaces s ON s.id = p.space_id
LEFT JOIN held h ON h.project_id = p.id
LEFT JOIN spent b ON b.project_id = p.id AND b.currency = p.budget_currency
WHERE p.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id)
  AND (sqlc.narg('space_id')::uuid IS NULL OR p.space_id = sqlc.narg('space_id'))
  AND (sqlc.narg('id')::uuid IS NULL OR p.id = sqlc.narg('id'))
ORDER BY s.kind DESC, p.closed_at IS NOT NULL, COALESCE(p.starts_on, p.created_at::date) DESC, p.id DESC
LIMIT @max_rows;

-- name: ListProjectSums :many
-- What the projects cost per currency. The total of a currency has is_total, a main category
-- is_main, and a subcategory neither. Categories of two spaces with the same key are one, as in
-- ListCategorySums.
WITH links AS MATERIALIZED (
    SELECT x.project_id, x.transaction_id, CASE WHEN s.kind = 'personal' THEN 'person' ELSE 'household' END AS view
    FROM project_transactions x
    JOIN spaces s ON s.id = x.space_id
    WHERE x.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id)
      AND (sqlc.narg('space_id')::uuid IS NULL OR x.space_id = sqlc.narg('space_id'))
      AND (sqlc.narg('id')::uuid IS NULL OR x.project_id = sqlc.narg('id'))
), counted AS (
    SELECT l.project_id, v.currency, -v.amount AS spent, v.main_id, v.sub_id,
           COALESCE(v.main_key, v.main_id::text, '') AS main, COALESCE(v.sub_key, v.sub_id::text) AS sub
    FROM links l
    JOIN counted_transactions v ON v.transaction_id = l.transaction_id AND v.view = l.view AND v.user_id = @user_id
    WHERE v.side = 'spending'
), sums AS (
    SELECT project_id, currency, main, sub, GROUPING(main) = 1 AS is_total, GROUPING(main) = 0 AND GROUPING(sub) = 1 AS is_main,
           array_remove(array_agg(DISTINCT main_id), NULL) AS main_ids, array_remove(array_agg(DISTINCT sub_id), NULL) AS sub_ids,
           sum(spent) AS spent
    FROM counted
    GROUP BY project_id, currency, GROUPING SETS ((), (main), (main, sub))
)
SELECT project_id, currency, is_total::boolean AS is_total, is_main::boolean AS is_main, COALESCE(main, '')::text AS main,
       (CASE WHEN is_total THEN '{}' WHEN is_main THEN main_ids ELSE sub_ids END)::uuid[] AS category_ids,
       spent::numeric(23, 4)::text AS spent
FROM sums
WHERE is_total OR (NOT @totals_only::boolean AND (is_main OR sub IS NOT NULL))
ORDER BY project_id, currency, is_total DESC, sums.spent DESC, main, is_main DESC, sub
LIMIT @max_rows;

-- name: ListProjectTransactions :many
-- The transactions of a project, newest first, each with what it counts, empty when it is no
-- spending in the view of the project.
WITH links AS MATERIALIZED (
    SELECT x.transaction_id, t.booking_date, CASE WHEN s.kind = 'personal' THEN 'person' ELSE 'household' END AS view
    FROM project_transactions x
    JOIN spaces s ON s.id = x.space_id
    JOIN transactions t ON t.id = x.transaction_id AND (s.kind = 'personal' OR t.space_id = x.space_id)
    WHERE x.project_id = @project_id
      AND x.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id)
      AND (sqlc.narg('after_date')::text IS NULL
           OR (t.booking_date, t.id) < (CAST(CAST(sqlc.narg('after_date') AS text) AS date), sqlc.narg('after_id')::uuid))
    ORDER BY t.booking_date DESC, t.id DESC
    LIMIT @max_rows
)
SELECT l.transaction_id, l.booking_date::text AS booking_date, COALESCE(v.amount::text, '')::text AS counted_amount
FROM links l
LEFT JOIN counted_transactions v ON v.transaction_id = l.transaction_id AND v.view = l.view AND v.user_id = @user_id AND v.side = 'spending'
ORDER BY l.booking_date DESC, l.transaction_id DESC;

-- name: FindProject :one
-- The space of a project and whether it is closed, for a change.
SELECT p.space_id, s.kind AS space_kind, p.closed_at FROM projects p
JOIN spaces s ON s.id = p.space_id
WHERE p.id = @id AND p.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id);

-- name: CountProjects :one
SELECT count(*) FROM projects WHERE space_id = @space_id;

-- name: InsertProject :exec
INSERT INTO projects (id, space_id, name, starts_on, ends_on, budget_amount, budget_currency)
VALUES (@id, @space_id, @name, CAST(CAST(sqlc.narg('starts_on') AS text) AS date), CAST(CAST(sqlc.narg('ends_on') AS text) AS date),
        CAST(CAST(sqlc.narg('budget_amount') AS text) AS numeric), sqlc.narg('budget_currency'));

-- name: UpdateProject :exec
UPDATE projects
SET name = @name, starts_on = CAST(CAST(sqlc.narg('starts_on') AS text) AS date),
    ends_on = CAST(CAST(sqlc.narg('ends_on') AS text) AS date),
    budget_amount = CAST(CAST(sqlc.narg('budget_amount') AS text) AS numeric),
    budget_currency = sqlc.narg('budget_currency'), updated_at = now()
WHERE id = @id AND space_id = @space_id;

-- name: SetProjectClosed :exec
-- Closing a closed project and reopening an open one change nothing.
UPDATE projects
SET closed_at = CASE WHEN @closed::boolean THEN now() END, updated_at = now()
WHERE id = @id AND space_id = @space_id AND (closed_at IS NOT NULL) <> @closed::boolean;

-- name: DeleteProject :exec
DELETE FROM projects WHERE id = @id AND space_id = @space_id;

-- name: ListProjectLinks :many
-- The project of a space that holds each of some transactions, and whether it is closed.
SELECT x.transaction_id, x.project_id, p.closed_at
FROM project_transactions x
JOIN projects p ON p.space_id = x.space_id AND p.id = x.project_id
WHERE x.space_id = @space_id AND x.transaction_id = ANY(@transaction_ids::uuid[])
LIMIT @max_rows;

-- name: PutProjectTransactions :exec
-- Both arrays have the same length, one ID for each link. A transaction of another project of the
-- space moves.
INSERT INTO project_transactions (id, space_id, project_id, transaction_id)
SELECT l.id, @space_id, @project_id, l.transaction_id
FROM (SELECT unnest(@ids::uuid[]) AS id, unnest(@transaction_ids::uuid[]) AS transaction_id) AS l
ON CONFLICT (space_id, transaction_id) DO UPDATE SET project_id = EXCLUDED.project_id, updated_at = now();

-- name: RemoveProjectTransactions :exec
DELETE FROM project_transactions
WHERE space_id = @space_id AND project_id = @project_id AND transaction_id = ANY(@transaction_ids::uuid[]);
