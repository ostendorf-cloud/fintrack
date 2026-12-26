-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- What a space saves toward. Saved is the balance of an account or an amount entered by hand. The
-- account is not bound to the space: a personal goal can count a household account. A read shows an
-- account only while the goal may count it. A goal without both lost its account.
CREATE TABLE goals (
    id           uuid PRIMARY KEY,
    space_id     uuid NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    name         text NOT NULL CHECK (name ~ '\S' AND char_length(name) <= 100),
    amount       numeric(19, 4) NOT NULL CHECK (amount > 0),
    currency     text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    due_on       date,
    account_id   uuid REFERENCES accounts (id) ON DELETE SET NULL,
    saved_amount numeric(19, 4) CHECK (saved_amount >= 0),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    CHECK (num_nonnulls(account_id, saved_amount) <= 1),
    UNIQUE (space_id, account_id)
);
CREATE INDEX goals_account_idx ON goals (account_id);

ALTER TABLE goals ENABLE ROW LEVEL SECURITY;
ALTER TABLE goals FORCE ROW LEVEL SECURITY;
CREATE POLICY member ON goals
    USING (space_id IN (SELECT cashflut_current_spaces()))
    WITH CHECK (space_id IN (SELECT cashflut_current_spaces()));

-- The same rows as before, and the account of each as the last column: a sum can be limited to some
-- accounts.
CREATE OR REPLACE VIEW counted_transactions WITH (security_invoker = true) AS
WITH parts AS (
    SELECT m.user_id, 'person'::text AS view, t.id AS transaction_id, t.booking_date, t.currency,
           CASE WHEN s.kind = 'personal' OR sh.percent = 100 THEN t.amount
                ELSE round(t.amount * COALESCE(sh.percent, 0) / 100, 2) END AS amount,
           t.amount AS full_amount, t.category_id, t.counterparty_name, t.space_id, t.account_id
    FROM transactions t
    JOIN spaces s ON s.id = t.space_id
    JOIN space_members m ON m.space_id = t.space_id
    LEFT JOIN account_shares sh ON sh.account_id = t.account_id AND sh.user_id = m.user_id
    UNION ALL
    SELECT m.user_id, 'household'::text, t.id, t.booking_date, t.currency, t.amount,
           t.amount, t.category_id, t.counterparty_name, t.space_id, t.account_id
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
       btrim(p.counterparty_name) AS counterparty_name, p.space_id, p.account_id
FROM parts p
LEFT JOIN categories c ON c.id = p.category_id
LEFT JOIN categories parent ON parent.id = c.parent_id
WHERE p.amount <> 0 AND c.kind IS DISTINCT FROM 'transfer'
  AND (p.view = 'household' OR c.kind IS DISTINCT FROM 'contribution');

-- +goose Down

-- CREATE OR REPLACE cannot remove a column.
DROP VIEW counted_transactions;
CREATE VIEW counted_transactions WITH (security_invoker = true) AS
WITH parts AS (
    SELECT m.user_id, 'person'::text AS view, t.id AS transaction_id, t.booking_date, t.currency,
           CASE WHEN s.kind = 'personal' OR sh.percent = 100 THEN t.amount
                ELSE round(t.amount * COALESCE(sh.percent, 0) / 100, 2) END AS amount,
           t.amount AS full_amount, t.category_id, t.counterparty_name, t.space_id
    FROM transactions t
    JOIN spaces s ON s.id = t.space_id
    JOIN space_members m ON m.space_id = t.space_id
    LEFT JOIN account_shares sh ON sh.account_id = t.account_id AND sh.user_id = m.user_id
    UNION ALL
    SELECT m.user_id, 'household'::text, t.id, t.booking_date, t.currency, t.amount,
           t.amount, t.category_id, t.counterparty_name, t.space_id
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
       btrim(p.counterparty_name) AS counterparty_name, p.space_id
FROM parts p
LEFT JOIN categories c ON c.id = p.category_id
LEFT JOIN categories parent ON parent.id = c.parent_id
WHERE p.amount <> 0 AND c.kind IS DISTINCT FROM 'transfer'
  AND (p.view = 'household' OR c.kind IS DISTINCT FROM 'contribution');

DROP TABLE goals;
