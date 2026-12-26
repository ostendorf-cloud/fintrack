-- SPDX-License-Identifier: Elastic-2.0

-- +goose Up

-- A budget limits what a space spends in one category and currency per month or year. What is spent
-- is computed from counted_transactions on each read. carry_over_since is the first month whose rest
-- is carried into the next one, and null without a carry over.
CREATE TABLE budgets (
    id               uuid PRIMARY KEY,
    space_id         uuid NOT NULL REFERENCES spaces (id) ON DELETE CASCADE,
    category_id      uuid NOT NULL,
    period           text NOT NULL CHECK (period IN ('monthly', 'yearly')),
    currency         text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    carry_over_since date CHECK (extract(day FROM carry_over_since) = 1),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CHECK (carry_over_since IS NULL OR period = 'monthly'),
    UNIQUE (space_id, category_id, period, currency),
    UNIQUE (space_id, id),
    FOREIGN KEY (space_id, category_id) REFERENCES categories (space_id, id) ON DELETE CASCADE
);

-- The limit from the period that starts on valid_from on, until a later one. An earlier period keeps
-- its limit, which the carry over uses.
CREATE TABLE budget_limits (
    id         uuid PRIMARY KEY,
    space_id   uuid NOT NULL,
    budget_id  uuid NOT NULL,
    valid_from date NOT NULL CHECK (extract(day FROM valid_from) = 1),
    amount     numeric(19, 4) NOT NULL CHECK (amount > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (space_id, budget_id, valid_from),
    FOREIGN KEY (space_id, budget_id) REFERENCES budgets (space_id, id) ON DELETE CASCADE
);

-- +goose StatementBegin
DO $$
DECLARE
    t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['budgets', 'budget_limits'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format(
            'CREATE POLICY member ON %I USING (space_id IN (SELECT cashflut_current_spaces())) WITH CHECK (space_id IN (SELECT cashflut_current_spaces()))',
            t);
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose Down

DROP TABLE budget_limits, budgets;
