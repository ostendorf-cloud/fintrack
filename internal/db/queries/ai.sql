-- SPDX-License-Identifier: Elastic-2.0

-- The suggestions of the model.

-- name: ListAIMembers :many
-- The members of the spaces that are switched on, those of one space together, oldest first.
SELECT m.space_id::uuid AS space_id, m.user_id::uuid AS user_id FROM cashflut_ai_members() AS m
LIMIT 10000;

-- name: AITokensUsed :one
-- The tokens of the whole installation on a day.
SELECT cashflut_ai_tokens_used(CAST(CAST(sqlc.arg(day) AS text) AS date))::bigint AS used;

-- name: ReserveAITokens :one
SELECT cashflut_reserve_ai_tokens(sqlc.arg(space_id), CAST(CAST(sqlc.arg(day) AS text) AS date),
    sqlc.arg(tokens)::bigint, sqlc.arg(budget)::bigint)::boolean AS reserved;

-- name: ListAISpaces :many
-- The spaces of a person with their switch.
SELECT m.space_id, COALESCE(a.enabled, false)::boolean AS enabled
FROM space_members m
LEFT JOIN ai_spaces a ON a.space_id = m.space_id
WHERE m.user_id = @user_id
ORDER BY m.kind DESC, m.space_id
LIMIT 2;

-- name: SetAISpace :exec
INSERT INTO ai_spaces (id, space_id, enabled) VALUES (@id, @space_id, @enabled)
ON CONFLICT (space_id) DO UPDATE SET enabled = excluded.enabled, updated_at = now();

-- name: LeaseAISpace :execrows
-- No row means that the space is off or that another process works on it.
UPDATE ai_spaces SET leased_until = sqlc.arg(leased_until)::timestamptz, updated_at = now()
WHERE space_id = @space_id AND enabled AND (leased_until IS NULL OR leased_until <= sqlc.arg(now)::timestamptz);

-- name: SettleAITokens :exec
-- Puts what a request used in place of its reservation, unless the day has changed, and ends the
-- lease.
UPDATE ai_spaces
SET used_tokens = CASE WHEN used_on = CAST(CAST(sqlc.arg(day) AS text) AS date)
        THEN GREATEST(used_tokens + sqlc.arg(difference)::bigint, 0) ELSE used_tokens END,
    leased_until = NULL, updated_at = now()
WHERE space_id = @space_id;

-- name: NextUnaskedTransaction :one
-- The newest transaction of a space that nothing sorted and the model was not asked about.
SELECT id, counterparty_name, purpose, amount::text AS amount, currency, merchant_category_code, updated_at
FROM transactions
WHERE space_id = @space_id AND category_source IS NULL AND suggestion_source IS NULL
  AND (counterparty_name <> '' OR purpose <> '' OR merchant_category_code <> '')
  AND NOT (id = ANY(@skipped::uuid[]))
ORDER BY booking_date DESC, id DESC
LIMIT 1;

-- name: SetSuggestion :execrows
-- Stores the answer about a transaction, only while it is as it was read and the space is on.
UPDATE transactions t
SET suggestion_source = 'ai', suggested_category_id = sqlc.narg('category_id'), updated_at = now()
WHERE t.id = @id AND t.space_id = @space_id AND t.category_source IS NULL AND t.suggestion_source IS NULL
  AND t.updated_at = sqlc.arg(read_at)::timestamptz
  AND EXISTS (SELECT 1 FROM ai_spaces a WHERE a.space_id = t.space_id AND a.enabled)
  -- A category that was deleted meanwhile leaves the transaction to be asked again.
  AND (sqlc.narg('category_id')::uuid IS NULL
       OR EXISTS (SELECT 1 FROM categories c WHERE c.space_id = t.space_id AND c.id = sqlc.narg('category_id')));

-- name: DismissSuggestion :execrows
-- The source stays, so the model is not asked again.
UPDATE transactions SET suggested_category_id = NULL, updated_at = now()
WHERE id = @id AND space_id = @space_id AND category_source IS NULL AND suggested_category_id IS NOT NULL;

-- name: ClearSuggestionsOfSpace :exec
UPDATE transactions SET suggested_category_id = NULL, suggestion_source = NULL, updated_at = now()
WHERE space_id = @space_id AND suggestion_source IS NOT NULL;

-- name: ClearSuggestionsOfAccount :exec
UPDATE transactions SET suggested_category_id = NULL, suggestion_source = NULL, updated_at = now()
WHERE account_id = @account_id AND suggestion_source IS NOT NULL;

-- name: ClearSuggestionsOfCategories :exec
UPDATE transactions SET suggested_category_id = NULL, suggestion_source = NULL, updated_at = now()
WHERE space_id = @space_id AND suggested_category_id = ANY(@ids::uuid[]);

-- name: ListPeopleNames :many
-- Every person of the installation, for what the model must not get. Without a LIMIT: a name that
-- is missing here would reach the model.
SELECT name, email FROM users ORDER BY id;

-- name: SettleQuestionTokens :exec
-- What SettleAITokens does, without the lease: that one belongs to the sorting of the space.
UPDATE ai_spaces
SET used_tokens = CASE WHEN used_on = CAST(CAST(sqlc.arg(day) AS text) AS date)
        THEN GREATEST(used_tokens + sqlc.arg(difference)::bigint, 0) ELSE used_tokens END,
    updated_at = now()
WHERE space_id = @space_id;
