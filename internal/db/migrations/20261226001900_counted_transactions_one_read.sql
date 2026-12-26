-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- The same rows and columns as before. Each part carries the columns of its transaction: a join back
-- to transactions by id made the planner expect one row under row-level security and read all
-- transactions again for each one.
CREATE OR REPLACE VIEW counted_transactions WITH (security_invoker = true) AS
WITH parts AS (
    SELECT m.user_id, 'person'::text AS view, t.id AS transaction_id, t.booking_date, t.currency,
           CASE WHEN s.kind = 'personal' OR sh.percent = 100 THEN t.amount
                ELSE round(t.amount * COALESCE(sh.percent, 0) / 100, 2) END AS amount,
           t.amount AS full_amount, t.category_id, t.counterparty_name
    FROM transactions t
    JOIN spaces s ON s.id = t.space_id
    JOIN space_members m ON m.space_id = t.space_id
    LEFT JOIN account_shares sh ON sh.account_id = t.account_id AND sh.user_id = m.user_id
    UNION ALL
    SELECT m.user_id, 'household'::text, t.id, t.booking_date, t.currency, t.amount,
           t.amount, t.category_id, t.counterparty_name
    FROM transactions t
    JOIN space_members m ON m.space_id = t.space_id AND m.kind = 'household'
)
SELECT p.user_id, p.view, p.transaction_id, p.booking_date, p.currency, p.amount,
       CASE WHEN c.kind IN ('income', 'contribution') THEN 'income'
            WHEN c.kind = 'spending' THEN 'spending'
            WHEN c.kind = 'saving' THEN 'saved'
            WHEN p.full_amount > 0 THEN 'income'
            ELSE 'spending' END AS side,
       COALESCE(parent.id, c.id) AS main_id, COALESCE(parent.key, c.key) AS main_key,
       CASE WHEN parent.id IS NOT NULL THEN c.id END AS sub_id,
       CASE WHEN parent.id IS NOT NULL THEN c.key END AS sub_key,
       btrim(p.counterparty_name) AS counterparty_name
FROM parts p
LEFT JOIN categories c ON c.id = p.category_id
LEFT JOIN categories parent ON parent.id = c.parent_id
WHERE p.amount <> 0 AND c.kind IS DISTINCT FROM 'transfer'
  AND (p.view = 'household' OR c.kind IS DISTINCT FROM 'contribution');

-- +goose Down

CREATE OR REPLACE VIEW counted_transactions WITH (security_invoker = true) AS
WITH parts AS (
    SELECT m.user_id, 'person'::text AS view, t.id AS transaction_id,
           CASE WHEN s.kind = 'personal' OR sh.percent = 100 THEN t.amount
                ELSE round(t.amount * COALESCE(sh.percent, 0) / 100, 2) END AS amount
    FROM transactions t
    JOIN spaces s ON s.id = t.space_id
    JOIN space_members m ON m.space_id = t.space_id
    LEFT JOIN account_shares sh ON sh.account_id = t.account_id AND sh.user_id = m.user_id
    UNION ALL
    SELECT m.user_id, 'household'::text, t.id, t.amount
    FROM transactions t
    JOIN space_members m ON m.space_id = t.space_id AND m.kind = 'household'
)
SELECT p.user_id, p.view, p.transaction_id, t.booking_date, t.currency, p.amount,
       CASE WHEN c.kind IN ('income', 'contribution') THEN 'income'
            WHEN c.kind = 'spending' THEN 'spending'
            WHEN c.kind = 'saving' THEN 'saved'
            WHEN t.amount > 0 THEN 'income'
            ELSE 'spending' END AS side,
       COALESCE(parent.id, c.id) AS main_id, COALESCE(parent.key, c.key) AS main_key,
       CASE WHEN parent.id IS NOT NULL THEN c.id END AS sub_id,
       CASE WHEN parent.id IS NOT NULL THEN c.key END AS sub_key,
       btrim(t.counterparty_name) AS counterparty_name
FROM parts p
JOIN transactions t ON t.id = p.transaction_id
LEFT JOIN categories c ON c.id = t.category_id
LEFT JOIN categories parent ON parent.id = c.parent_id
WHERE p.amount <> 0 AND c.kind IS DISTINCT FROM 'transfer'
  AND (p.view = 'household' OR c.kind IS DISTINCT FROM 'contribution');
