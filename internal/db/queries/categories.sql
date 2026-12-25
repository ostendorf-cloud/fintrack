-- SPDX-License-Identifier: Elastic-2.0

-- name: SortSpace :execrows
-- Gives every transaction of a space the category of the first rule that matches, else the one for
-- transfers. A manual value stays, and so does a transfer that was recognized once: the other
-- account may be gone. Run it as a member of the space.
WITH own AS (
    SELECT DISTINCT cashflut_iban(a.iban) AS iban FROM accounts a
    WHERE a.iban <> '' AND (a.space_id = @space_id
        OR EXISTS (SELECT 1 FROM spaces s WHERE s.id = @space_id AND s.kind = 'personal'))
), contributions AS (
    SELECT c.id FROM cashflut_household_contributions(@space_id) AS c (id)
), sorted AS (
    SELECT t.id, COALESCE(r.category_id, k.id) AS category_id,
           CASE WHEN r.category_id IS NOT NULL THEN 'rule' WHEN k.id IS NOT NULL THEN 'transfer' END AS source
    FROM transactions t
    JOIN accounts a ON a.id = t.account_id
    LEFT JOIN LATERAL (
        SELECT cr.category_id FROM category_rules cr
        WHERE cr.space_id = t.space_id
          AND (cr.counterparty IS NULL OR strpos(lower(t.counterparty_name), lower(cr.counterparty)) > 0)
          AND (cr.counterparty_iban IS NULL OR cashflut_iban(t.counterparty_iban) = cr.counterparty_iban)
          AND (cr.purpose IS NULL OR strpos(lower(t.purpose), lower(cr.purpose)) > 0)
          AND (cr.amount_min IS NULL OR abs(t.amount) >= cr.amount_min)
          AND (cr.amount_max IS NULL OR abs(t.amount) <= cr.amount_max)
          AND (cr.merchant_category_code IS NULL OR t.merchant_category_code = cr.merchant_category_code)
        ORDER BY cr.priority, cr.id DESC
        LIMIT 1
    ) r ON true
    LEFT JOIN categories k ON k.space_id = t.space_id AND k.key = CASE
        WHEN t.counterparty_iban = '' OR cashflut_iban(t.counterparty_iban) = cashflut_iban(COALESCE(a.iban, '')) THEN NULL
        WHEN cashflut_iban(t.counterparty_iban) IN (SELECT own.iban FROM own) THEN 'transfers'
        WHEN t.id IN (SELECT contributions.id FROM contributions) THEN 'contributions'
    END
    WHERE t.space_id = @space_id AND t.category_source IS DISTINCT FROM 'manual'
)
UPDATE transactions t
SET category_id = sorted.category_id, category_source = sorted.source, updated_at = now()
FROM sorted
WHERE t.id = sorted.id
  -- Checked again on the row itself, for a manual value that was stored in between.
  AND t.category_source IS DISTINCT FROM 'manual'
  AND (t.category_id, t.category_source) IS DISTINCT FROM (sorted.category_id, sorted.source)
  AND NOT (sorted.source IS NULL AND t.category_source IS NOT DISTINCT FROM 'transfer');

-- name: MoveCategories :exec
-- After an account moved: manual values get the category of the new space. A recognized transfer
-- stays one, because the other account may be gone. The others start again.
UPDATE transactions t
SET category_id = CASE WHEN t.category_source = 'transfer' THEN @transfers_id::uuid ELSE m.to_id END,
    category_source = CASE WHEN t.category_source IN ('manual', 'transfer') THEN t.category_source END,
    updated_at = now()
FROM transactions o
LEFT JOIN (SELECT unnest(@from_ids::uuid[]) AS from_id, unnest(@to_ids::uuid[]) AS to_id) m
    ON m.from_id = o.category_id AND o.category_source = 'manual'
WHERE o.account_id = @account_id AND t.id = o.id AND t.category_source IS NOT NULL;

-- name: GetOwnSpace :one
-- A space of the person.
SELECT s.id, s.kind FROM spaces s
JOIN space_members m ON m.space_id = s.id
WHERE s.id = @id AND m.user_id = @user_id;

-- name: ListCategories :many
-- The categories of the spaces of a person, or one of them.
SELECT c.id, c.space_id, c.parent_id, c.key, c.name, c.kind
FROM categories c
JOIN spaces s ON s.id = c.space_id
WHERE c.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
  AND (sqlc.narg('space_id')::uuid IS NULL OR c.space_id = sqlc.narg('space_id'))
  AND (sqlc.narg('id')::uuid IS NULL OR c.id = sqlc.narg('id'))
ORDER BY s.kind DESC, c.position, c.name, c.id
LIMIT 2000;

-- name: ListCategoriesOfSpace :many
-- Oldest first. A space holds at most 200, and more only after accounts moved into it.
SELECT id, space_id, parent_id, key, name, kind, position FROM categories
WHERE space_id = @space_id
ORDER BY created_at, id
LIMIT 2000;

-- name: CountCategories :one
SELECT count(*) FROM categories WHERE space_id = @space_id;

-- name: InsertCategory :exec
INSERT INTO categories (id, space_id, parent_id, key, name, kind, position)
VALUES (@id, @space_id, @parent_id, @key, @name, @kind, @position);

