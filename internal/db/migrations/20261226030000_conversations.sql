-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- The same rows as before, and the space of each as the last column: a sum can be limited to the
-- personal space.
CREATE OR REPLACE VIEW counted_transactions WITH (security_invoker = true) AS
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

-- The questions of a person to their own data. household_id is set once a query of the conversation
-- returned data of that household: leaving it deletes the conversation.
CREATE TABLE conversations (
    id           uuid PRIMARY KEY,
    user_id      uuid NOT NULL REFERENCES users (id),
    household_id uuid REFERENCES spaces (id) ON DELETE CASCADE,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, id)
);
CREATE INDEX conversations_household_idx ON conversations (household_id);

CREATE TABLE conversation_questions (
    id              uuid PRIMARY KEY,
    user_id         uuid NOT NULL,
    conversation_id uuid NOT NULL,
    question        text NOT NULL CHECK (char_length(question) BETWEEN 1 AND 1000),
    state           text NOT NULL CHECK (state IN ('running', 'answered', 'failed')),
    error_code      text CHECK (error_code IN ('budget_spent', 'model_failed', 'no_answer', 'switched_off', 'interrupted')),
    running_until   timestamptz,
    answer          jsonb,
    queries         jsonb NOT NULL DEFAULT '[]',
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (user_id, conversation_id) REFERENCES conversations (user_id, id) ON DELETE CASCADE,
    CHECK ((state = 'running') = (running_until IS NOT NULL)),
    CHECK ((state = 'failed') = (error_code IS NOT NULL))
);
CREATE INDEX conversation_questions_conversation_idx ON conversation_questions (user_id, conversation_id, id);
CREATE UNIQUE INDEX conversation_questions_running_idx ON conversation_questions (user_id) WHERE state = 'running';

ALTER TABLE conversations ENABLE ROW LEVEL SECURITY;
ALTER TABLE conversations FORCE ROW LEVEL SECURITY;
CREATE POLICY owner ON conversations
    USING (user_id = cashflut_current_user()) WITH CHECK (user_id = cashflut_current_user());
ALTER TABLE conversation_questions ENABLE ROW LEVEL SECURITY;
ALTER TABLE conversation_questions FORCE ROW LEVEL SECURITY;
CREATE POLICY owner ON conversation_questions
    USING (user_id = cashflut_current_user()) WITH CHECK (user_id = cashflut_current_user());

-- +goose Down

DROP TABLE conversation_questions;
DROP TABLE conversations;

-- CREATE OR REPLACE cannot remove a column.
DROP VIEW counted_transactions;
CREATE VIEW counted_transactions WITH (security_invoker = true) AS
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
