-- SPDX-License-Identifier: Elastic-2.0

-- name: ListGoals :many
-- The goals of the spaces of a person: those of the personal space first, then by date. No balance:
-- Go takes it from ListAccounts, so that the rule of a balance exists once.
SELECT g.id, g.space_id, s.kind AS space_kind, s.name AS space_name, g.name, g.amount::text AS amount, g.currency,
       COALESCE(g.due_on::text, '')::text AS due_on, g.account_id,
       COALESCE(g.saved_amount::text, '')::text AS saved_amount
FROM goals g
JOIN spaces s ON s.id = g.space_id
WHERE g.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id)
  AND (sqlc.narg('space_id')::uuid IS NULL OR g.space_id = sqlc.narg('space_id'))
  AND (sqlc.narg('id')::uuid IS NULL OR g.id = sqlc.narg('id'))
ORDER BY s.kind DESC, g.due_on NULLS LAST, g.name, g.id
LIMIT @max_rows;

-- name: FindGoal :one
-- The space and the currency of a goal, for a change.
SELECT g.space_id, s.kind AS space_kind, g.currency FROM goals g
JOIN spaces s ON s.id = g.space_id
WHERE g.id = @id AND g.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id);

-- name: CountGoals :one
SELECT count(*) FROM goals WHERE space_id = @space_id;

-- name: InsertGoal :exec
INSERT INTO goals (id, space_id, name, amount, currency, due_on, account_id, saved_amount)
VALUES (@id, @space_id, @name, CAST(CAST(@amount AS text) AS numeric), @currency,
        CAST(CAST(sqlc.narg('due_on') AS text) AS date), sqlc.narg('account_id'),
        CAST(CAST(sqlc.narg('saved_amount') AS text) AS numeric));

-- name: UpdateGoal :exec
UPDATE goals
SET name = @name, amount = CAST(CAST(@amount AS text) AS numeric),
    due_on = CAST(CAST(sqlc.narg('due_on') AS text) AS date), account_id = sqlc.narg('account_id'),
    saved_amount = CAST(CAST(sqlc.narg('saved_amount') AS text) AS numeric), updated_at = now()
WHERE id = @id AND space_id = @space_id;

-- name: DeleteGoal :exec
DELETE FROM goals WHERE id = @id AND space_id = @space_id;