-- name: RenameCategory :exec
UPDATE categories SET name = @name, updated_at = now() WHERE id = @id AND space_id = @space_id;

-- name: DeleteCategories :exec
DELETE FROM categories WHERE space_id = @space_id AND id = ANY(@ids::uuid[]);

-- name: CountCategoryUse :one
-- The transactions and rules that use one of the categories.
SELECT ((SELECT count(*) FROM transactions t WHERE t.space_id = @space_id AND t.category_id = ANY(@ids::uuid[]))
      + (SELECT count(*) FROM category_rules r WHERE r.space_id = @space_id AND r.category_id = ANY(@ids::uuid[])))::bigint AS used;

-- name: ReplaceCategoryOfTransactions :exec
UPDATE transactions SET category_id = @replacement_id::uuid, updated_at = now()
WHERE space_id = @space_id AND category_id = ANY(@ids::uuid[]);

-- name: ReplaceCategoryOfRules :exec
UPDATE category_rules SET category_id = @replacement_id, updated_at = now()
WHERE space_id = @space_id AND category_id = ANY(@ids::uuid[]);

-- name: ListCategoryRules :many
-- The rules of the spaces of a person, or one of them, in the order they apply.
SELECT r.id, r.space_id, r.category_id, r.priority, r.counterparty, r.counterparty_iban, r.purpose,
       COALESCE(r.amount_min::text, '')::text AS amount_min, COALESCE(r.amount_max::text, '')::text AS amount_max,
       r.merchant_category_code
FROM category_rules r
JOIN spaces s ON s.id = r.space_id
WHERE r.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = sqlc.arg(user_id))
  AND (sqlc.narg('space_id')::uuid IS NULL OR r.space_id = sqlc.narg('space_id'))
  AND (sqlc.narg('id')::uuid IS NULL OR r.id = sqlc.narg('id'))
ORDER BY s.kind DESC, r.priority, r.id DESC
LIMIT 1000;

-- name: CountCategoryRules :one
SELECT count(*) FROM category_rules WHERE space_id = @space_id;

-- name: InsertCategoryRule :exec
INSERT INTO category_rules (id, space_id, category_id, priority, counterparty, counterparty_iban, purpose,
                            amount_min, amount_max, merchant_category_code)
VALUES (@id, @space_id, @category_id, @priority, @counterparty, @counterparty_iban, @purpose,
        CAST(CAST(sqlc.narg('amount_min') AS text) AS numeric), CAST(CAST(sqlc.narg('amount_max') AS text) AS numeric),
        @merchant_category_code);

-- name: UpdateCategoryRule :exec
UPDATE category_rules
SET category_id = @category_id, priority = @priority, counterparty = @counterparty,
    counterparty_iban = @counterparty_iban, purpose = @purpose,
    amount_min = CAST(CAST(sqlc.narg('amount_min') AS text) AS numeric),
    amount_max = CAST(CAST(sqlc.narg('amount_max') AS text) AS numeric),
    merchant_category_code = @merchant_category_code, updated_at = now()
WHERE id = @id AND space_id = @space_id;

-- name: DeleteCategoryRule :exec
DELETE FROM category_rules WHERE id = @id AND space_id = @space_id;

-- name: ListRuleMatches :many
-- The newest 50 transactions one rule hits, with the count of all. The conditions are those of
-- SortSpace: keep both the same.
SELECT t.id, count(*) OVER () AS matched
FROM transactions t
JOIN category_rules cr ON cr.space_id = t.space_id AND cr.id = @rule_id
WHERE t.space_id = @space_id
  AND (cr.counterparty IS NULL OR strpos(lower(t.counterparty_name), lower(cr.counterparty)) > 0)
  AND (cr.counterparty_iban IS NULL OR cashflut_iban(t.counterparty_iban) = cr.counterparty_iban)
  AND (cr.purpose IS NULL OR strpos(lower(t.purpose), lower(cr.purpose)) > 0)
  AND (cr.amount_min IS NULL OR abs(t.amount) >= cr.amount_min)
  AND (cr.amount_max IS NULL OR abs(t.amount) <= cr.amount_max)
  AND (cr.merchant_category_code IS NULL OR t.merchant_category_code = cr.merchant_category_code)
ORDER BY t.booking_date DESC, t.id DESC
LIMIT 50;

-- name: ListManualCategoriesOfAccount :many
SELECT DISTINCT category_id::uuid AS category_id FROM transactions
WHERE account_id = @account_id AND category_source = 'manual' AND category_id IS NOT NULL
LIMIT 2000;

-- name: GetTransactionSpace :one
SELECT t.space_id FROM transactions t
WHERE t.id = @id AND t.space_id IN (SELECT m.space_id FROM space_members m WHERE m.user_id = @user_id);

-- name: SetTransactionCategory :execrows
UPDATE transactions SET category_id = sqlc.narg('category_id'), category_source = 'manual', updated_at = now()
WHERE id = @id AND space_id = @space_id;

-- name: ResetTransactionCategory :exec
UPDATE transactions SET category_id = NULL, category_source = NULL, updated_at = now()
WHERE id = @id AND space_id = @space_id AND category_source = 'manual';
