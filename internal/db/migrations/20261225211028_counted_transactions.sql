-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- What each transaction counts in the statistics, per member of its space and per view. The view
-- "person" has the own accounts in full and the share of household accounts, "household" the
-- accounts of the household in full. Transfers count nowhere, and contributions only as income of
-- the household. A share is rounded per transaction, so every sum matches the list behind it.
-- security_invoker keeps the row-level security of the person who asks.
CREATE VIEW counted_transactions WITH (security_invoker = true) AS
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

-- +goose Down

DROP VIEW counted_transactions;
